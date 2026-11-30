package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
)

func TestAIConfigProbeUsesExactEndpointsForDisabledModels(t *testing.T) {
	db := setupAIConfigServiceTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Errorf("unexpected request method or credentials")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.RequestURI() {
		case "/gateway/v2/chat/completions?api-version=42":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["max_tokens"] == nil || body["max_completion_tokens"] != nil {
				t.Errorf("Qwen request did not use max_tokens: %v", err)
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
		case "/gateway/v2/embeddings":
			_, _ = w.Write([]byte(`{"data":[{"embedding":[0.5,0.5,0.5]}]}`))
		case "/gateway/v2/rerank":
			_, _ = w.Write([]byte(`{"results":[{"index":0,"relevance_score":0.9}]}`))
		case "/api/v1/services/rerank/text-rerank/text-rerank":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["input"] == nil || body["parameters"] == nil {
				t.Errorf("Qwen rerank request missing native payload: %v", err)
			}
			_, _ = w.Write([]byte(`{"output":{"results":[{"index":0,"relevance_score":0.9}]}}`))
		case "/invalid/chat/completions":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"upstream sensitive detail"}}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	for _, tc := range []struct {
		name          string
		modelType     enums.AIModelType
		provider      enums.AIProvider
		path          string
		dimension     int
		wantDimension int
		wantError     string
	}{
		{"Qwen chat", enums.AIModelTypeLLM, enums.AIProviderQwen, "/gateway/v2/chat/completions?api-version=42", 0, 0, ""},
		{"custom embedding", enums.AIModelTypeEmbedding, enums.AIProviderCustom, "/gateway/v2/embeddings", 3, 3, ""},
		{"custom rerank with base", enums.AIModelTypeRerank, enums.AIProviderCustom, "/gateway/v2", 0, 0, ""},
		{"Qwen rerank", enums.AIModelTypeRerank, enums.AIProviderQwen, "/api/v1/services/rerank/text-rerank/text-rerank", 0, 0, ""},
		{"wrong dimension", enums.AIModelTypeEmbedding, enums.AIProviderCustom, "/gateway/v2/embeddings", 8, 0, "error.aiConfig.testDimension"},
		{"masked upstream error", enums.AIModelTypeLLM, enums.AIProviderCustom, "/invalid/chat/completions", 0, 0, "error.aiConfig.testAuth"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := models.AIConfig{
				Status: enums.StatusDisabled, Provider: tc.provider, ModelType: tc.modelType,
				BaseURL: server.URL + tc.path, APIKey: "fixture-key", ModelName: "fixture", Dimension: tc.dimension,
			}
			if err := db.Create(&item).Error; err != nil {
				t.Fatal(err)
			}
			result, err := AIConfigService.TestModel(context.Background(), item.ID)
			if tc.wantError != "" {
				var appError *errorsx.I18nError
				if !errors.As(err, &appError) || appError.Key != tc.wantError {
					t.Fatalf("TestModel() error = %v; want key %s", err, tc.wantError)
				}
				return
			}
			if err != nil || result.Dimension != tc.wantDimension {
				t.Fatalf("TestModel() = %+v, %v", result, err)
			}
		})
	}
}
