package agent

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
	"github.com/renewa/renewa/internal/ledger"
)

const (
	MaxPDFBytes         = 20 * 1024 * 1024 // 20 MiB per PDF
	MaxPDFsPerRequest   = 4
	MaxImagesPerRequest = 8
	DefaultMaxPDFPages  = 15
	MaxPDFExtractedLen  = 32000
)

// PDFAttachment carries an uploaded PDF invoice (raw base64 and/or browser-extracted text).
type PDFAttachment struct {
	Name          string `json:"name,omitempty"`
	Base64        string `json:"base64,omitempty"`
	ExtractedText string `json:"extractedText,omitempty"`
}

// ExtractPDFText parses a native text-layer PDF in pure Go (zero CGO) and reconstructs row-aligned text.
func ExtractPDFText(raw []byte, maxPages int) (text string, totalPages int, err error) {
	if len(raw) == 0 {
		return "", 0, ledger.NewError(http.StatusBadRequest, "EMPTY_PDF", "PDF 文件内容为空")
	}
	if len(raw) > MaxPDFBytes {
		return "", 0, ledger.NewError(
			http.StatusRequestEntityTooLarge,
			"PDF_TOO_LARGE",
			fmt.Sprintf("单个 PDF 账单大小不能超过 %d MiB", MaxPDFBytes/(1024*1024)),
		)
	}
	headerWindow := raw
	if len(headerWindow) > 1024 {
		headerWindow = headerWindow[:1024]
	}
	if !bytes.Contains(headerWindow, []byte("%PDF-")) {
		return "", 0, ledger.NewError(http.StatusBadRequest, "INVALID_PDF_HEADER", "文件不是有效的 PDF 格式（缺少 %PDF- 文件头）")
	}
	if maxPages <= 0 {
		maxPages = DefaultMaxPDFPages
	}

	defer func() {
		if rec := recover(); rec != nil {
			text = ""
			totalPages = 0
			err = ledger.NewError(http.StatusBadRequest, "CORRUPT_PDF", fmt.Sprintf("解析 PDF 账单结构异常: %v", rec))
		}
	}()

	reader, rErr := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if rErr != nil {
		return "", 0, ledger.NewError(http.StatusBadRequest, "INVALID_PDF", fmt.Sprintf("无法打开 PDF 账单（可能已加密或损坏）: %v", rErr))
	}

	totalPages = reader.NumPage()
	limitPages := totalPages
	if limitPages > maxPages {
		limitPages = maxPages
	}

	var pageTexts []string
	totalLen := 0
	for pageNum := 1; pageNum <= limitPages; pageNum++ {
		page := reader.Page(pageNum)
		if page.V.IsNull() {
			continue
		}

		pageStr := extractPageTextRowAware(page)
		if pageStr == "" {
			if plain, pErr := page.GetPlainText(nil); pErr == nil {
				pageStr = cleanPDFWhitespace(plain)
			}
		}
		if pageStr == "" {
			continue
		}

		formatted := pageStr
		if totalPages > 1 {
			formatted = fmt.Sprintf("--- 第 %d / %d 页 ---\n%s", pageNum, totalPages, pageStr)
		}
		pageTexts = append(pageTexts, formatted)
		totalLen += len(formatted)
		if totalLen >= MaxPDFExtractedLen {
			break
		}
	}

	joined := strings.TrimSpace(strings.Join(pageTexts, "\n\n"))
	if len(joined) > MaxPDFExtractedLen {
		joined = strings.TrimSpace(joined[:MaxPDFExtractedLen])
	}
	return joined, totalPages, nil
}

func extractPageTextRowAware(page pdf.Page) string {
	content := page.Content()
	if len(content.Text) == 0 {
		return ""
	}

	type pdfRow struct {
		y     float64
		items []pdf.Text
	}
	var rows []pdfRow
	for _, seg := range content.Text {
		if seg.S == "" {
			continue
		}
		tol := seg.FontSize * 0.35
		if tol < 2.5 {
			tol = 2.5
		}
		placed := false
		for i := range rows {
			if math.Abs(rows[i].y-seg.Y) <= tol {
				rows[i].items = append(rows[i].items, seg)
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, pdfRow{y: seg.Y, items: []pdf.Text{seg}})
		}
	}

	// PDF Y-axis increases bottom-to-top; sort rows top-to-bottom (descending Y)
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].y > rows[j].y
	})

	var lines []string
	for _, row := range rows {
		sort.SliceStable(row.items, func(i, j int) bool {
			return row.items[i].X < row.items[j].X
		})
		var line strings.Builder
		var prevEnd float64
		var hasPrev bool
		for _, seg := range row.items {
			if hasPrev {
				gapThreshold := seg.FontSize * 0.22
				if gapThreshold < 1.5 {
					gapThreshold = 1.5
				}
				if seg.X-prevEnd > gapThreshold && !strings.HasSuffix(line.String(), " ") && !strings.HasPrefix(seg.S, " ") {
					line.WriteByte(' ')
				}
			}
			line.WriteString(seg.S)
			w := seg.W
			if w <= 0 && seg.FontSize > 0 {
				w = float64(len([]rune(seg.S))) * seg.FontSize * 0.5
			}
			prevEnd = seg.X + w
			hasPrev = true
		}
		cleaned := cleanPDFWhitespace(line.String())
		if cleaned != "" {
			lines = append(lines, cleaned)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func cleanPDFWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if r == '\r' || r == '\n' {
			b.WriteByte('\n')
			lastSpace = false
			continue
		}
		if r == '\u0000' || (!unicode.IsPrint(r) && !unicode.IsSpace(r)) {
			continue
		}
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func decodeBase64PDF(rawB64 string) ([]byte, error) {
	trimmed := strings.TrimSpace(rawB64)
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.Index(trimmed, ","); comma > 0 {
			trimmed = trimmed[comma+1:]
		}
	}
	trimmed = strings.TrimSpace(trimmed)
	decoded, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, ledger.NewError(http.StatusBadRequest, "INVALID_PDF_BASE64", fmt.Sprintf("PDF Base64 解码失败: %v", err))
		}
	}
	return decoded, nil
}

