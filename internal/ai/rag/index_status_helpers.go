package rag

import (
	"errors"
	"time"

	"reply/internal/pkg/enums"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

func (s *index) markDocumentIndexPending(documentID int64) error {
	return repositories.KnowledgeDocumentRepository.Updates(sqls.DB(), documentID, map[string]any{
		"index_status": enums.KnowledgeDocumentIndexStatusPending,
		"indexed_at":   nil,
		"index_error":  "",
		"updated_at":   time.Now(),
	})
}

func (s *index) markDocumentIndexIndexed(documentID int64) error {
	now := time.Now()
	return repositories.KnowledgeDocumentRepository.Updates(sqls.DB(), documentID, map[string]any{
		"index_status": enums.KnowledgeDocumentIndexStatusIndexed,
		"indexed_at":   &now,
		"index_error":  "",
		"updated_at":   now,
	})
}

func (s *index) markDocumentIndexFailed(documentID int64, err error) error {
	return repositories.KnowledgeDocumentRepository.Updates(sqls.DB(), documentID, failedIndexColumns(err))
}

func (s *index) markFAQIndexPending(faqID int64) error {
	return repositories.KnowledgeFAQRepository.Updates(sqls.DB(), faqID, map[string]any{
		"index_status": enums.KnowledgeDocumentIndexStatusPending,
		"indexed_at":   nil,
		"index_error":  "",
		"updated_at":   time.Now(),
	})
}

func (s *index) markFAQIndexIndexed(faqID int64) error {
	now := time.Now()
	return repositories.KnowledgeFAQRepository.Updates(sqls.DB(), faqID, map[string]any{
		"index_status": enums.KnowledgeDocumentIndexStatusIndexed,
		"indexed_at":   &now,
		"index_error":  "",
		"updated_at":   now,
	})
}

func (s *index) markFAQIndexFailed(faqID int64, err error) error {
	return repositories.KnowledgeFAQRepository.Updates(sqls.DB(), faqID, failedIndexColumns(err))
}

func failedIndexColumns(err error) map[string]any {
	now := time.Now()
	var indexedAt *time.Time
	var vectorErr *vectorIndexError
	if errors.As(err, &vectorErr) {
		indexedAt = &now
	}
	return map[string]any{
		"index_status": enums.KnowledgeDocumentIndexStatusFailed,
		"index_error":  truncateIndexError(err),
		"indexed_at":   indexedAt,
		"updated_at":   now,
	}
}

func truncateIndexError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if len(message) <= 1000 {
		return message
	}
	return message[:1000]
}
