package rag

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"reply/internal/ai"
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

type retrieve struct {
}

var Retrieve = &retrieve{}

func (s *retrieve) Retrieve(ctx context.Context, req RetrieveRequest) ([]RetrieveResult, error) {
	results, _, err := s.RetrieveWithTrace(ctx, req)
	return results, err
}

type RetrieveTrace struct {
	EmbeddingMs       int64
	VectorSearchMs    int64
	KeywordSearchMs   int64
	HydrateMs         int64
	RerankMs          int64
	VectorBases       int
	KeywordBases      int
	KnowledgeBases    map[int64]models.KnowledgeBase `json:"-"`
	VectorCandidates  int
	KeywordCandidates int
}

func (s *retrieve) RetrieveWithTrace(ctx context.Context, req RetrieveRequest) ([]RetrieveResult, *RetrieveTrace, error) {
	ctx = ai.WithOrganization(ctx, req.OrganizationID)
	trace := &RetrieveTrace{}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		return nil, trace, nil
	}
	bases, logicalIDs, err := s.loadRetrievableKnowledgeBases(normalizeKnowledgeBaseIDs(req.KnowledgeBaseIDs), req.OrganizationID, req.Draft)
	if err != nil {
		return nil, trace, err
	}
	trace.KnowledgeBases = make(map[int64]models.KnowledgeBase, len(bases))
	for _, base := range bases {
		trace.KnowledgeBases[logicalIDs[base.ID]] = base
	}
	if len(bases) == 0 {
		return nil, trace, nil
	}

	query := analyzeRetrievalQuery(req.Query)
	var dense []vectorCandidate
	var lexical []keywordCandidate
	var vectorErr, keywordErr error
	var search sync.WaitGroup
	search.Go(func() { dense, vectorErr = searchVectorCandidates(ctx, req, bases, trace) })
	search.Go(func() { lexical, keywordErr = searchKeywordCandidates(ctx, req, query, bases, trace) })
	search.Wait()
	if err := ctx.Err(); err != nil {
		return nil, trace, err
	}
	if trace.VectorBases == 0 && trace.KeywordBases == 0 {
		return nil, trace, errors.Join(vectorErr, keywordErr)
	}
	if vectorErr != nil || keywordErr != nil {
		slog.Debug("Knowledge retrieval used available search paths",
			"vector_failed", vectorErr != nil, "keyword_failed", keywordErr != nil,
			"vector_candidates", trace.VectorCandidates, "keyword_candidates", trace.KeywordCandidates)
	}

	start := time.Now()
	candidates, err := hydrateHybridCandidates(ctx, bases, lexical, dense)
	trace.HydrateMs = time.Since(start).Milliseconds()
	if err != nil {
		return nil, trace, err
	}

	ranked := rankHybridCandidates(query, candidates)
	limit := resolveRerankLimit(req.RerankLimit, resolveDefaultRerankLimit(bases))
	if limit > 0 {
		rerankCandidates(ctx, req.Query, ranked, trace)
	}
	if err := ctx.Err(); err != nil {
		return nil, trace, err
	}
	results := limitHybridResults(req, bases, ranked, limit)
	for i := range results {
		namespace := results[i].KnowledgeBaseID
		if namespace < 0 {
			results[i].KnowledgeVersionID = -namespace
			results[i].KnowledgeBaseID = logicalIDs[namespace]
		}
	}
	return results, trace, nil
}

func limitHybridResults(req RetrieveRequest, bases []models.KnowledgeBase, ranked []rankedCandidate, limit int) []RetrieveResult {
	budgets := make(map[int64]int, len(bases))
	for _, base := range bases {
		topK, _ := resolveKnowledgeBaseSearchOptions(req, &base)
		budgets[base.ID] = topK
	}
	var results []RetrieveResult
	for _, hit := range ranked {
		id := hit.result.KnowledgeBaseID
		if budgets[id] <= 0 {
			continue
		}
		results = append(results, hit.result)
		budgets[id]--
		if limit > 0 && len(results) >= limit {
			break
		}
	}
	return results
}