func countNonSpaceRunes(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// resolvePDFTextBlocks extracts text from PDFAttachment items, returning formatted sections and how many valid PDFs had no text layer.
func resolvePDFTextBlocks(pdfs []PDFAttachment) (blocks []string, scannedNoTextCount int, err error) {
	if len(pdfs) == 0 {
		return nil, 0, nil
	}
	if len(pdfs) > MaxPDFsPerRequest {
		return nil, 0, ledger.NewError(
			http.StatusBadRequest,
			"TOO_MANY_PDFS",
			fmt.Sprintf("单次最多支持上传 %d 份 PDF 账单", MaxPDFsPerRequest),
		)
	}

	for idx, item := range pdfs {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = fmt.Sprintf("invoice-%d.pdf", idx+1)
		}

		clientText := cleanPDFWhitespace(item.ExtractedText)
		var serverText string
		var pageCount int

		if strings.TrimSpace(item.Base64) != "" {
			rawBytes, dErr := decodeBase64PDF(item.Base64)
			if dErr != nil {
				return nil, 0, fmt.Errorf("附件「%s」解码失败: %w", name, dErr)
			}
			extracted, pages, eErr := ExtractPDFText(rawBytes, DefaultMaxPDFPages)
			if eErr != nil && clientText == "" {
				return nil, 0, fmt.Errorf("附件「%s」解析失败: %w", name, eErr)
			}
			serverText = extracted
			pageCount = pages
		}

		chosen := serverText
		if countNonSpaceRunes(clientText) >= countNonSpaceRunes(serverText) && countNonSpaceRunes(clientText) > 0 {
			chosen = clientText
		}

		if countNonSpaceRunes(chosen) == 0 {
			scannedNoTextCount++
			continue
		}

		header := fmt.Sprintf("[PDF 账单附件: %s]", name)
		if pageCount > 0 {
			header = fmt.Sprintf("[PDF 账单附件: %s (共 %d 页)]", name, pageCount)
		}
		blocks = append(blocks, header+"\n"+chosen)
	}
	return blocks, scannedNoTextCount, nil
}

// collectNormalizedImages merges legacy single-image fields with multi-image slices, deduplicating and enforcing limits.
func collectNormalizedImages(singleB64, singleMime string, list []ChatAttachment) ([]ChatAttachment, error) {
	out := make([]ChatAttachment, 0, len(list)+1)
	seen := make(map[string]struct{}, len(list)+1)

	addOne := func(name, rawB64, rawMime string) {
		cleanB64, cleanMime := normalizeBase64Image(rawB64, rawMime)
		if cleanB64 == "" {
			return
		}
		sigKey := cleanB64
		if len(sigKey) > 256 {
			sigKey = fmt.Sprintf("%d:%s:%s", len(cleanB64), cleanB64[:128], cleanB64[len(cleanB64)-128:])
		}
		if _, exists := seen[sigKey]; exists {
			return
		}
		seen[sigKey] = struct{}{}
		out = append(out, ChatAttachment{
			Name:        strings.TrimSpace(name),
			ImageBase64: cleanB64,
			MIMEType:    cleanMime,
		})
	}

	addOne("", singleB64, singleMime)
	for _, item := range list {
		addOne(item.Name, item.ImageBase64, item.MIMEType)
	}

	if len(out) > MaxImagesPerRequest {
		return nil, ledger.NewError(
			http.StatusBadRequest,
			"TOO_MANY_IMAGES",
			fmt.Sprintf("单次最多支持同时解析 %d 张图片或扫描页", MaxImagesPerRequest),
		)
	}
	return out, nil
}
