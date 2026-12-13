package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jhillyerd/enmime"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"golang.org/x/net/html"
)

func findMatchingExistingAsset(item extractedItem, existing []model.AssetEnriched) *model.AssetEnriched {
	if item.MatchedAssetID != nil && strings.TrimSpace(*item.MatchedAssetID) != "" {
		id := strings.TrimSpace(*item.MatchedAssetID)
		for i := range existing {
			if existing[i].ID == id {
				return &existing[i]
			}
		}
	}
	if item.VPS != nil && item.VPS.IPAddress != nil && strings.TrimSpace(*item.VPS.IPAddress) != "" {
		ip := strings.TrimSpace(*item.VPS.IPAddress)
		for i := range existing {
			if existing[i].VpsProfile != nil && existing[i].VpsProfile.IPAddress != nil && strings.TrimSpace(*existing[i].VpsProfile.IPAddress) == ip {
				return &existing[i]
			}
		}
	}
	if item.Domain != nil && item.Domain.DomainName != nil && strings.TrimSpace(*item.Domain.DomainName) != "" {
		dom := strings.ToLower(strings.TrimSpace(*item.Domain.DomainName))
		for i := range existing {
			if existing[i].DomainProfile != nil && strings.EqualFold(existing[i].DomainProfile.DomainName, dom) {
				return &existing[i]
			}
		}
	}
	normTarget := normalizeMatchKey(item.Name)
	if normTarget != "" {
		for i := range existing {
			if normalizeMatchKey(existing[i].Name) == normTarget {
				return &existing[i]
			}
		}
	}
	return nil
}

