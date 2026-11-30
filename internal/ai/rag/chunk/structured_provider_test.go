package chunk

import (
	"strings"
	"testing"

	"reply/internal/pkg/enums"
)

func TestStructuredChunkPreservesSectionsAndTableHeaders(t *testing.T) {
	results, err := NewStructuredProvider().Chunk(t.Context(), &ChunkRequest{
		ContentType:   enums.KnowledgeDocumentContentTypeHTML,
		DocumentTitle: "Returns",
		Content: "<h2>Conditions</h2><p>Receipt required.</p><p>Keep the label.</p>" +
			"<h2>Deadlines</h2><table><tr><th>SKU</th><th>Country</th><th>Days</th></tr>" +
			"<tr><td></td><td>CN</td><td>30</td></tr></table>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("chunks = %#v, want one per section", results)
	}
	if results[0].SectionPath != "Conditions" || !strings.Contains(results[0].Content, "Keep the label") {
		t.Fatalf("wrong paragraph chunk: %#v", results[0])
	}
	table := results[1]
	if table.ChunkType != enums.KnowledgeChunkTypeTable || table.SectionPath != "Deadlines" || table.Content != "Country: CN | Days: 30" {
		t.Fatalf("wrong table chunk: %#v", table)
	}
}

func TestLongChineseParagraphIsSplitWithinTokenLimit(t *testing.T) {
	text := strings.Repeat("中文内容", 60)
	chunks := splitPlainText(text, ChunkOptions{TargetTokens: 40, MaxTokens: 50})
	if strings.Join(chunks, "") != text {
		t.Fatal("chunking dropped or repeated content")
	}
	for _, chunk := range chunks {
		if estimateTokenCount(chunk) > 50 {
			t.Fatalf("chunk exceeds maximum: %q", chunk)
		}
	}
}
