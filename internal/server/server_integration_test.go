package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renewa/renewa/internal/config"
)

func newAuthedClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (int, map[string]any, string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed, string(raw)
}

func TestEndToEndMultiTenantProposalsSSRFAndShares(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.Load()
	cfg.DataDir = dataDir
	cfg.DatabasePath = filepath.Join(dataDir, "test_renewa.db")
	cfg.DemoMode = false
	cfg.AllowPrivateNetworkMonitoring = false

	ctx := context.Background()
	app, err := NewApp(ctx, cfg)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	defer app.Close()

	srv := httptest.NewServer(app.Router)
	defer srv.Close()

	clientA := newAuthedClient(t)
	clientB := newAuthedClient(t)

	// 1. Cold-start status -> Setup Admin User A -> Enable registration -> Register User B
	code, statusRes, _ := doJSON(t, clientA, http.MethodGet, srv.URL+"/api/system/status", nil, nil)
	if code != http.StatusOK || statusRes["initialized"] != false {
		t.Fatalf("expected uninitialized status, got %d %+v", code, statusRes)
	}

	code, setupRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/auth/setup", map[string]any{
		"email":           "alice@example.com",
		"username":        "alice",
		"password":        "alice-strong-pass",
		"primaryCurrency": "CNY",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("setup admin failed: %d %s", code, raw)
	}
	_ = setupRes

	code, _, raw = doJSON(t, clientA, http.MethodPatch, srv.URL+"/api/system/settings", map[string]any{
		"allowRegistration": true,
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("enable registration failed: %d %s", code, raw)
	}

	code, _, raw = doJSON(t, clientB, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"email":           "bob@example.com",
		"username":        "bob",
		"password":        "bob-strong-pass",
		"primaryCurrency": "USD",
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("register user B failed: %d %s", code, raw)
	}

	// 2. Credential encryption & API masking (AI BYOK + Notification Channel)
	secretKey := "sk-live-very-secret-openai-token-987654"
	code, aiRes, raw := doJSON(t, clientA, http.MethodPut, srv.URL+"/api/agent/config", map[string]any{
		"providerType": "openai",
		"apiKey":       secretKey,
		"chatModel":    "gpt-4.1-mini",
		"visionModel":  "gpt-4.1-mini",
		"enabled":      false, // keep deterministic engine for offline test
	}, nil)
	if code != http.StatusOK || strings.Contains(raw, secretKey) {
		t.Fatalf("AI config leaked plaintext key or failed: %d %s", code, raw)
	}
	cfgMap, _ := aiRes["config"].(map[string]any)
	if cfgMap["hasApiKey"] != true {
		t.Fatalf("expected hasApiKey=true, got %+v", cfgMap)
	}

	// SSRF check on Pulse Monitor creation (loopback must be blocked with 400)
	code, _, _ = doJSON(t, clientA, http.MethodPost, srv.URL+"/api/monitors", map[string]any{
		"name":   "Evil Localhost Probe",
		"type":   "http",
		"target": "http://127.0.0.1:3000/api/health",
	}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF_BLOCKED on localhost monitor, got %d", code)
	}

	// 3. Human-in-the-loop Multimodal Ingestion -> Icon Recommendation -> Approval & Local Disk Persistence
	code, ingestRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/agent/ingest", map[string]any{
		"source": "web_cmdk",
		"text":   "刚买了一台 Hetzner Cloud VPS €4.51/month IP 88.198.41.120 2C4G 40G NVMe",
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("ingest failed: %d %s", code, raw)
	}
	props, _ := ingestRes["proposals"].([]any)
	if len(props) != 1 {
		t.Fatalf("expected 1 pending proposal, got %d: %s", len(props), raw)
	}
	propObj := props[0].(map[string]any)
	propID := propObj["id"].(string)

	// Verify formal assets table is STILL EMPTY before human approval!
	_, assetsBefore, _ := doJSON(t, clientA, http.MethodGet, srv.URL+"/api/assets", nil, nil)
	if len(assetsBefore["items"].([]any)) != 0 {
		t.Fatalf("Human-in-the-loop invariant violated: assets mutated before proposal approval!")
	}

	// Cross-tenant security: User B MUST NOT see or approve User A's proposal!
	code, _, _ = doJSON(t, clientB, http.MethodPost, srv.URL+"/api/inbox/proposals/"+propID+"/approve", map[string]any{}, nil)
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant isolation when User B approves User A proposal, got %d", code)
	}

	// User A approves the proposal -> creates VPS asset AND persists localized SVG icon to uploads/icons/
	code, approveRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/inbox/proposals/"+propID+"/approve", map[string]any{}, nil)
	if code != http.StatusOK {
		t.Fatalf("approve proposal failed: %d %s", code, raw)
	}
	appliedAsset, _ := approveRes["appliedResult"].(map[string]any)
	assetID, _ := appliedAsset["id"].(string)
	iconURL, _ := appliedAsset["iconUrl"].(string)
	if assetID == "" || !strings.HasPrefix(iconURL, "/api/icons/uploads/brand-hetzner.svg") {
		t.Fatalf("expected localized iconUrl /api/icons/uploads/brand-hetzner.svg, got asset=%+v", appliedAsset)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "uploads", "icons", "brand-hetzner.svg")); err != nil {
		t.Fatalf("expected brand-hetzner.svg written to disk: %v", err)
	}

	// Duplicate approval must return 409 Conflict
	code, _, _ = doJSON(t, clientA, http.MethodPost, srv.URL+"/api/inbox/proposals/"+propID+"/approve", map[string]any{}, nil)
	if code != http.StatusConflict {
		t.Fatalf("expected 409 on double approval, got %d", code)
	}

	// Cross-tenant isolation on formal asset
	code, _, _ = doJSON(t, clientB, http.MethodGet, srv.URL+"/api/assets/"+assetID, nil, nil)
	if code != http.StatusNotFound {
		t.Fatalf("expected 404 when User B reads User A asset, got %d", code)
	}

	// 4. Inbound Mail Webhook constant-time secret verification & deduplicated renewal proposal
	code, mailRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/integrations/mail-sources", map[string]any{
		"name": "Cloudflare Email Worker",
		"config": map[string]any{
			"type":          "webhook",
			"webhookSecret": "whsec_renewa_test_secret_123456",
		},
	}, nil)
	if code != http.StatusCreated || strings.Contains(raw, "whsec_renewa_test_secret_123456") {
		t.Fatalf("mail source creation failed or leaked secret: %d %s", code, raw)
	}
	mailID := mailRes["item"].(map[string]any)["id"].(string)

	// Wrong secret -> 401
	code, _, _ = doJSON(t, newAuthedClient(t), http.MethodPost, srv.URL+"/api/public/mail-webhook/"+mailID, map[string]any{
		"from":    "billing@hetzner.com",
		"subject": "Hetzner Renewal Invoice",
		"text":    "Hetzner续费账单 €4.51/month IP 88.198.41.120",
	}, map[string]string{"X-Renewa-Webhook-Secret": "wrong-secret"})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong mail webhook secret, got %d", code)
	}

	// Valid secret -> 200 & matches existing IP 88.198.41.120 as renew_asset proposal!
	code, whOk, raw := doJSON(t, newAuthedClient(t), http.MethodPost, srv.URL+"/api/public/mail-webhook/"+mailID, map[string]any{
		"from":    "billing@hetzner.com",
		"subject": "Hetzner Renewal Invoice",
		"text":    "Hetzner 续费成功 €4.51/month IP 88.198.41.120",
	}, map[string]string{"X-Renewa-Webhook-Secret": "whsec_renewa_test_secret_123456"})
	if code != http.StatusOK || whOk["createdProposals"].(float64) != 1 {
		t.Fatalf("expected 1 proposal from mail webhook, got %d %s", code, raw)
	}

	// 5. Copilot SSE streaming chat
	chatReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/agent/chat", strings.NewReader(`{"messages":[{"role":"user","content":"查一下我的 VPS 剩余价值"}],"stream":true}`))
	chatReq.Header.Set("Content-Type", "application/json")
	chatResp, err := clientA.Do(chatReq)
	if err != nil {
		t.Fatal(err)
	}
	sseBytes, _ := io.ReadAll(chatResp.Body)
	_ = chatResp.Body.Close()
	sseText := string(sseBytes)
	if !strings.Contains(chatResp.Header.Get("Content-Type"), "text/event-stream") || !strings.Contains(sseText, "event: card") || !strings.Contains(sseText, "event: done") {
		t.Fatalf("unexpected SSE stream response: %s", sseText)
	}

	// 6. Public VPS Trade Card, Status Wall (sanitized IP), iCal Feed & Wallos Import
	code, shareRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/shares", map[string]any{
		"type":    "vps_card",
		"assetId": assetID,
		"config": map[string]any{
			"title":           "出 Hetzner CX22",
			"hideIpAddresses": true,
			"showPulseBars":   true,
		},
	}, nil)
	if code != http.StatusCreated {
		t.Fatalf("create vps_card share failed: %d %s", code, raw)
	}
	vpsToken := shareRes["item"].(map[string]any)["token"].(string)

	code, pubCard, raw := doJSON(t, newAuthedClient(t), http.MethodGet, srv.URL+"/api/public/vps-card/"+vpsToken, nil, nil)
	if code != http.StatusOK || strings.Contains(raw, "88.198.41.120") {
		t.Fatalf("public VPS card failed or leaked unmasked IP: %d %s", code, raw)
	}
	if pubCard["valuation"] == nil {
		t.Fatalf("expected valuation in public VPS card: %s", raw)
	}

	_, icalShare, _ := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/shares", map[string]any{"type": "ical"}, nil)
	icalToken := icalShare["item"].(map[string]any)["token"].(string)
	icalResp, err := http.Get(srv.URL + "/api/public/ical/" + icalToken + "/renewals.ics")
	if err != nil {
		t.Fatal(err)
	}
	icalBody, _ := io.ReadAll(icalResp.Body)
	_ = icalResp.Body.Close()
	if icalResp.StatusCode != http.StatusOK || !strings.Contains(string(icalBody), "BEGIN:VCALENDAR") || !strings.Contains(string(icalBody), "Hetzner") {
		t.Fatalf("unexpected iCal feed: %d %s", icalResp.StatusCode, string(icalBody))
	}

	// Wallos JSON import compatibility
	code, impRes, raw := doJSON(t, clientA, http.MethodPost, srv.URL+"/api/data/import", map[string]any{
		"format": "wallos",
		"payload": []map[string]any{
			{"Name": "Spotify Duo", "Price": "14.99", "Currency": "USD", "PaymentCycle": "Monthly", "NextPayment": "2026-12-25"},
		},
	}, nil)
	if code != http.StatusOK || impRes["importedCount"].(float64) != 1 {
		t.Fatalf("Wallos import failed: %d %s", code, raw)
	}
}