func normalizeMatchKey(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeBase64Image(rawB64, rawMime string) (string, string) {
	trimmed := strings.TrimSpace(rawB64)
	mime := strings.TrimSpace(rawMime)
	if trimmed == "" {
		return "", ""
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.Index(trimmed, ","); comma > 0 {
			header := trimmed[5:comma]
			if semi := strings.Index(header, ";"); semi > 0 {
				if mime == "" {
					mime = header[:semi]
				}
			}
			trimmed = trimmed[comma+1:]
		}
	}
	if mime == "" {
		mime = "image/png"
	}
	return strings.TrimSpace(trimmed), mime
}

func parseRawEmailText(raw string) string {
	txt, _ := parseRawEmailEnvelope(raw)
	return txt
}

func parseRawEmailEnvelope(raw string) (string, []ChatAttachment) {
	env, err := enmime.ReadEnvelope(strings.NewReader(raw))
	if err != nil || env == nil {
		return strings.TrimSpace(raw), nil
	}
	parts := []string{}
	if subj := strings.TrimSpace(env.GetHeader("Subject")); subj != "" {
		parts = append(parts, "Subject: "+subj)
	}
	if from := strings.TrimSpace(env.GetHeader("From")); from != "" {
		parts = append(parts, "From: "+from)
	}
	if date := strings.TrimSpace(env.GetHeader("Date")); date != "" {
		parts = append(parts, "Date: "+date)
	}
	body := strings.TrimSpace(env.Text)
	if body == "" && strings.TrimSpace(env.HTML) != "" {
		body = extractVisibleHTMLText([]byte(env.HTML))
	}
	if body != "" {
		parts = append(parts, body)
	}

	var emailImages []ChatAttachment
	allParts := make([]*enmime.Part, 0, len(env.Attachments)+len(env.Inlines))
	allParts = append(allParts, env.Attachments...)
	allParts = append(allParts, env.Inlines...)

	pdfCount := 0
	for _, att := range allParts {
		if att == nil || len(att.Content) == 0 {
			continue
		}
		ct := strings.ToLower(strings.TrimSpace(att.ContentType))
		fn := strings.TrimSpace(att.FileName)
		lowerFn := strings.ToLower(fn)

		if (ct == "application/pdf" || strings.HasSuffix(lowerFn, ".pdf")) && pdfCount < MaxPDFsPerRequest && len(att.Content) <= MaxPDFBytes {
			pdfCount++
			if fn == "" {
				fn = fmt.Sprintf("attachment-%d.pdf", pdfCount)
			}
			if pdfText, pages, pErr := ExtractPDFText(att.Content, 10); pErr == nil && countNonSpaceRunes(pdfText) > 0 {
				parts = append(parts, fmt.Sprintf("[邮件 PDF 账单附件: %s (共 %d 页)]\n%s", fn, pages, pdfText))
			}
			continue
		}

		isSupportedImg := ct == "image/png" || ct == "image/jpeg" || ct == "image/webp" ||
			strings.HasSuffix(lowerFn, ".png") || strings.HasSuffix(lowerFn, ".jpg") || strings.HasSuffix(lowerFn, ".jpeg") || strings.HasSuffix(lowerFn, ".webp")
		if isSupportedImg && len(emailImages) < 4 && len(att.Content) >= 2048 && len(att.Content) <= 6*1024*1024 {
			mime := ct
			if !strings.HasPrefix(mime, "image/") {
				mime = "image/png"
				if strings.HasSuffix(lowerFn, ".jpg") || strings.HasSuffix(lowerFn, ".jpeg") {
					mime = "image/jpeg"
				} else if strings.HasSuffix(lowerFn, ".webp") {
					mime = "image/webp"
				}
			}
			emailImages = append(emailImages, ChatAttachment{
				Name:        fn,
				ImageBase64: base64.StdEncoding.EncodeToString(att.Content),
				MIMEType:    mime,
			})
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n\n")), emailImages
}

func (s *Service) fetchSafeWebpageText(ctx context.Context, targetURL string) (string, error) {
	if err := s.guard.ValidateTarget(ctx, targetURL); err != nil {
		return "", ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
	}
	client := s.guard.HTTPClient(8 * time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_URL", "无效的 URL")
	}
	req.Header.Set("User-Agent", "Renewa-AgentFetcher/0.2")
	resp, err := client.Do(req)
	if err != nil {
		return "", ledger.NewError(http.StatusBadGateway, "URL_FETCH_FAILED", fmt.Sprintf("抓取网页失败: %v", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", ledger.NewError(http.StatusBadGateway, "URL_FETCH_FAILED", fmt.Sprintf("目标网页返回 HTTP %d", resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	text := extractVisibleHTMLText(raw)
	if len(text) > 12000 {
		text = text[:12000]
	}
	return text, nil
}

func extractVisibleHTMLText(rawHTML []byte) string {
	doc, err := html.Parse(bytes.NewReader(rawHTML))
	if err != nil {
		return strings.TrimSpace(string(rawHTML))
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "script" || tag == "style" || tag == "noscript" || tag == "svg" {
				return
			}
			if tag == "p" || tag == "div" || tag == "br" || tag == "li" || tag == "tr" || tag == "h1" || tag == "h2" || tag == "h3" {
				sb.WriteByte('\n')
			}
		}
		if n.Type == html.TextNode {
			t := strings.TrimSpace(n.Data)
			if t != "" {
				sb.WriteString(t)
				sb.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(sb.String())
}

func extractJSONBlock(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if startFence := strings.Index(trimmed, "```"); startFence >= 0 {
		rest := trimmed[startFence+3:]
		if nl := strings.Index(rest, "\n"); nl >= 0 {
			rest = rest[nl+1:]
		}
		if endFence := strings.Index(rest, "```"); endFence >= 0 {
			return strings.TrimSpace(rest[:endFence])
		}
	}
	firstBrace := strings.IndexAny(trimmed, "{[")
	lastObj := strings.LastIndex(trimmed, "}")
	lastArr := strings.LastIndex(trimmed, "]")
	lastBrace := lastObj
	if lastArr > lastBrace {
		lastBrace = lastArr
	}
	if firstBrace >= 0 && lastBrace > firstBrace {
		return trimmed[firstBrace : lastBrace+1]
	}
	return trimmed
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}
