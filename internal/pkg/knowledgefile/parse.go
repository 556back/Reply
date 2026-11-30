package knowledgefile

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/giraffesyo/downmark"
	"github.com/giraffesyo/downmark/convert/docx"
	htmlconv "github.com/giraffesyo/downmark/convert/html"
	"github.com/giraffesyo/downmark/convert/pptx"
	"github.com/giraffesyo/downmark/convert/xlsx"
	"github.com/giraffesyo/pdf"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/text/encoding/simplifiedchinese"
	textunicode "golang.org/x/text/encoding/unicode"
)

const maxContentBytes = 256 << 10

var (
	markdown     = goldmark.New(goldmark.WithExtensions(extension.GFM))
	slideMarker  = regexp.MustCompile(`(?m)^<!-- Slide number: (\d+) -->$`)
	safeDocument = bluemonday.NewPolicy().AllowElements(
		"p", "br", "hr", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote",
		"ul", "ol", "li", "strong", "em", "del", "pre", "code", "table", "thead",
		"tbody", "tr", "th", "td", "div",
	)
	textOnly   = bluemonday.StrictPolicy()
	converters = map[string]downmark.Converter{
		".docx": docx.New(docx.Options{}),
		".pptx": pptx.New(),
		".xlsx": xlsx.New(),
		".htm":  htmlconv.New(htmlconv.Options{}),
		".html": htmlconv.New(htmlconv.Options{}),
	}
	ErrContentTooLarge = errors.New("extracted text exceeds import limit")
	ErrEmpty           = errors.New("no extractable text")
)

func Supports(ext string) bool {
	switch ext {
	case ".txt", ".md", ".markdown", ".csv", ".tsv", ".pdf":
		return true
	default:
		return converters[ext] != nil
	}
}

// Parse normalizes supported files to editable HTML without active content or external resources.
func Parse(ctx context.Context, ext string, data []byte) (string, error) {
	content, err := render(ctx, ext, data)
	if errors.Is(err, downmark.ErrResultTooLarge) || len(content) > maxContentBytes {
		return "", ErrContentTooLarge
	}
	if err != nil {
		return "", err
	}
	content = strings.TrimSpace(safeDocument.Sanitize(content))
	if strings.TrimSpace(html.UnescapeString(textOnly.Sanitize(content))) == "" {
		return "", ErrEmpty
	}
	return content, nil
}

func render(ctx context.Context, ext string, data []byte) (string, error) {
	if ext == ".pdf" {
		return renderPDF(ctx, data)
	}
	var text string
	var err error
	if converter := converters[ext]; converter != nil {
		result, err := converter.Convert(downmark.WithResultLimit(ctx, maxContentBytes), bytes.NewReader(data), downmark.StreamInfo{Extension: ext})
		if err != nil {
			return "", err
		}
		text = result.Markdown
	} else {
		text, err = decodeText(data)
		if err != nil {
			return "", err
		}
	}
	if len(text) > maxContentBytes {
		return "", ErrContentTooLarge
	}
	switch ext {
	case ".txt":
		return renderPlainText(text), nil
	case ".csv":
		return renderTable(ctx, text, ',')
	case ".tsv":
		return renderTable(ctx, text, '\t')
	case ".pptx":
		text = slideMarker.ReplaceAllString(text, "# Slide ${1}")
	}
	var buf bytes.Buffer
	if err := markdown.Convert([]byte(text), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func decodeText(data []byte) (string, error) {
	var err error
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}), bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		data, err = textunicode.UTF16(textunicode.LittleEndian, textunicode.UseBOM).NewDecoder().Bytes(data)
	case !utf8.Valid(data):
		data, err = simplifiedchinese.GB18030.NewDecoder().Bytes(data)
		if bytes.ContainsRune(data, unicode.ReplacementChar) {
			return "", errors.New("invalid text encoding")
		}
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	if err != nil || strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' && r != '\f' }) {
		return "", errors.New("invalid text")
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), nil
}

func renderPlainText(text string) string {
	var buf strings.Builder
	for _, paragraph := range strings.Split(strings.TrimSpace(text), "\n\n") {
		if strings.TrimSpace(paragraph) != "" {
			buf.WriteString("<p>")
			buf.WriteString(strings.ReplaceAll(html.EscapeString(paragraph), "\n", "<br>"))
			buf.WriteString("</p>")
		}
	}
	return buf.String()
}

func renderPDF(ctx context.Context, data []byte) (string, error) {
	var buf strings.Builder
	_, err := pdf.ExtractPages(ctx, bytes.NewReader(data), int64(len(data)), pdf.Options{
		Limits: pdf.Limits{MaxStreamBytes: 8 << 20, MaxGlyphsPerPage: 50000, MaxOperatorsPerPage: 250000},
	}, func(page pdf.Page) error {
		text := strings.TrimSpace(page.Text())
		if text == "" {
			return nil
		}
		fmt.Fprintf(&buf, "<h2>Page %d</h2>", page.Number)
		buf.WriteString(renderPlainText(text))
		if buf.Len() > maxContentBytes {
			return ErrContentTooLarge
		}
		return nil
	})
	if err == nil && buf.Len() == 0 {
		return "", ErrEmpty
	}
	return buf.String(), err
}

func renderTable(ctx context.Context, text string, delimiter rune) (string, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter
	var buf strings.Builder
	buf.WriteString("<table>")
	for header := true; ; header = false {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		open, close := "<td>", "</td>"
		if header {
			open, close = "<th>", "</th>"
			buf.WriteString("<thead>")
		}
		buf.WriteString("<tr>")
		for _, cell := range row {
			buf.WriteString(open)
			buf.WriteString(html.EscapeString(cell))
			buf.WriteString(close)
			if buf.Len() > maxContentBytes {
				return "", ErrContentTooLarge
			}
		}
		buf.WriteString("</tr>")
		if header {
			buf.WriteString("</thead>")
		}
	}
	buf.WriteString("</table>")
	return buf.String(), nil
}
