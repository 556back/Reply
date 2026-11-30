package rag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"reply/internal/ai"
	"reply/internal/ai/rag/vectordb"
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/knowledgelex"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

type vectorCandidate struct {
	id        string
	baseID    int64
	content   string
	score     float32
	threshold float32
	rank      int
}

type keywordCandidate struct {
	id   int64
	rank int
}

func candidateWindow(topK int) int {
	return max(16, min(topK, 25)*4)
}

func searchVectorCandidates(ctx context.Context, req RetrieveRequest, bases []models.KnowledgeBase, trace *RetrieveTrace) ([]vectorCandidate, error) {
	provider := vectordb.GetProvider()
	if provider == nil {
		return nil, errors.New("vector provider unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	embedding, err := ai.Embedding.GenerateEmbedding(ctx, req.Query)
	trace.EmbeddingMs = time.Since(start).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("query embedding: %w", err)
	}

	start = time.Now()
	defer func() { trace.VectorSearchMs = time.Since(start).Milliseconds() }()
	var hits []vectorCandidate
	var failures error
	for _, base := range bases {
		topK, threshold := resolveKnowledgeBaseSearchOptions(req, &base)
		items, err := provider.Search(ctx, &vectordb.SearchRequest{
			CollectionName: knowledgeCollectionForBase(base.ID, base.OrganizationID), Vector: embedding.Vector,
			TopK: candidateWindow(topK), ScoreThreshold: threshold,
			Filter: &vectordb.SearchFilter{KnowledgeBaseIDs: []int64{base.ID}},
		})
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("vector search for base %d: %w", base.ID, err))
			continue
		}
		trace.VectorBases++
		for i, item := range items {
			if item.ID == "" || math.IsNaN(float64(item.Score)) || math.IsInf(float64(item.Score), 0) {
				continue
			}
			hits = append(hits, vectorCandidate{
				id: item.ID, baseID: base.ID, content: item.Payload.Content,
				score: item.Score, threshold: threshold, rank: i + 1,
			})
		}
	}
	trace.VectorCandidates = len(hits)
	return hits, failures
}

func searchKeywordCandidates(ctx context.Context, req RetrieveRequest, query retrievalQuery, bases []models.KnowledgeBase, trace *RetrieveTrace) ([]keywordCandidate, error) {
	if len(query.keywords) == 0 {
		return nil, nil
	}
	start := time.Now()
	defer func() { trace.KeywordSearchMs = time.Since(start).Milliseconds() }()
	weights := query.postingWeights()
	identifiers := make([]string, 0, len(query.identifiers))
	for text := range query.identifiers {
		identifiers = append(identifiers, knowledgelex.Key(text))
	}
	var hits []keywordCandidate
	var failures error
	for _, base := range bases {
		topK, _ := resolveKnowledgeBaseSearchOptions(req, &base)
		scored, err := repositories.KnowledgeChunkRepository.SearchTerms(sqls.DB().WithContext(ctx), base.ID, weights, identifiers, candidateWindow(topK))
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("keyword search for base %d: %w", base.ID, err))
			continue
		}
		trace.KeywordBases++
		for i, item := range scored {
			hits = append(hits, keywordCandidate{id: item.ChunkID, rank: i + 1})
		}
	}
	trace.KeywordCandidates = len(hits)
	return hits, failures
}

