package dashboard

import (
	"errors"
	"log/slog"

	"reply/internal/builders"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/httpx"
	"reply/internal/pkg/httpx/params"
	"reply/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func KnowledgeBaseAnyVersions(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeBaseView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	id, _ := params.GetInt64(ctx, "id")
	if !requireKnowledgeBase(ctx, id) {
		return
	}
	paging := params.GetPaging(ctx)
	paging.Limit = min(paging.Limit, 100)
	versions, err := services.KnowledgeVersionService.List(id, paging)
	if err != nil {
		writeKnowledgeVersionError(ctx, id, err)
		return
	}
	items := make([]response.KnowledgeVersionResponse, 0, len(versions))
	for _, item := range versions {
		items = append(items, builders.BuildKnowledgeVersion(item))
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: items, Page: paging})
}

func KnowledgeBasePostPublish(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeBaseUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.PublishKnowledgeVersionRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeBase(ctx, req.ID) {
		return
	}
	item, err := services.KnowledgeVersionService.Publish(req, operator)
	if err != nil {
		writeKnowledgeVersionError(ctx, req.ID, err)
		return
	}
	httpx.WriteJSON(ctx, builders.BuildKnowledgeVersion(*item))
}

func KnowledgeBasePostRollback(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeBaseUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.RollbackKnowledgeVersionRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeBase(ctx, req.ID) {
		return
	}
	if err := services.KnowledgeVersionService.Rollback(req, operator); err != nil {
		writeKnowledgeVersionError(ctx, req.ID, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func writeKnowledgeVersionError(ctx *gin.Context, baseID int64, err error) {
	var localized *errorsx.I18nError
	if errors.As(err, &localized) {
		httpx.WriteJSON(ctx, localized)
		return
	}
	slog.Error("Knowledge version operation failed", "knowledge_base_id", baseID, "error", err)
	httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "knowledgeVersion.operationFailed"))
}
