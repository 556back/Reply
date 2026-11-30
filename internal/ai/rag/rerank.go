package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"reply/internal/ai"
	"reply/internal/models"
	"reply/internal/pkg/enums"
)

type rerank struct{}

var Rerank = &rerank{}

const dashScopeRerankPath = "/services/rerank/text-rerank/text-rerank"

type RerankHTTPError struct{ StatusCode int }

func (e *RerankHTTPError) Error() string {
	return fmt.Sprintf("rerank API returned HTTP %d", e.StatusCode)
}

func (s *rerank) Rerank(ctx context.Context, query string, documents []string, topN int) ([]RerankResult, error) {
	if len(documents) == 0 {
		return nil, nil
	}

	config, err := ai.GetEnabledAIConfig(ctx, enums.AIModelTypeRerank)
	if err != nil {
		return nil, err
	}

	return s.RerankWithConfig(ctx, *config, query, documents, topN)
}

func (s *rerank) RerankWithConfig(ctx context.Context, config models.AIConfig, query string, documents []string, topN int) ([]RerankResult, error) {
	if len(documents) == 0 {
		return nil, nil
	}
	if topN <= 0 {
		topN = len(documents)
	}
	endpoint, nativeDashScope, err := rerankEndpoint(config)
	if err != nil {
		return nil, err
	}

	var reqBody any = RerankRequest{
		Model:     config.ModelName,
		Query:     query,
		Documents: documents,
		TopN:      topN,
	}
	if nativeDashScope {
		reqBody = map[string]any{
			"model":      config.ModelName,
			"input":      map[string]any{"query": query, "documents": documents},
			"parameters": map[string]any{"top_n": topN, "return_documents": false},
		}
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+config.APIKey)
	}

	client := &http.Client{
		Timeout: time.Duration(config.TimeoutMS) * time.Millisecond,
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call rerank API: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &RerankHTTPError{StatusCode: resp.StatusCode}
	}

	var rerankResp RerankResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rerankResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	items := rerankResp.Results
	if nativeDashScope {
		items = rerankResp.Output.Results
	}
	results := make([]RerankResult, 0, len(items))
	for _, r := range items {
		if r.Index < 0 || r.Index >= len(documents) {
			continue
		}
		results = append(results, RerankResult{
			Index:          r.Index,
			RelevanceScore: r.RelevanceScore,
		})
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no rerank results in response")
	}
	return results, nil
}

func rerankEndpoint(config models.AIConfig) (string, bool, error) {
	u, err := ai.ParseModelAddress(config.BaseURL)
	if err != nil {
		return "", false, err
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	switch {
	case strings.HasSuffix(u.Path, dashScopeRerankPath):
		return u.String(), true, nil
	case strings.HasSuffix(u.Path, "/rerank"), strings.HasSuffix(u.Path, "/reranks"):
	case strings.HasSuffix(u.Path, "/compatible-api/v1"):
		u.Path += "/reranks"
	case config.Provider == enums.AIProviderQwen && strings.HasSuffix(u.Path, "/api/v1"):
		u.Path += dashScopeRerankPath
		return u.String(), true, nil
	case config.Provider == enums.AIProviderOpenAI && u.Path == "":
		// Existing rerank configurations with a bare host used /v1/rerank.
		u.Path = "/v1/rerank"
	default:
		u.Path += "/rerank"
	}
	return u.String(), false, nil
}

func (s *rerank) RerankResults(ctx context.Context, query string, results []RetrieveResult, topN int) ([]RetrieveResult, error) {
	if len(results) == 0 {
		return nil, nil
	}

	if topN <= 0 {
		topN = len(results)
	}

	documents := make([]string, 0, len(results))
	for _, r := range results {
		documents = append(documents, r.Content)
	}

	rerankResults, err := s.Rerank(ctx, query, documents, topN)
	if err != nil {
		return nil, err
	}

	rerankedResults := make([]RetrieveResult, 0, len(rerankResults))
	for _, rr := range rerankResults {
		if rr.Index >= 0 && rr.Index < len(results) {
			result := results[rr.Index]
			result.Score = float32(rr.RelevanceScore)
			rerankedResults = append(rerankedResults, result)
		}
	}

	return rerankedResults, nil
}

func (s *rerank) SimpleRerank(query string, results []RetrieveResult, topN int) []RetrieveResult {
	if len(results) == 0 {
		return nil
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	if topN > 0 && len(results) > topN {
		return results[:topN]
	}

	return results
}
