package icons

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renewa/renewa/internal/netguard"
)

func TestCatalogSearchSanitizeAndLocalPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	guard := netguard.New(func() bool { return false })
	svc := NewService(tmpDir, false, guard)
	ctx := context.Background()

	// 1. Embedded 3,477+ catalog + Chinese alias lookup
	nf := svc.Search(ctx, "奈飞", 4, false)
	if len(nf) == 0 || !strings.Contains(nf[0].IconURL, "/api/icons/svg/netflix") {
		t.Fatalf("expected Netflix builtin icon for Chinese alias '奈飞', got %+v", nf)
	}

	hz := svc.Recommend(ctx, "Hetzner Cloud CX22", "Hetzner", nil, "", 4, false, false)
	if len(hz) == 0 || !strings.Contains(hz[0].IconURL, "hetzner") {
		t.Fatalf("expected Hetzner icon candidate, got %+v", hz)
	}

	// 2. bluemonday SVG XSS sanitization preserves viewBox while stripping scripts & event handlers
	maliciousSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" onload="alert(1)"><script>fetch('https://evil')</script><a href="javascript:alert(2)"><path fill="#E50914" d="M1 1h22v22H1z" onclick="steal()"/></a></svg>`
	cleanSVG, err := SanitizeSVG(maliciousSVG)
	if err != nil {
		t.Fatalf("SanitizeSVG failed: %v", err)
	}
	lowerClean := strings.ToLower(cleanSVG)
	if strings.Contains(lowerClean, "<script") || strings.Contains(lowerClean, "onload") || strings.Contains(lowerClean, "onclick") || strings.Contains(lowerClean, "javascript:") {
		t.Fatalf("XSS vector survived SVG sanitization: %s", cleanSVG)
	}
	if !strings.Contains(cleanSVG, `viewBox="0 0 24 24"`) || !strings.Contains(cleanSVG, `<path`) {
		t.Fatalf("expected viewBox and path preserved, got: %s", cleanSVG)
	}

	// 3. Localize persists selected icon to DATA_DIR/uploads/icons/
	localURL, filename, err := svc.Localize(ctx, "/api/icons/svg/hetzner")
	if err != nil {
		t.Fatalf("Localize failed: %v", err)
	}
	if localURL != "/api/icons/uploads/brand-hetzner.svg" || filename != "brand-hetzner.svg" {
		t.Fatalf("unexpected localized URL/filename: %s / %s", localURL, filename)
	}
	onDiskPath := filepath.Join(tmpDir, "uploads", "icons", filename)
	if _, err := os.Stat(onDiskPath); err != nil {
		t.Fatalf("expected localized icon persisted on disk at %s: %v", onDiskPath, err)
	}

	data, mime, ok := svc.ReadUploaded(filename)
	if !ok || len(data) == 0 || !strings.Contains(mime, "image/svg+xml") {
		t.Fatalf("ReadUploaded failed: ok=%v mime=%s", ok, mime)
	}

	// Path traversal must be rejected
	if _, _, ok := svc.ReadUploaded("../../etc/passwd"); ok {
		t.Fatalf("expected path traversal filename to be rejected")
	}

	// 4. Iconify brand word-boundary filter must reject false substring matches like "meeting-admit" for "dmit"
	if ok, _ := iconifyMatchesQuery("meeting-admit", "dmit"); ok {
		t.Fatalf("expected 'meeting-admit' to be rejected for short brand query 'dmit'")
	}
	if ok, _ := iconifyMatchesQuery("exam-admit-card", "dmit"); ok {
		t.Fatalf("expected 'exam-admit-card' to be rejected for short brand query 'dmit'")
	}
	if ok, score := iconifyMatchesQuery("dmit-icon", "dmit"); !ok || score != 100 {
		t.Fatalf("expected 'dmit-icon' to match 'dmit' with score 100, got ok=%v score=%d", ok, score)
	}

	// 5. Custom icon upload (PNG magic bytes & sanitized SVG)
	pngSample := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 32)...)
	uploaded, err := svc.UploadCustom("DMIT Custom", "data:image/png;base64,"+encodeBase64Test(pngSample), "image/png")
	if err != nil || !strings.HasSuffix(uploaded.IconURL, ".png") {
		t.Fatalf("UploadCustom PNG failed: err=%v candidate=%+v", err, uploaded)
	}
	if _, err := svc.UploadCustom("Fake HTML", encodeBase64Test([]byte("<!DOCTYPE html><html><body>403 Forbidden</body></html>")), "image/png"); err == nil {
		t.Fatalf("expected HTML disguised as PNG to be rejected by magic-byte check")
	}
}

func encodeBase64Test(b []byte) string {
	const std = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var out strings.Builder
	for i := 0; i < len(b); i += 3 {
		rem := len(b) - i
		var v uint32
		v |= uint32(b[i]) << 16
		if rem > 1 {
			v |= uint32(b[i+1]) << 8
		}
		if rem > 2 {
			v |= uint32(b[i+2])
		}
		out.WriteByte(std[(v>>18)&0x3F])
		out.WriteByte(std[(v>>12)&0x3F])
		if rem > 1 {
			out.WriteByte(std[(v>>6)&0x3F])
		} else {
			out.WriteByte('=')
		}
		if rem > 2 {
			out.WriteByte(std[v&0x3F])
		} else {
			out.WriteByte('=')
		}
	}
	return out.String()
}
