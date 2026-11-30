package chunk

import (
	"reply/internal/pkg/enums"
	"context"
	"strings"

	"github.com/gomarkdown/markdown"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type structuredProvider struct{}

type contentBlock struct {
	Type        string
	Text        string
	Title       string
	SectionPath string
}

type heading struct {
	level int
	title string
}

func NewStructuredProvider() Provider {
	return &structuredProvider{}
}

func (p *structuredProvider) Name() string {
	return string(enums.KnowledgeChunkProviderStructured)
}

func (p *structuredProvider) Supports(contentType enums.KnowledgeDocumentContentType) bool {
	switch contentType {
	case enums.KnowledgeDocumentContentTypeHTML, enums.KnowledgeDocumentContentTypeMarkdown:
		return true
	default:
		return false
	}
}

func (p *structuredProvider) Chunk(ctx context.Context, req *ChunkRequest) ([]ChunkResult, error) {
	content := req.Content
	if req.ContentType == enums.KnowledgeDocumentContentTypeMarkdown {
		content = string(markdown.ToHTML([]byte(content), nil, nil))
	}

	blocks := parseStructuredBlocks(content, req.DocumentTitle)
	if len(blocks) == 0 {
		return NewFixedProvider().Chunk(ctx, req)
	}

	results := make([]ChunkResult, 0)
	chunkNo := 0
	for _, block := range mergeAdjacentBlocks(blocks, normalizeOptions(req.Options).TargetTokens) {
		parts := splitPlainText(block.Text, req.Options)
		for _, part := range parts {
			if part == "" {
				continue
			}
			results = append(results, ChunkResult{
				ChunkNo:     chunkNo,
				Title:       block.Title,
				Content:     part,
				ChunkType:   mapBlockType(block.Type),
				SectionPath: block.SectionPath,
				CharCount:   len([]rune(part)),
				TokenCount:  estimateTokenCount(part),
				Metadata: map[string]any{
					"provider":     enums.KnowledgeChunkProviderStructured,
					"blockType":    block.Type,
					"sectionPath":  block.SectionPath,
					"sectionTitle": block.Title,
				},
			})
			chunkNo++
		}
	}
	if len(results) == 0 {
		return NewFixedProvider().Chunk(ctx, req)
	}
	return results, nil
}

func parseStructuredBlocks(content string, documentTitle string) []contentBlock {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}

	parent := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := html.ParseFragment(strings.NewReader(content), parent)
	if err != nil {
		return nil
	}

	var blocks []contentBlock
	var headings []heading
	title := documentTitle
	sectionPath := ""
	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node == nil {
			return
		}
		if node.Type == html.TextNode {
			appendBlock(&blocks, "paragraph", node.Data, title, sectionPath)
			return
		}
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script", "style", "template", "noscript":
				return
			case "h1", "h2", "h3", "h4", "h5", "h6":
				if headingTitle := normalizeText(nodeText(node)); headingTitle != "" {
					level := int(node.Data[1] - '0')
					for len(headings) > 0 && headings[len(headings)-1].level >= level {
						headings = headings[:len(headings)-1]
					}
					headings = append(headings, heading{level: level, title: headingTitle})
					title = headingTitle
					path := make([]string, 0, len(headings))
					for _, item := range headings {
						path = append(path, item.title)
					}
					sectionPath = strings.Join(path, " > ")
				}
				return
			case "p":
				appendBlock(&blocks, "paragraph", nodeText(node), title, sectionPath)
				return
			case "ul", "ol":
				appendBlock(&blocks, "list", listText(node), title, sectionPath)
				return
			case "table":
				for _, row := range tableRows(node) {
					appendBlock(&blocks, "table", row, title, sectionPath)
				}
				return
			case "pre", "code":
				appendBlock(&blocks, "code", nodeText(node), title, sectionPath)
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range nodes {
		walk(node)
	}
	return blocks
}

func appendBlock(blocks *[]contentBlock, blockType string, text string, title string, sectionPath string) {
	text = normalizeText(text)
	if text == "" {
		return
	}
	if sectionPath == "" {
		sectionPath = title
	}
	*blocks = append(*blocks, contentBlock{
		Type:        blockType,
		Text:        text,
		Title:       title,
		SectionPath: sectionPath,
	})
}

func mergeAdjacentBlocks(blocks []contentBlock, target int) []contentBlock {
	merged := make([]contentBlock, 0, len(blocks))
	for _, block := range blocks {
		if len(merged) > 0 && block.Type != "code" {
			previous := &merged[len(merged)-1]
			if previous.Type == block.Type && previous.SectionPath == block.SectionPath &&
				estimateTokenCount(previous.Text)+estimateTokenCount(block.Text) <= target {
				previous.Text += "\n" + block.Text
				continue
			}
		}
		merged = append(merged, block)
	}
	return merged
}

func mapBlockType(blockType string) enums.KnowledgeChunkType {
	switch blockType {
	case "table":
		return enums.KnowledgeChunkTypeTable
	case "code":
		return enums.KnowledgeChunkTypeCode
	default:
		return enums.KnowledgeChunkTypeText
	}
}

func nodeText(node *html.Node) string {
	if node == nil {
		return ""
	}
	var builder strings.Builder
	writeNodeText(&builder, node)
	return builder.String()
}

func writeNodeText(builder *strings.Builder, node *html.Node) {
	if node == nil {
		return
	}
	switch node.Type {
	case html.TextNode:
		builder.WriteString(node.Data)
	case html.ElementNode:
		if shouldSeparate(node.Data) {
			builder.WriteByte(' ')
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeNodeText(builder, child)
	}
	if node.Type == html.ElementNode && shouldSeparate(node.Data) {
		builder.WriteByte(' ')
	}
}

func shouldSeparate(tag string) bool {
	switch tag {
	case "p", "div", "br", "li", "ul", "ol", "blockquote", "pre", "table", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

func listText(node *html.Node) string {
	items := make([]string, 0)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "li" {
			item := normalizeText(nodeText(child))
			if item != "" {
				items = append(items, item)
			}
		}
	}
	return strings.Join(items, " ")
}

func tableRows(node *html.Node) []string {
	rows := make([]string, 0)
	var headers []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n == nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "tr" {
			cells := make([]string, 0)
			hasHeader := false
			hasData := false
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.ElementNode && (child.Data == "td" || child.Data == "th") {
					hasHeader = hasHeader || child.Data == "th"
					hasData = hasData || child.Data == "td"
					cells = append(cells, normalizeText(nodeText(child)))
				}
			}
			if hasHeader && !hasData {
				headers = cells
				return
			}
			values := make([]string, 0, len(cells))
			for i, value := range cells {
				if value == "" {
					continue
				}
				if i < len(headers) && headers[i] != "" {
					value = headers[i] + ": " + value
				}
				values = append(values, value)
			}
			if len(values) > 0 {
				rows = append(rows, strings.Join(values, " | "))
			}
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	if len(rows) == 0 && len(headers) > 0 {
		rows = append(rows, strings.Join(headers, " | "))
	}
	return rows
}
