package rag

import (
	"context"
	"fmt"
	"time"

	"reply/internal/ai"
	"reply/internal/ai/rag/vectordb"
	"reply/internal/models"
	"reply/internal/pkg/enums"
)

func buildFAQChunkModel(knowledgeBase models.KnowledgeBase, faq models.KnowledgeFAQ, content string) (models.KnowledgeChunk, string) {
	chunkID := buildKnowledgeFAQChunkVectorID(knowledgeBase.ID, faq.ID, 0)
	now := time.Now()
	sectionPath := loadKnowledgeDirectoryPath(faq.DirectoryID)
	return models.KnowledgeChunk{
		KnowledgeBaseID: knowledgeBase.ID,
		FaqID:           faq.ID,
		ChunkNo:         0,
		Title:           faq.Question,
		Content:         content,
		ContentHash:     buildChunkContentHash(content),
		CharCount:       len([]rune(content)),
		TokenCount:      len([]rune(content)) / 2,
		ChunkType:       string(enums.KnowledgeChunkTypeFAQ),
		SectionPath:     sectionPath,
		Provider:        string(enums.KnowledgeChunkProviderFAQ),
		VectorID:        chunkID,
		Status:          enums.StatusOk,
		CreatedAt:       now,
		UpdatedAt:       now,
	}, chunkID
}

func prepareFAQVector(ctx context.Context, faq models.KnowledgeFAQ, chunk models.KnowledgeChunk) (vectordb.Vector, int, error) {
	embeddingResult, err := ai.Embedding.GenerateEmbedding(ctx, chunk.Content)
	if err != nil {
		return vectordb.Vector{}, 0, fmt.Errorf("failed to generate embedding for faq %d: %w", faq.ID, err)
	}
	vector := vectordb.Vector{
		ID:     chunk.VectorID,
		Vector: embeddingResult.Vector,
		Payload: vectordb.ChunkPayload{
			KnowledgeBaseID: chunk.KnowledgeBaseID,
			FaqID:           faq.ID,
			FaqQuestion:     faq.Question,
			ChunkNo:         0,
			ChunkType:       string(enums.KnowledgeChunkTypeFAQ),
			SectionPath:     chunk.SectionPath,
			Content:         chunk.Content,
			Title:           faq.Question,
			Provider:        string(enums.KnowledgeChunkProviderFAQ),
		},
	}
	return vector, embeddingResult.Dimension, nil
}
