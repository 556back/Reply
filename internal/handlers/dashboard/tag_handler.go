package dashboard

import (
	"reply/internal/builders"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"reply/internal/pkg/httpx/params"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func TagAnyList(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	list, paging := services.TagService.ForOrganization(user.DataOrganizationID()).FindPageByCnd(params.NewPagedSqlCnd(ctx,
		params.QueryFilter{ParamName: "status"},
		params.QueryFilter{ParamName: "parentId"},
		params.QueryFilter{ParamName: "name", Op: params.Like},
	).Asc("sort_no").Desc("id"))
	results := builders.BuildTagResponses(list)
	httpx.WriteJSON(ctx, &web.PageResult{Results: results, Page: paging})
}

func TagGetList_all(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	list := services.TagService.ForOrganization(user.DataOrganizationID()).FindAll()
	results := builders.BuildTagTreeResponses(list)
	httpx.WriteJSON(ctx, results)
}

func TagGetBy(ctx *gin.Context) {
	id, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	item := services.TagService.ForOrganization(user.DataOrganizationID()).Get(id)
	if item == nil {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0238"))
		return
	}
	result := builders.BuildTagResponse(item)
	httpx.WriteJSON(ctx, &result)
}

func TagPostCreate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagCreate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.CreateTagRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item, err := services.TagService.ForOrganization(user.DataOrganizationID()).CreateTag(req, user)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	result := builders.BuildTagResponse(item)
	httpx.WriteJSON(ctx, &result)
}

func TagPostUpdate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.UpdateTagRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.TagService.ForOrganization(user.DataOrganizationID()).UpdateTag(req, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func TagPostDelete(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagDelete)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.DeleteTagRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.TagService.ForOrganization(user.DataOrganizationID()).DeleteTag(req.ID); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func TagPostUpdate_sort(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var ids []int64
	if err := params.ReadJSON(ctx, &ids); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.TagService.ForOrganization(user.DataOrganizationID()).UpdateSort(ids); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func TagPostUpdate_status(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionTagUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}

	req := request.UpdateTagStatusRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.TagService.ForOrganization(user.DataOrganizationID()).UpdateStatus(req.ID, req.Status, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}