func (s *retrieve) GetKnowledgeBaseStats(ctx context.Context, knowledgeBaseID int64) (*KnowledgeBaseStats, error) {
	knowledgeBase := repositories.KnowledgeBaseRepository.Get(repositories.ForOrganization(sqls.DB(), 0), knowledgeBaseID)
	if knowledgeBase == nil {
		return nil, fmt.Errorf("knowledge base not found")
	}

	documentCount := repositories.KnowledgeDocumentRepository.CountByKnowledgeBaseID(sqls.DB(), knowledgeBaseID)
	chunkCount := repositories.KnowledgeChunkRepository.CountByKnowledgeBaseID(sqls.DB(), knowledgeBaseID)

	publishedCount := repositories.KnowledgeDocumentRepository.Count(sqls.DB(), sqls.NewCnd().
		Eq("knowledge_base_id", knowledgeBaseID).
		Eq("status", enums.StatusOk))

	return &KnowledgeBaseStats{
		KnowledgeBaseID: knowledgeBaseID,
		DocumentCount:   documentCount,
		PublishedCount:  publishedCount,
		ChunkCount:      chunkCount,
		VectorCount:     int(chunkCount),
	}, nil
}

func normalizeKnowledgeBaseIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	normalized := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		normalized = append(normalized, id)
	}
	return normalized
}

func resolveKnowledgeBaseSearchOptions(req RetrieveRequest, knowledgeBase *models.KnowledgeBase) (int, float32) {
	topK := req.TopK
	if topK <= 0 && knowledgeBase != nil && knowledgeBase.DefaultTopK > 0 {
		topK = knowledgeBase.DefaultTopK
	}
	if topK <= 0 {
		topK = 8
	}

	scoreThreshold := float32(req.ScoreThreshold)
	if scoreThreshold <= 0 && knowledgeBase != nil && knowledgeBase.DefaultScoreThreshold > 0 {
		scoreThreshold = float32(knowledgeBase.DefaultScoreThreshold)
	}
	if scoreThreshold <= 0 {
		scoreThreshold = 0.3
	}
	return topK, scoreThreshold
}

func (s *retrieve) loadRetrievableKnowledgeBases(ids []int64, organizationID int64, draft bool) ([]models.KnowledgeBase, map[int64]int64, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	items := repositories.KnowledgeBaseRepository.Find(repositories.ForOrganization(sqls.DB(), organizationID), sqls.NewCnd().In("id", ids))
	allowed := make(map[int64]models.KnowledgeBase, len(items))
	var versionIDs []int64
	for _, item := range items {
		if item.Status != enums.StatusOk {
			continue
		}
		allowed[item.ID] = item
		if !draft && item.PublishedVersionID > 0 {
			versionIDs = append(versionIDs, item.PublishedVersionID)
		}
	}

	versions, err := repositories.KnowledgeVersionRepository.FindReadyByIDs(sqls.DB(), versionIDs)
	if err != nil {
		return nil, nil, err
	}
	snapshots := make(map[int64]models.KnowledgeVersion, len(versions))
	for _, version := range versions {
		snapshots[version.ID] = version
	}
	resolved := make([]models.KnowledgeBase, 0, len(ids))
	logicalIDs := make(map[int64]int64, len(ids))
	for _, id := range ids {
		base, ok := allowed[id]
		if !ok {
			continue
		}
		if !draft && (base.Versioned || base.PublishedVersionID > 0) {
			version, ok := snapshots[base.PublishedVersionID]
			if !ok || version.KnowledgeBaseID != id || version.DocumentCount+version.FAQCount == 0 {
				continue
			}
			base, err = versionIndexBase(version)
			if err != nil {
				return nil, nil, err
			}
		}
		logicalIDs[base.ID] = id
		resolved = append(resolved, base)
	}
	return resolved, logicalIDs, nil
}

type KnowledgeBaseStats struct {
	KnowledgeBaseID int64 `json:"knowledgeBaseId"`
	DocumentCount   int64 `json:"documentCount"`
	PublishedCount  int64 `json:"publishedCount"`
	ChunkCount      int64 `json:"chunkCount"`
	VectorCount     int   `json:"vectorCount"`
}
