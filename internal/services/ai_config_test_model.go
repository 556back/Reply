package services

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"reply/internal/ai"
	"reply/internal/ai/rag"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"

	"github.com/openai/openai-go/v3"
)

type AIConfigTestResult struct {
	LatencyMS int64
	Dimension int
}

func (s *aIConfigService) TestModel(ctx context.Context, id int64) (AIConfigTestResult, error) {
	config := s.Get(id)
	if config == nil || config.Status == enums.StatusDeleted {
		return AIConfigTestResult{}, errorsx.InvalidParamI18n("error.e0012")
	}
	if _, err := ai.ParseModelAddress(config.BaseURL); err != nil {
		return AIConfigTestResult{}, errorsx.InvalidParamI18n("error.aiConfig.addressInvalid")
	}
	if config.ModelName == "" {
		return AIConfigTestResult{}, errorsx.InvalidParamI18n("error.e0242")
	}
	timeout := 15 * time.Second
	if config.TimeoutMS > 0 && config.TimeoutMS < 15000 {
		timeout = time.Duration(config.TimeoutMS) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	config.MaxRetryCount = 0
	started := time.Now()
	result := AIConfigTestResult{}

	switch config.ModelType {
	case enums.AIModelTypeLLM:
		if config.MaxOutputTokens <= 0 || config.MaxOutputTokens > 128 {
			config.MaxOutputTokens = 128
		}
		reply, err := ai.LLM.ChatWithConfig(ctx, *config, "", "Reply with OK.")
		if err != nil {
			return result, modelTestError(err)
		}
		if reply.Content == "" {
			return result, errorsx.BusinessErrorI18n(0, "error.aiConfig.testEmpty")
		}
	case enums.AIModelTypeEmbedding:
		embedding, err := ai.Embedding.GenerateWithConfig(ctx, *config, "Reply model connection test.")
		if err != nil {
			return result, modelTestError(err)
		}
		result.Dimension = embedding.Dimension
		if config.Dimension > 0 && config.Dimension != result.Dimension {
			return result, errorsx.BusinessErrorI18n(0, "error.aiConfig.testDimension", result.Dimension, config.Dimension)
		}
	case enums.AIModelTypeRerank:
		if _, err := rag.Rerank.RerankWithConfig(ctx, *config, "customer support", []string{"customer support", "weather"}, 1); err != nil {
			return result, modelTestError(err)
		}
	default:
		return result, errorsx.InvalidParamI18n("error.e0243")
	}
	result.LatencyMS = time.Since(started).Milliseconds()
	return result, nil
}

func modelTestError(err error) error {
	var upstream *openai.Error
	var rerank *rag.RerankHTTPError
	var network net.Error
	var status int
	switch {
	case errors.As(err, &upstream):
		status = upstream.StatusCode
	case errors.As(err, &rerank):
		status = rerank.StatusCode
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout():
		return errorsx.BusinessErrorI18n(0, "error.aiConfig.testTimeout")
	}
	var key string
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		key = "error.aiConfig.testAuth"
	case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnprocessableEntity:
		key = "error.aiConfig.testAddressOrModel"
	case http.StatusTooManyRequests:
		key = "error.aiConfig.testRateLimit"
	default:
		key = "error.aiConfig.testUnavailable"
	}
	return errorsx.BusinessErrorI18n(0, key)
}
