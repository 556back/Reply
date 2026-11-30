package rag

import (
	"context"
	"fmt"
	"log/slog"

	"reply/internal/ai/rag/vectordb"
	"reply/internal/models"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

// A vector failure can happen after the searchable SQL index is committed.
type vectorIndexError struct{ err error }

func (e *vectorIndexError) Error() string { return e.err.Error() }
func (e *vectorIndexError) Unwrap() error { return e.err }

func (s *index) runDocumentIndex(ctx context.Context, document models.KnowledgeDocument, knowledgeBase models.KnowledgeBase) ([]vectordb.Vector, int, error) {
	existingChunks := repositories.KnowledgeChunkRepository.FindByDocumentID(sqls.DB(), document.ID)
	chunks, err := s.buildDocumentChunks(ctx, document, knowledgeBase)
	if err != nil {
		return nil, 0, err
	}

	chunkModels := buildDocumentChunkModels(knowledgeBase, document, chunks)
	if err := repositories.KnowledgeChunkRepository.ReplaceByDocumentID(sqls.DB(), document.ID, chunkModels); err != nil {
		return nil, 0, fmt.Errorf("failed to save document keyword index: %w", err)
	}

	provider := vectordb.GetProvider()
	if provider == nil {
		return nil, len(chunks), &vectorIndexError{fmt.Errorf("vectordb provider not initialized")}
	}
	vectors, dimension, err := prepareDocumentVectors(ctx, document, chunkModels)
	if err != nil {
		return nil, len(chunks), &vectorIndexError{err}
	}
	if err := s.replaceVectors(ctx, provider, knowledgeCollectionForBase(knowledgeBase.ID, knowledgeBase.OrganizationID), existingChunks, vectors, dimension); err != nil {
		return nil, len(chunks), &vectorIndexError{err}
	}
	return vectors, len(chunks), nil
}

func (s *index) runFAQIndex(ctx context.Context, faq models.KnowledgeFAQ, knowledgeBase models.KnowledgeBase) error {
	existingChunks := repositories.KnowledgeChunkRepository.FindByFaqID(sqls.DB(), faq.ID)
	content := buildFAQChunkContent(faq)
	if content == "" {
		return fmt.Errorf("faq content is empty")
	}
	chunk, _ := buildFAQChunkModel(knowledgeBase, faq, content)
	if err := repositories.KnowledgeChunkRepository.ReplaceByFaqID(sqls.DB(), faq.ID, &chunk); err != nil {
		return fmt.Errorf("failed to save FAQ keyword index: %w", err)
	}

	provider := vectordb.GetProvider()
	if provider == nil {
		return &vectorIndexError{fmt.Errorf("vectordb provider not initialized")}
	}
	vector, dimension, err := prepareFAQVector(ctx, faq, chunk)
	if err != nil {
		return &vectorIndexError{err}
	}
	if err := s.replaceVectors(ctx, provider, knowledgeCollectionForBase(knowledgeBase.ID, knowledgeBase.OrganizationID), existingChunks, []vectordb.Vector{vector}, dimension); err != nil {
		return &vectorIndexError{err}
	}
	return nil
}

func (s *index) replaceVectors(ctx context.Context, provider vectordb.Provider, collectionName string, existingChunks []models.KnowledgeChunk, vectors []vectordb.Vector, dimension int) error {
	if err := s.ensureCollection(ctx, provider, collectionName, dimension); err != nil {
		return err
	}

	if err := provider.UpsertVectors(ctx, collectionName, vectors); err != nil {
		return fmt.Errorf("failed to upsert vectors: %w", err)
	}
	if staleVectorIDs := s.collectStaleVectorIDs(existingChunks, vectors); len(staleVectorIDs) > 0 {
		if err := provider.DeleteVectors(ctx, collectionName, staleVectorIDs); err != nil {
			slog.Error("Failed to delete superseded knowledge vectors", "error", err)
		}
	}
	return nil
}

func (s *index) collectStaleVectorIDs(existingChunks []models.KnowledgeChunk, currentVectors []vectordb.Vector) []string {
	currentVectorIDs := make(map[string]struct{}, len(currentVectors))
	for _, vector := range currentVectors {
		if vector.ID == "" {
			continue
		}
		currentVectorIDs[vector.ID] = struct{}{}
	}
	staleVectorIDs := make([]string, 0, len(existingChunks))
	for _, chunk := range existingChunks {
		if chunk.VectorID == "" {
			continue
		}
		if _, ok := currentVectorIDs[chunk.VectorID]; ok {
			continue
		}
		staleVectorIDs = append(staleVectorIDs, chunk.VectorID)
	}
	return staleVectorIDs
}
