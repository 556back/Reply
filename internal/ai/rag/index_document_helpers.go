package rag

import (
	"context"
	"fmt"
	"time"

	"reply/internal/ai"

	ragchunk "reply/internal/ai/rag/chunk"
	"reply/internal/ai/rag/vectordb"
	"reply/internal/models"
	"reply/internal/pkg/enums"
)

func (s *index) buildDocumentChunkRequest(document models.KnowledgeDocument, knowledgeBase models.KnowledgeBase) *ragchunk.ChunkRequest {
	return &ragchunk.ChunkRequest{
		KnowledgeBaseID: document.KnowledgeBaseID,
		DocumentID:      document.ID,
		DocumentTitle:   document.Title,
		ContentType:     document.ContentType,
		Content:         document.Content,
		PlainText:       ExtractPlainText(document.Content, document.ContentType),
		Options: ragchunk.ChunkOptions{
			Provider:       firstNonEmptyString(knowledgeBase.ChunkProvider, s.chunkConfig.Provider),
			TargetTokens:   firstPositiveInt(knowledgeBase.ChunkTargetTokens, s.chunkConfig.TargetTokens),
			MaxTokens:      firstPositiveInt(knowledgeBase.ChunkMaxTokens, s.chunkConfig.MaxTokens),
			OverlapTokens:  firstPositiveInt(knowledgeBase.ChunkOverlapTokens, s.chunkConfig.OverlapTokens),
			EnableFallback: s.chunkConfig.EnableFallback,
		},
	}
}

func (s *index) buildDocumentChunks(ctx context.Context, document models.KnowledgeDocument, knowledgeBase models.KnowledgeBase) ([]ragchunk.ChunkResult, error) {
	chunks, err := s.registry.Chunk(ctx, s.buildDocumentChunkRequest(document, knowledgeBase))
	if err != nil {
		return nil, fmt.Errorf("failed to chunk document: %w", err)
	}
	if len(chunks) == 0 {
		return nil, fmt.Errorf("no chunks generated from document")
	}
	return chunks, nil
}

func buildDocumentChunkModels(knowledgeBase models.KnowledgeBase, document models.KnowledgeDocument, chunks []ragchunk.ChunkResult) []models.KnowledgeChunk {
	chunkModels := make([]models.KnowledgeChunk, 0, len(chunks))
	directoryPath := loadKnowledgeDirectoryPath(document.DirectoryID)
	now := time.Now()
	for _, chunk := range chunks {
		providerName := ""
		switch value := chunk.Metadata["provider"].(type) {
		case string:
			providerName = value
		case enums.KnowledgeChunkProvider:
			providerName = string(value)
		}
		chunkModels = append(chunkModels, models.KnowledgeChunk{
			KnowledgeBaseID: knowledgeBase.ID,
			DocumentID:      document.ID,
			ChunkNo:         chunk.ChunkNo,
			Title:           chunk.Title,
			Content:         chunk.Content,
			ContentHash:     buildChunkContentHash(chunk.Content),
			CharCount:       chunk.CharCount,
			TokenCount:      chunk.TokenCount,
			ChunkType:       string(chunk.ChunkType),
			SectionPath:     joinKnowledgeSectionPath(directoryPath, chunk.SectionPath),
			Provider:        providerName,
			VectorID:        buildKnowledgeChunkVectorID(knowledgeBase.ID, document.ID, chunk.ChunkNo),
			Status:          enums.StatusOk,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
	}
	return chunkModels
}

func prepareDocumentVectors(ctx context.Context, document models.KnowledgeDocument, chunks []models.KnowledgeChunk) ([]vectordb.Vector, int, error) {
	vectors := make([]vectordb.Vector, 0, len(chunks))
	dimension := 0
	for _, chunk := range chunks {
		contextPath := chunk.SectionPath
		if contextPath != document.Title {
			contextPath = joinKnowledgeSectionPath(document.Title, contextPath)
		}
		result, err := ai.Embedding.GenerateEmbedding(ctx, contextPath+"\n\n"+chunk.Content)
		if err != nil {
			return nil, 0, fmt.Errorf("generate embedding for chunk %d: %w", chunk.ChunkNo, err)
		}
		dimension = result.Dimension
		vectors = append(vectors, vectordb.Vector{
			ID:     chunk.VectorID,
			Vector: result.Vector,
			Payload: vectordb.ChunkPayload{
				KnowledgeBaseID: chunk.KnowledgeBaseID,
				DocumentID:      document.ID,
				DocumentTitle:   document.Title,
				ChunkNo:         chunk.ChunkNo,
				ChunkType:       chunk.ChunkType,
				SectionPath:     chunk.SectionPath,
				Content:         chunk.Content,
				Title:           chunk.Title,
				Provider:        chunk.Provider,
			},
		})
	}
	return vectors, dimension, nil
}
