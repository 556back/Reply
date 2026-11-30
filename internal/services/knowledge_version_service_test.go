package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"reply/internal/ai/rag"
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

func TestKnowledgeVersionPublishFailureAndRollback(t *testing.T) {
	setupKnowledgeBaseServiceTestDB(t)
	operator := &dto.AuthPrincipal{UserID: 1, Username: "publisher"}
	base, err := KnowledgeBaseService.CreateKnowledgeBase(request.CreateKnowledgeBaseRequest{Name: "Returns"}, operator)
	if err != nil {
		t.Fatal(err)
	}
	db := sqls.DB()
	faq := models.KnowledgeFAQ{
		KnowledgeBaseID: base.ID, Question: "退货时限", Answer: "签收后七天",
		Status: enums.StatusOk, IndexStatus: enums.KnowledgeDocumentIndexStatusIndexed,
	}
	if err := db.Create(&faq).Error; err != nil {
		t.Fatal(err)
	}
	indexFAQ := func(id, namespace int64, answer string) error {
		return repositories.KnowledgeChunkRepository.ReplaceByFaqID(db, id, &models.KnowledgeChunk{
			FaqID: id, KnowledgeBaseID: namespace, Status: enums.StatusOk,
			Content: faq.Question + " " + answer, ChunkType: "faq",
		})
	}
	if err := indexFAQ(faq.ID, base.ID, faq.Answer); err != nil {
		t.Fatal(err)
	}

	checkSearch := func(draft bool, versionID int64, expected string) {
		t.Helper()
		results, err := rag.Retrieve.Retrieve(t.Context(), rag.RetrieveRequest{
			KnowledgeBaseIDs: []int64{base.ID}, Query: faq.Question, Draft: draft,
		})
		if err != nil {
			t.Fatal(err)
		}
		if expected == "" {
			if len(results) != 0 {
				t.Fatalf("unpublished content was retrieved: %+v", results)
			}
			return
		}
		if len(results) != 1 || !strings.Contains(results[0].Content, expected) ||
			results[0].KnowledgeBaseID != base.ID || results[0].KnowledgeVersionID != versionID {
			t.Fatalf("expected %q from base %d, version %d, got %+v", expected, base.ID, versionID, results)
		}
	}
	build := func(_ context.Context, versionID int64) error {
		_, _, items, err := repositories.KnowledgeVersionRepository.ReadContent(db, -versionID)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := indexFAQ(item.ID, -versionID, item.Answer); err != nil {
				return err
			}
			if err := db.Model(&item).UpdateColumn("index_status", enums.KnowledgeDocumentIndexStatusIndexed).Error; err != nil {
				return err
			}
		}
		return nil
	}
	publish := func(currentID int64) *models.KnowledgeVersion {
		t.Helper()
		version, err := KnowledgeVersionService.Publish(request.PublishKnowledgeVersionRequest{
			ID: base.ID, PublishedVersionID: currentID, Note: "Updated returns policy",
		}, operator)
		if err != nil {
			t.Fatal(err)
		}
		return version
	}
	checkSearch(false, 0, "")
	checkSearch(true, 0, "七天")
	v1 := publish(0)
	if _, err := KnowledgeVersionService.Publish(request.PublishKnowledgeVersionRequest{ID: base.ID}, operator); err == nil {
		t.Fatal("a second publication was accepted during the build")
	}
	checkSearch(false, 0, "")
	if err := KnowledgeVersionService.runBuild(build); err != nil {
		t.Fatal(err)
	}
	checkSearch(false, v1.ID, "七天")

	if err := db.Model(&faq).UpdateColumn("answer", "签收后十五天").Error; err != nil {
		t.Fatal(err)
	}
	if err := indexFAQ(faq.ID, base.ID, "签收后十五天"); err != nil {
		t.Fatal(err)
	}
	checkSearch(true, 0, "十五天")
	checkSearch(false, v1.ID, "七天")

	failed := publish(v1.ID)
	if err := KnowledgeVersionService.runBuild(func(context.Context, int64) error { return errors.New("embedding unavailable") }); err != nil {
		t.Fatal(err)
	}
	current := KnowledgeBaseService.Get(base.ID)
	if current.PendingVersionID != 0 || current.PublishedVersionID != v1.ID {
		t.Fatalf("failed build changed the live version: %+v", current)
	}
	if err := KnowledgeVersionService.Rollback(request.RollbackKnowledgeVersionRequest{
		ID: base.ID, PublishedVersionID: v1.ID, VersionID: failed.ID,
	}, operator); err == nil {
		t.Fatal("failed version was accepted for rollback")
	}

	v2 := publish(v1.ID)
	repo := repositories.KnowledgeVersionRepository
	// Simulate a worker that exited before completing its leased task.
	now := time.Now()
	claimed, err := repo.Claim(db, v2.ID, "expired-worker", now.Add(-time.Minute), now.Add(-time.Second))
	if err != nil || !claimed {
		t.Fatalf("claim version: %v, %v", claimed, err)
	}
	if err := KnowledgeVersionService.runBuild(build); err != nil {
		t.Fatal(err)
	}
	checkSearch(false, v2.ID, "十五天")
	_, _, copies, err := repo.ReadContent(db, -v2.ID)
	if err != nil || len(copies) != 1 {
		t.Fatalf("expected one FAQ in the snapshot: %+v, %v", copies, err)
	}
	if KnowledgeFAQService.Get(copies[0].ID) != nil {
		t.Fatal("an immutable FAQ was returned by the editor")
	}

	other := createKnowledgeBaseServiceTestBase(t, "Other")
	if err := KnowledgeVersionService.Rollback(request.RollbackKnowledgeVersionRequest{ID: other.ID, VersionID: v1.ID}, operator); err == nil {
		t.Fatal("rollback allowed using a version belonging to another knowledge base")
	}
	if err := KnowledgeVersionService.Rollback(request.RollbackKnowledgeVersionRequest{
		ID: base.ID, PublishedVersionID: v2.ID, VersionID: v1.ID,
	}, operator); err != nil {
		t.Fatal(err)
	}
	checkSearch(false, v1.ID, "七天")
	checkSearch(true, 0, "十五天")
	paging := &sqls.Paging{Page: 1, Limit: 10}
	history, err := KnowledgeVersionService.List(base.ID, paging)
	if err != nil || paging.Total != 3 || history[0].ID != v2.ID || history[1].Status != enums.KnowledgeVersionStatusFailed {
		t.Fatalf("unexpected version history: %+v, %v", history, err)
	}
}