func TestDemoModeSeedResetAndTelegramBind(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.Load()
	cfg.DataDir = dataDir
	cfg.DatabasePath = filepath.Join(dataDir, "demo_renewa.db")
	cfg.DemoMode = true

	ctx := context.Background()
	app, err := NewApp(ctx, cfg)
	if err != nil {
		t.Fatalf("NewApp(DemoMode) failed: %v", err)
	}
	defer app.Close()

	srv := httptest.NewServer(app.Router)
	defer srv.Close()

	client := newAuthedClient(t)

	// Login with seeded demo credentials
	code, _, raw := doJSON(t, client, http.MethodPost, srv.URL+"/api/auth/login", map[string]any{
		"identifier": "demo@renewa.local",
		"password":   "renewa-demo",
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("demo login failed: %d %s", code, raw)
	}

	// Dashboard summary must return populated metrics, pulseSummary, and pending proposals
	code, dash, raw := doJSON(t, client, http.MethodGet, srv.URL+"/api/dashboard/summary", nil, nil)
	if code != http.StatusOK || dash["activeCount"].(float64) < 5 || dash["pendingProposalsCount"].(float64) < 2 {
		t.Fatalf("unexpected demo dashboard summary: %d %s", code, raw)
	}

	// Telegram one-time /bind code creation & redemption
	code, bindRes, raw := doJSON(t, client, http.MethodPost, srv.URL+"/api/integrations/telegram/bind-code", map[string]any{}, nil)
	if code != http.StatusOK {
		t.Fatalf("create telegram bind-code failed: %d %s", code, raw)
	}
	bindCode, _ := bindRes["bindCode"].(string)
	tgUser := "demo_tg_user"
	binding, err := app.Telegram.RedeemBindCode(ctx, bindCode, "99887766", nil, &tgUser)
	if err != nil || binding.ChatID != "99887766" {
		t.Fatalf("RedeemBindCode failed: %v %+v", err, binding)
	}
	// Re-using a consumed one-time bind code must fail
	if _, err := app.Telegram.RedeemBindCode(ctx, bindCode, "11223344", nil, nil); err == nil {
		t.Fatalf("expected one-time bind code reuse to fail")
	}

	// Demo public status wall & VPS trade card
	code, wall, raw := doJSON(t, newAuthedClient(t), http.MethodGet, srv.URL+"/api/public/wall/demo-status-wall-renewa", nil, nil)
	if code != http.StatusOK || wall["title"] == nil {
		t.Fatalf("demo public status wall failed: %d %s", code, raw)
	}
	code, card, raw := doJSON(t, newAuthedClient(t), http.MethodGet, srv.URL+"/api/public/vps-card/demo-vps-card-bwh-dc6", nil, nil)
	if code != http.StatusOK || card["valuation"] == nil {
		t.Fatalf("demo public vps card failed: %d %s", code, raw)
	}

	// Batch PDF + Multi-Image Multimodal Ingestion -> Pending Proposals (Human-in-the-loop)
	pdf1 := buildMinimalInvoicePDF([]string{
		"OVHcloud VPS Annual Renewal",
		"Spec: 2 vCPU 4 GB 40 GB NVMe",
		"Amount: USD 39.99 / year",
		"IP: 203.0.113.45",
		"Next Renewal: 2027-12-08",
	})
	pdf2 := buildMinimalInvoicePDF([]string{
		"1Password Families Subscription",
		"Amount: USD 59.88 / year",
		"Next Renewal: 2027-06-01",
	})
	code, batchRes, raw := doJSON(t, client, http.MethodPost, srv.URL+"/api/agent/ingest", map[string]any{
		"source": "web_drop",
		"pdfs": []map[string]any{
			{"name": "ovh-invoice.pdf", "base64": base64.StdEncoding.EncodeToString(pdf1)},
			{"name": "1password-invoice.pdf", "base64": base64.StdEncoding.EncodeToString(pdf2)},
		},
		"images": []map[string]any{
			{"name": "shot-1.png", "imageBase64": base64.StdEncoding.EncodeToString([]byte("fake-png-1")), "mimeType": "image/png"},
			{"name": "shot-2.png", "imageBase64": base64.StdEncoding.EncodeToString([]byte("fake-png-2")), "mimeType": "image/png"},
		},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("batch PDF + multi-image ingest failed: %d %s", code, raw)
	}
	batchProps, _ := batchRes["proposals"].([]any)
	if len(batchProps) != 2 {
		t.Fatalf("expected 2 proposals from 2 PDF invoices, got %d: %s", len(batchProps), raw)
	}
}

func buildMinimalInvoicePDF(lines []string) []byte {
	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 12 Tf\n50 740 Td\n")
	for idx, line := range lines {
		if idx > 0 {
			stream.WriteString("0 -18 Td\n")
		}
		fmt.Fprintf(&stream, "(%s) Tj\n", line)
	}
	stream.WriteString("ET")
	streamData := stream.Bytes()

	var pdfBuf bytes.Buffer
	pdfBuf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 6)
	writeObj := func(id int, body string) {
		offsets[id] = pdfBuf.Len()
		fmt.Fprintf(&pdfBuf, "%d 0 obj\n%s\nendobj\n", id, body)
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(streamData), string(streamData)))
	xrefOffset := pdfBuf.Len()
	pdfBuf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&pdfBuf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdfBuf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)
	return pdfBuf.Bytes()
}
