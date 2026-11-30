package knowledgefile

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestParseTextFormats(t *testing.T) {
	gb18030, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("退款规则"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		extension string
		data      []byte
		want      []string
	}{
		{".txt", gb18030, []string{"退款规则"}},
		{".txt", []byte("Line one\r\nLine two < 3"), []string{"Line one<br>Line two &lt; 3"}},
		{".md", []byte("# Returns\n\n| Product | Days |\n| --- | --- |\n| Shoes | 30 |"), []string{"<h1>Returns</h1>", "<th>Days</th>", "<td>30</td>"}},
		{".csv", []byte("SKU,Notes\nR1,\"Blue, large\""), []string{"<th>SKU</th>", "<td>Blue, large</td>"}},
		{".tsv", []byte("SKU\tNotes\nR1\tBlue"), []string{"<th>Notes</th>", "<td>Blue</td>"}},
		{".html", []byte("<h2>Returns</h2><p>Within 30 days</p><script>bad()</script><img src='https://invalid.example/image'>"), []string{"<h2>Returns</h2>", "Within 30 days"}},
	}
	for _, tc := range cases {
		t.Run(tc.extension, func(t *testing.T) {
			content, err := Parse(t.Context(), tc.extension, tc.data)
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range tc.want {
				if !strings.Contains(content, fragment) {
					t.Errorf("expected %q in %q", fragment, content)
				}
			}
			for _, fragment := range []string{"<script", "bad()", "invalid.example", "<img"} {
				if strings.Contains(content, fragment) {
					t.Errorf("unexpected %q in %q", fragment, content)
				}
			}
		})
	}
}

func TestParseOfficeAndPDF(t *testing.T) {
	doc := buildArchive(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Return instructions</w:t></w:r></w:p></w:body></w:document>`,
	})
	deck := buildArchive(t, map[string]string{
		"ppt/presentation.xml":            `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":           `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Return policy</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`,
	})
	workbook := excelize.NewFile()
	defer workbook.Close()
	if err := workbook.SetSheetRow("Sheet1", "A1", &[]string{"Item", "Days"}); err != nil {
		t.Fatal(err)
	}
	if err := workbook.SetSheetRow("Sheet1", "A2", &[]string{"Shoes", "30"}); err != nil {
		t.Fatal(err)
	}
	sheet, err := workbook.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		extension string
		data      []byte
		want      []string
	}{
		{".docx", doc, []string{"Return instructions"}},
		{".pptx", deck, []string{"<h1>Slide 1</h1>", "Return policy"}},
		{".xlsx", sheet.Bytes(), []string{"Sheet1", "<th>Days</th>", "<td>30</td>"}},
		{".pdf", buildPDF("BT /F1 12 Tf 20 50 Td (Return policy) Tj ET"), []string{"<h2>Page 1</h2>", "Return policy"}},
	} {
		t.Run(tc.extension, func(t *testing.T) {
			content, err := Parse(t.Context(), tc.extension, tc.data)
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range tc.want {
				if !strings.Contains(content, fragment) {
					t.Errorf("expected %q in %q", fragment, content)
				}
			}
		})
	}
}

func TestParseRejectsEmptyInvalidAndOversizedFiles(t *testing.T) {
	if _, err := Parse(t.Context(), ".pdf", buildPDF("")); !errors.Is(err, ErrEmpty) {
		t.Fatalf("textless PDF error = %v", err)
	}
	if _, err := Parse(t.Context(), ".docx", []byte("fake")); err == nil {
		t.Fatal("accepted a broken DOCX")
	}
	if _, err := Parse(t.Context(), ".csv", []byte("SKU,Notes\nR1,Blue,Extra")); err == nil {
		t.Fatal("accepted a CSV row with an extra column")
	}
	if _, err := Parse(t.Context(), ".txt", bytes.Repeat([]byte("A"), maxContentBytes+1)); !errors.Is(err, ErrContentTooLarge) {
		t.Fatalf("oversized file error = %v", err)
	}
}

func buildArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	for name, data := range files {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return content.Bytes()
}

func buildPDF(stream string) []byte {
	var content bytes.Buffer
	content.WriteString("%PDF-1.4\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = content.Len()
		fmt.Fprintf(&content, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xrefOffset := content.Len()
	fmt.Fprintf(&content, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&content, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&content, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset)
	return content.Bytes()
}
