package agent

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func buildTestPDF(lines []string) []byte {
	var stream bytes.Buffer
	if len(lines) > 0 {
		stream.WriteString("BT\n/F1 12 Tf\n50 740 Td\n")
		for idx, line := range lines {
			if idx > 0 {
				stream.WriteString("0 -18 Td\n")
			}
			escaped := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(line)
			fmt.Fprintf(&stream, "(%s) Tj\n", escaped)
		}
		stream.WriteString("ET")
	}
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
	pdfBuf.WriteString("xref\n0 6\n")
	pdfBuf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&pdfBuf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdfBuf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)
	return pdfBuf.Bytes()
}

func TestExtractPDFTextAndScannedDetection(t *testing.T) {
	pdfBytes := buildTestPDF([]string{
		"OVHcloud VPS Invoice #INV-2026-991",
		"Plan: 4 vCPU 8 GB 80 GB NVMe",
		"Amount: EUR 11.99 / month",
		"Next Renewal: 2027-01-20",
	})

	extracted, pages, err := ExtractPDFText(pdfBytes, 10)
	if err != nil {
		t.Fatalf("ExtractPDFText failed: %v", err)
	}
	if pages != 1 {
		t.Fatalf("expected 1 page, got %d", pages)
	}
	for _, needle := range []string{"OVHcloud VPS Invoice #INV-2026-991\nPlan: 4 vCPU 8 GB 80 GB NVMe", "EUR 11.99", "2027-01-20"} {
		if !strings.Contains(extracted, needle) {
			t.Fatalf("expected extracted PDF text to contain %q, got:\n%s", needle, extracted)
		}
	}

	// Blank / scanned image-only PDF (valid PDF structure, zero text operators)
	blankPDF := buildTestPDF(nil)
	blocks, scannedCnt, err := resolvePDFTextBlocks([]PDFAttachment{
		{Name: "scanned-bill.pdf", Base64: base64.StdEncoding.EncodeToString(blankPDF)},
	})
	if err != nil {
		t.Fatalf("resolvePDFTextBlocks on blank PDF failed: %v", err)
	}
	if len(blocks) != 0 || scannedCnt != 1 {
		t.Fatalf("expected 0 blocks and scannedCnt=1, got blocks=%d scannedCnt=%d", len(blocks), scannedCnt)
	}

	// Invalid header should return clean contextual error
	if _, _, err := ExtractPDFText([]byte("not-a-pdf-file"), 5); err == nil {
		t.Fatalf("expected error on invalid PDF header")
	}
}

func TestCollectNormalizedImagesAndEmailPDFAttachment(t *testing.T) {
	imgs, err := collectNormalizedImages(
		"data:image/png;base64,aGVsbG8=",
		"",
		[]ChatAttachment{
			{Name: "dup.png", ImageBase64: "aGVsbG8=", MIMEType: "image/png"},
			{Name: "second.jpg", ImageBase64: "d29ybGQ=", MIMEType: "image/jpeg"},
		},
	)
	if err != nil {
		t.Fatalf("collectNormalizedImages failed: %v", err)
	}
	if len(imgs) != 2 || imgs[0].MIMEType != "image/png" || imgs[1].Name != "second.jpg" {
		t.Fatalf("unexpected deduplicated images: %+v", imgs)
	}

	// Multipart MIME email with an attached PDF invoice
	pdfBytes := buildTestPDF([]string{
		"Hetzner Cloud Invoice",
		"Total: EUR 6.49 / month",
		"Server IP: 198.51.100.77",
	})
	pdfB64 := base64.StdEncoding.EncodeToString(pdfBytes)
	rawMIME := strings.Join([]string{
		"From: billing@hetzner.com",
		"To: user@example.com",
		"Subject: Your monthly invoice",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="BOUNDARY123"`,
		"",
		"--BOUNDARY123",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Please find your PDF invoice attached.",
		"--BOUNDARY123",
		`Content-Type: application/pdf; name="hetzner-2026-12.pdf"`,
		"Content-Transfer-Encoding: base64",
		`Content-Disposition: attachment; filename="hetzner-2026-12.pdf"`,
		"",
		pdfB64,
		"--BOUNDARY123--",
		"",
	}, "\r\n")

	parsedText, _ := parseRawEmailEnvelope(rawMIME)
	if !strings.Contains(parsedText, "hetzner-2026-12.pdf") || !strings.Contains(parsedText, "198.51.100.77") {
		t.Fatalf("expected MIME email parser to extract PDF attachment text, got:\n%s", parsedText)
	}
}
