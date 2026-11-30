package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"reply/internal/ai/rag/vectordb"
	"reply/internal/models"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

func (s *index) loadDocumentByID(documentID int64) (*models.KnowledgeDocument, error) {
	document := repositories.KnowledgeDocumentRepository.Get(sqls.DB(), documentID)
	if document == nil {
		return nil, fmt.Errorf("document not found: %d", documentID)
	}
	return document, nil
}

func loadKnowledgeDirectoryPath(directoryID int64) string {
	if directoryID <= 0 {
		return ""
	}
	item := repositories.KnowledgeDirectoryRepository.Get(sqls.DB(), directoryID)
	if item == nil {
		return ""
	}
	if item.ParentID <= 0 {
		return item.Name
	}
	parent := repositories.KnowledgeDirectoryRepository.Get(sqls.DB(), item.ParentID)
	if parent == nil {
		return item.Name
	}
	return parent.Name + " / " + item.Name
}

func joinKnowledgeSectionPath(parts ...string) string {
	ret := make([]string, 0, len(parts))
	for _, item := range parts {
		item = strings.TrimSpace(item)
		if item != "" {
			ret = append(ret, item)
		}
	}
	return strings.Join(ret, " / ")
}

func (s *index) loadFAQByID(faqID int64) (*models.KnowledgeFAQ, error) {
	faq := repositories.KnowledgeFAQRepository.Get(sqls.DB(), faqID)
	if faq == nil {
		return nil, fmt.Errorf("faq not found: %d", faqID)
	}
	return faq, nil
}

func (s *index) loadDocumentKnowledgeBase(document models.KnowledgeDocument) (*models.KnowledgeBase, error) {
	return loadIndexKnowledgeBase(document.KnowledgeBaseID)
}

func (s *index) loadFAQKnowledgeBase(faq models.KnowledgeFAQ) (*models.KnowledgeBase, error) {
	return loadIndexKnowledgeBase(faq.KnowledgeBaseID)
}

func loadIndexKnowledgeBase(namespace int64) (*models.KnowledgeBase, error) {
	if namespace < 0 {
		version, err := repositories.KnowledgeVersionRepository.GetIndexVersion(sqls.DB(), -namespace)
		if err != nil {
			return nil, err
		}
		base, err := versionIndexBase(*version)
		return &base, err
	}
	base := repositories.KnowledgeBaseRepository.Get(sqls.DB(), namespace)
	if base == nil {
		return nil, fmt.Errorf("knowledge base not found: %d", namespace)
	}
	return base, nil
}

func versionIndexBase(version models.KnowledgeVersion) (models.KnowledgeBase, error) {
	var base models.KnowledgeBase
	err := json.Unmarshal([]byte(version.Settings), &base)
	base.ID = -version.ID
	return base, err
}

func knowledgeCollectionForBase(namespace, organizationID int64) string {
	if namespace < 0 {
		return fmt.Sprintf("knowledge_version_%d", -namespace)
	}
	if organizationID != 0 {
		return fmt.Sprintf("knowledge_chunks_org_%d", organizationID)
	}
	return knowledgeCollectionName
}

func collectionForStoredChunk(namespace int64) string {
	base, _ := loadIndexKnowledgeBase(namespace)
	if base == nil {
		return knowledgeCollectionForBase(namespace, 0)
	}
	return knowledgeCollectionForBase(namespace, base.OrganizationID)
}

func (s *index) BuildKnowledgeVersionIndex(ctx context.Context, versionID int64) error {
	docs, faqs, err := repositories.KnowledgeVersionRepository.IndexItems(sqls.DB().WithContext(ctx), -versionID)
	if err != nil {
		return err
	}
	for _, id := range docs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.IndexDocumentByID(ctx, id); err != nil {
			return err
		}
	}
	for _, id := range faqs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.IndexFAQByID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *index) RemoveKnowledgeVersionVectors(ctx context.Context, versionID int64) {
	if provider := vectordb.GetProvider(); provider != nil {
		collection := knowledgeCollectionForBase(-versionID, 0)
		if index, err := provider.GetCollection(ctx, collection); err == nil && index != nil {
			if err := provider.DeleteCollection(ctx, collection); err != nil {
				slog.Warn("Deleting knowledge version collection failed", "version_id", versionID, "error", err)
			}
		}
	}
}

func (s *index) RemoveTenantIndexes(ctx context.Context, organizationID int64, versionIDs []int64) error {
	if organizationID <= 0 {
		return fmt.Errorf("invalid tenant index namespace: %d", organizationID)
	}
	provider := vectordb.GetProvider()
	if provider == nil {
		return nil
	}
	owned := map[string]bool{knowledgeCollectionForBase(0, organizationID): true}
	for _, id := range versionIDs {
		owned[knowledgeCollectionForBase(-id, organizationID)] = true
	}
	names, err := provider.ListCollections(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !owned[name] {
			continue
		}
		if err := provider.DeleteCollection(ctx, name); err != nil {
			return err
		}
	}
	return nil
}