func hydrateHybridCandidates(ctx context.Context, bases []models.KnowledgeBase, lexical []keywordCandidate, dense []vectorCandidate) ([]hybridCandidate, error) {
	db := sqls.DB().WithContext(ctx)
	lexicalByID := make(map[int64]int, len(lexical))
	lexicalIDs := make([]int64, 0, len(lexical))
	for _, hit := range lexical {
		lexicalByID[hit.id] = hit.rank
		lexicalIDs = append(lexicalIDs, hit.id)
	}
	denseByID := make(map[string]vectorCandidate, len(dense))
	vectorIDs := make([]string, 0, len(dense))
	for _, hit := range dense {
		if _, exists := denseByID[hit.id]; !exists {
			denseByID[hit.id] = hit
			vectorIDs = append(vectorIDs, hit.id)
		}
	}
	chunks := make(map[int64]models.KnowledgeChunk)
	for ids := range slices.Chunk(lexicalIDs, 400) {
		rows, err := repositories.KnowledgeChunkRepository.SearchCandidatesByIDs(db, ids, nil)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			chunks[row.ID] = row
		}
	}
	for ids := range slices.Chunk(vectorIDs, 400) {
		rows, err := repositories.KnowledgeChunkRepository.SearchCandidatesByIDs(db, nil, ids)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			chunks[row.ID] = row
		}
	}
	documentIDs := make(map[int64]struct{})
	faqIDs := make(map[int64]struct{})
	for _, chunk := range chunks {
		if chunk.DocumentID > 0 {
			documentIDs[chunk.DocumentID] = struct{}{}
		}
		if chunk.FaqID > 0 {
			faqIDs[chunk.FaqID] = struct{}{}
		}
	}
	documents := make(map[int64]models.KnowledgeDocument)
	for ids := range slices.Chunk(mapKeys(documentIDs), 400) {
		items, err := repositories.KnowledgeDocumentRepository.FindSearchSources(db, ids)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			documents[item.ID] = item
		}
	}
	faqs := make(map[int64]models.KnowledgeFAQ)
	for ids := range slices.Chunk(mapKeys(faqIDs), 400) {
		items, err := repositories.KnowledgeFAQRepository.FindSearchSources(db, ids)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			faqs[item.ID] = item
		}
	}
	allowed := make(map[int64]struct{}, len(bases))
	for _, base := range bases {
		allowed[base.ID] = struct{}{}
	}
	candidates := make([]hybridCandidate, 0, len(chunks))
	for _, chunk := range chunks {
		if _, ok := allowed[chunk.KnowledgeBaseID]; !ok || chunk.Status != enums.StatusOk {
			continue
		}
		candidate, ok := candidateFromChunk(chunk, documents[chunk.DocumentID], faqs[chunk.FaqID])
		if !ok {
			continue
		}
		candidate.lexicalRank = lexicalByID[chunk.ID]
		if vector, found := denseByID[chunk.VectorID]; found && candidate.vectorReady &&
			vector.baseID == chunk.KnowledgeBaseID && vector.content == chunk.Content {
			candidate.vectorRank, candidate.vectorScore, candidate.threshold = vector.rank, vector.score, vector.threshold
		}
		if candidate.lexicalRank > 0 || candidate.vectorRank > 0 {
			candidates = append(candidates, candidate)
		}
	}
	return candidates, nil
}

func mapKeys(ids map[int64]struct{}) []int64 {
	keys := make([]int64, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	return keys
}

func candidateFromChunk(chunk models.KnowledgeChunk, doc models.KnowledgeDocument, faq models.KnowledgeFAQ) (hybridCandidate, bool) {
	result := RetrieveResult{
		KnowledgeBaseID: chunk.KnowledgeBaseID, ChunkID: chunk.ID, ChunkNo: chunk.ChunkNo,
		Title: chunk.Title, SectionPath: chunk.SectionPath, Content: chunk.Content, ChunkType: chunk.ChunkType,
	}
	var aliases []string
	var status enums.KnowledgeDocumentIndexStatus
	switch {
	case chunk.DocumentID > 0 && chunk.FaqID == 0:
		if doc.ID != chunk.DocumentID || doc.KnowledgeBaseID != chunk.KnowledgeBaseID || doc.Status != enums.StatusOk ||
			!keywordIndexAvailable(doc.IndexStatus, doc.IndexedAt) {
			return hybridCandidate{}, false
		}
		result.DocumentID, result.DocumentTitle = doc.ID, doc.Title
		status = doc.IndexStatus
	case chunk.FaqID > 0 && chunk.DocumentID == 0:
		if faq.ID != chunk.FaqID || faq.KnowledgeBaseID != chunk.KnowledgeBaseID || faq.Status != enums.StatusOk ||
			!keywordIndexAvailable(faq.IndexStatus, faq.IndexedAt) {
			return hybridCandidate{}, false
		}
		result.FaqID, result.FaqQuestion = faq.ID, faq.Question
		status = faq.IndexStatus
		_ = json.Unmarshal([]byte(faq.SimilarQuestions), &aliases)
	default:
		return hybridCandidate{}, false
	}
	if result.ChunkType == "" {
		result.ChunkType = string(enums.KnowledgeChunkTypeText)
	}
	return hybridCandidate{result: result, aliases: aliases, vectorReady: status == enums.KnowledgeDocumentIndexStatusIndexed}, true
}

func keywordIndexAvailable(status enums.KnowledgeDocumentIndexStatus, indexedAt *time.Time) bool {
	return status == enums.KnowledgeDocumentIndexStatusIndexed ||
		(status == enums.KnowledgeDocumentIndexStatusFailed && indexedAt != nil)
}
