package services

import (
	"strings"
	"testing"

	"reply/internal/ai/rag"
	"reply/internal/models"
	"reply/internal/pkg/config"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"

	"github.com/mlogclub/simple/sqls"
)

func TestUploadAndRebuildMixedKnowledgeBase(t *testing.T) {
	setupKnowledgeDirectoryTestDB(t)
	if err := sqls.DB().AutoMigrate(&models.KnowledgeChunk{}, &models.KnowledgeChunkTerm{}); err != nil {
		t.Fatal(err)
	}
	previousConfig := config.GetCurrent()
	config.SetCurrent(&config.Config{})
	t.Cleanup(func() { config.SetCurrent(previousConfig) })

	operator := knowledgeDirectoryTestOperator()
	base := createKnowledgeDirectoryTestBase(t, "Return rules", string(enums.KnowledgeBaseTypeFAQ))
	folder, err := KnowledgeDirectoryService.CreateDirectory(request.CreateKnowledgeDirectoryRequest{
		KnowledgeBaseID: base.ID,
		Name:            "Policies",
	}, operator)
	if err != nil {
		t.Fatal(err)
	}
	upload := func(name string) (*models.KnowledgeDocument, bool) {
		t.Helper()
		item, existing, err := KnowledgeDocumentService.UploadKnowledgeDocument(t.Context(), request.UploadKnowledgeDocumentRequest{
			KnowledgeBaseID: base.ID,
			DirectoryID:     folder.ID,
			Filename:        name,
			Reader:          strings.NewReader("# Conditions\n\nKeep your receipt."),
		}, operator)
		if err != nil {
			t.Fatal(err)
		}
		return item, existing
	}
	doc, existing := upload("Returns.MD")
	if existing || doc.Title != "Returns" || doc.SourceName != "Returns.MD" || doc.DirectoryID != folder.ID || !strings.Contains(doc.Content, "<h1>Conditions</h1>") {
		t.Fatalf("unexpected imported document: %#v, existing=%v", doc, existing)
	}
	duplicate, existing := upload("Renamed.md")
	if !existing || duplicate.ID != doc.ID {
		t.Fatalf("duplicate should reuse document %d", doc.ID)
	}

	faq, err := KnowledgeFAQService.CreateKnowledgeFAQ(request.CreateKnowledgeFAQRequest{
		KnowledgeBaseID: base.ID,
		DirectoryID:     folder.ID,
		Question:        "Do I need a receipt?",
		Answer:          "Yes.",
	}, operator)
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{doc, faq} {
		if err := sqls.DB().Model(model).Update("index_status", enums.KnowledgeDocumentIndexStatusIndexed).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := rag.Index.RebuildKnowledgeBaseIndex(t.Context(), base.ID); err != nil {
		t.Fatal(err)
	}
	// There is no vector provider in the test. Both records must have attempted indexing.
	if item := KnowledgeDocumentService.Get(doc.ID); item.IndexStatus != enums.KnowledgeDocumentIndexStatusFailed {
		t.Fatalf("document was not rebuilt: %s", item.IndexStatus)
	}
	if item := KnowledgeFAQService.Get(faq.ID); item.IndexStatus != enums.KnowledgeDocumentIndexStatusFailed {
		t.Fatalf("FAQ was not rebuilt: %s", item.IndexStatus)
	}
	hits, err := rag.Retrieve.Retrieve(t.Context(), rag.RetrieveRequest{KnowledgeBaseIDs: []int64{base.ID}, Query: "Keep your receipt"})
	if err != nil || len(hits) == 0 || hits[0].DocumentID != doc.ID {
		t.Fatalf("document keyword index should work without vectors: hits=%v err=%v", hits, err)
	}
	if err := KnowledgeDocumentService.DeleteKnowledgeDocument(doc.ID); err != nil {
		t.Fatal(err)
	}
	replacement, existing := upload("Returns.md")
	if existing || replacement.ID == doc.ID {
		t.Fatal("file should be importable again after deleting the old document")
	}
}
