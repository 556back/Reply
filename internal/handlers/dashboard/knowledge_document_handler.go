package dashboard

import (
	"errors"
	"net/http"

	"reply/internal/builders"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"reply/internal/pkg/httpx/params"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func KnowledgeDocumentAnyList(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	cnd := params.NewPagedSqlCnd(ctx,
		params.QueryFilter{ParamName: "knowledgeBaseId"},
		params.QueryFilter{ParamName: "title", Op: params.Like},
	).Desc("id")
	knowledgeBaseID, _ := params.GetInt64(ctx, "knowledgeBaseId")
	if knowledgeBaseID != 0 && !requireKnowledgeBase(ctx, knowledgeBaseID) {
		return
	}
	cnd.Where("knowledge_base_id IN (?)", knowledgeBaseIDs(ctx))
	if directoryID, ok := params.GetInt64(ctx, "directoryId"); ok {
		cnd.Where("directory_id = ?", directoryID)
	}

	if status, ok := params.GetInt64(ctx, "status"); ok {
		cnd.Where("status = ?", status)
	} else {
		cnd.Where("status != ?", enums.StatusDeleted)
	}
	if indexStatus, ok := params.Get(ctx, "indexStatus"); ok {
		if !enums.IsValidKnowledgeDocumentIndexStatus(indexStatus) {
			httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0067"))
			return
		}
		cnd.Where("index_status = ?", indexStatus)
	}

	list, paging := services.KnowledgeDocumentService.FindPageListByCnd(cnd)
	directoryPaths := services.KnowledgeDirectoryService.PathMap(knowledgeBaseID)
	results := make([]response.KnowledgeDocumentListResponse, 0, len(list))
	for _, item := range list {
		resp := builders.BuildKnowledgeDocumentList(&item)
		fillKnowledgeDocumentDirectory(&resp, directoryPaths)
		results = append(results, resp)
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: results, Page: paging})
}

func KnowledgeDocumentGetBy(ctx *gin.Context) {
	id, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	if !requireKnowledgeContent(ctx, &models.KnowledgeDocument{}, id) {
		return
	}
	item := services.KnowledgeDocumentService.Get(id)
	if item == nil {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0218"))
		return
	}
	resp := builders.BuildKnowledgeDocument(item)
	fillKnowledgeDocumentDirectory(&resp, services.KnowledgeDirectoryService.PathMap(item.KnowledgeBaseID))
	httpx.WriteJSON(ctx, resp)
}

func fillKnowledgeDocumentDirectory(resp any, directoryPaths map[int64]string) {
	switch item := resp.(type) {
	case *response.KnowledgeDocumentResponse:
		item.DirectoryPath = directoryPaths[item.DirectoryID]
		item.DirectoryName = item.DirectoryPath
	case *response.KnowledgeDocumentListResponse:
		item.DirectoryPath = directoryPaths[item.DirectoryID]
		item.DirectoryName = item.DirectoryPath
	}
}

func KnowledgeDocumentPostCreate(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentCreate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.CreateKnowledgeDocumentRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeBase(ctx, req.KnowledgeBaseID) {
		return
	}
	item, err := services.KnowledgeDocumentService.CreateKnowledgeDocument(req, operator)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, builders.BuildKnowledgeDocument(item))
}

func KnowledgeDocumentPostUpload(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentCreate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	limit := services.KnowledgeDocumentUploadLimit()
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit+(64<<10))
	if err := ctx.Request.ParseMultipartForm(limit); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.knowledgeUpload.size", limit>>20))
		} else {
			httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.knowledgeUpload.file"))
		}
		return
	}
	defer ctx.Request.MultipartForm.RemoveAll()
	knowledgeBaseID, ok := params.GetInt64(ctx, "knowledgeBaseId")
	if !ok || knowledgeBaseID <= 0 {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0283"))
		return
	}
	if !requireKnowledgeBase(ctx, knowledgeBaseID) {
		return
	}
	directoryID, validDirectory := params.GetInt64(ctx, "directoryId")
	if _, provided := params.Get(ctx, "directoryId"); provided && (!validDirectory || directoryID < 0) {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0287"))
		return
	}
	file, header, err := ctx.Request.FormFile("file")
	if err != nil {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.knowledgeUpload.file"))
		return
	}
	defer file.Close()
	item, existing, err := services.KnowledgeDocumentService.UploadKnowledgeDocument(ctx.Request.Context(), request.UploadKnowledgeDocumentRequest{
		KnowledgeBaseID: knowledgeBaseID,
		DirectoryID:     directoryID,
		Filename:        header.Filename,
		Reader:          file,
	}, operator)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	document := builders.BuildKnowledgeDocumentList(item)
	fillKnowledgeDocumentDirectory(&document, services.KnowledgeDirectoryService.PathMap(item.KnowledgeBaseID))
	httpx.WriteJSON(ctx, response.KnowledgeDocumentUploadResponse{Document: document, Existing: existing})
}

func KnowledgeDocumentPostUpdate(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.UpdateKnowledgeDocumentRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeBase(ctx, req.KnowledgeBaseID) || !requireKnowledgeContent(ctx, &models.KnowledgeDocument{}, req.ID) {
		return
	}
	if err := services.KnowledgeDocumentService.UpdateKnowledgeDocument(req, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func KnowledgeDocumentPostDelete(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentDelete); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	if !requireKnowledgeContent(ctx, &models.KnowledgeDocument{}, req.ID) {
		return
	}
	if err := services.KnowledgeDocumentService.DeleteKnowledgeDocument(req.ID); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func KnowledgeDocumentPostBatch_move(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.BatchMoveKnowledgeDocumentRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeBase(ctx, req.KnowledgeBaseID) || !requireKnowledgeContent(ctx, &models.KnowledgeDocument{}, req.IDs...) {
		return
	}
	if err := services.KnowledgeDocumentService.BatchMoveKnowledgeDocuments(req, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func KnowledgeDocumentPostBatch_delete(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionKnowledgeDocumentDelete); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.BatchDeleteKnowledgeDocumentRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !requireKnowledgeContent(ctx, &models.KnowledgeDocument{}, req.IDs...) {
		return
	}
	if err := services.KnowledgeDocumentService.BatchDeleteKnowledgeDocuments(req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}
