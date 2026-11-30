package ai

import (
	"context"
	"time"

	"github.com/mlogclub/simple/sqls"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"
)

func newOpenAIClient(config models.AIConfig, operationPath string) (openai.Client, error) {
	baseURL, query, err := CompatibleAPIBaseURL(config.BaseURL, operationPath)
	if err != nil {
		return openai.Client{}, err
	}
	opts := []option.RequestOption{
		option.WithAPIKey(config.APIKey),
		option.WithBaseURL(baseURL),
	}
	if query != "" {
		opts = append(opts, option.WithHTTPClient(CompatibleAPIHTTPClient(query, 0)))
	}
	if config.TimeoutMS > 0 {
		opts = append(opts, option.WithRequestTimeout(time.Duration(config.TimeoutMS)*time.Millisecond))
	}
	if config.MaxRetryCount >= 0 {
		opts = append(opts, option.WithMaxRetries(config.MaxRetryCount))
	}

	return openai.NewClient(opts...), nil
}

func GetEnabledAIConfig(ctx context.Context, modelType enums.AIModelType) (*models.AIConfig, error) {
	item := repositories.AIConfigRepository.GetEnabled(repositories.ForOrganization(sqls.DB().WithContext(ctx), OrganizationID(ctx)), modelType)
	if item == nil {
		return nil, errorsx.BusinessErrorI18n(2005, "error.aiConfig.noneEnabled")
	}
	return item, nil
}

type organizationContextKey struct{}

// WithOrganization carries the resolved data scope to model selection.
func WithOrganization(ctx context.Context, organizationID int64) context.Context {
	return context.WithValue(ctx, organizationContextKey{}, organizationID)
}

func OrganizationID(ctx context.Context) int64 {
	id, _ := ctx.Value(organizationContextKey{}).(int64)
	return id
}
