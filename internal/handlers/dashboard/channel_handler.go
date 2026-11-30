package dashboard

import (
	"encoding/json"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/httpx"
	"reply/internal/services"
	"slices"
	"strings"

	"reply/internal/pkg/httpx/params"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func ChannelAnyList(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	list, paging := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).FindPageByCnd(params.NewPagedSqlCnd(ctx,
		params.QueryFilter{ParamName: "status"},
		params.QueryFilter{ParamName: "name", Op: params.Like},
		params.QueryFilter{ParamName: "channelType"},
		params.QueryFilter{ParamName: "channelId", Op: params.Like},
	).Where("status <> ?", enums.StatusDeleted).Desc("id"))
	results := make([]response.ChannelResponse, 0, len(list))
	for _, item := range list {
		results = append(results, buildChannelResponse(&item))
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: results, Page: paging})
}

func ChannelGetBy(ctx *gin.Context) {
	id, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).Get(id)
	if item == nil || item.Status == enums.StatusDeleted {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0062"))
		return
	}
	httpx.WriteJSON(ctx, buildChannelResponse(item))
}

func ChannelPostTest_web(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.TestWebChannelRequest
	if err := params.ReadJSON(ctx, &req); err != nil || req.ID <= 0 || len(req.UserToken) > 8192 {
		httpx.WriteJSON(ctx, errorsx.InvalidParamI18n("channel.webCheck.invalidRequest"))
		return
	}
	if err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).TestWebChannel(req.ID, req.UserToken); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if req.AgentProfileID > 0 {
		if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelUpdate); err != nil {
			httpx.WriteJSON(ctx, err)
			return
		}
		httpx.WriteJSON(ctx, services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).TestWebChannelAgent(req.ID, req.AgentProfileID))
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelAnyWxworkKfAccounts(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	list, err := services.ChannelService.ListWxWorkKFAccounts()
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, list)
}

func ChannelAnyWxworkOutboxFailedList(ctx *gin.Context) {
	if _, err := services.AuthService.RequirePermission(ctx, constants.PermissionWxWorkOutboxView); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	writeOutboxList(ctx, enums.ChannelTypeWxWorkKF)
}

func ChannelAnyOutboxList(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionWxWorkOutboxView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !canManageAllOutbox(operator.Roles) {
		httpx.WriteJSON(ctx, errorsx.ForbiddenI18n("error.e0225"))
		return
	}
	writeOutboxList(ctx, "")
}

func canManageAllOutbox(roles []string) bool {
	return slices.Contains(roles, constants.RoleCodeAdmin) || slices.Contains(roles, constants.RoleCodeSuperAdmin)
}

func writeOutboxList(ctx *gin.Context, channel string) {
	cnd := params.NewPagedSqlCnd(ctx,
		params.QueryFilter{ParamName: "conversationId"},
		params.QueryFilter{ParamName: "messageId"},
	)
	if channel != "" {
		cnd.Eq("channel_type", channel)
	} else if filter := strings.TrimSpace(params.FormValue(ctx, "channelType")); filter != "" {
		cnd.Eq("channel_type", filter)
	}
	status := strings.TrimSpace(params.FormValue(ctx, "sendStatus"))
	switch status {
	case "":
		cnd.In("send_status", []enums.ChannelMessageOutboxStatus{enums.ChannelMessageOutboxStatusFailed, enums.ChannelMessageOutboxStatusUncertain})
	case string(enums.ChannelMessageOutboxStatusFailed):
		cnd.Eq("send_status", string(enums.ChannelMessageOutboxStatusFailed))
	case "all":
		if channel != "" {
			cnd.In("send_status", []enums.ChannelMessageOutboxStatus{enums.ChannelMessageOutboxStatusFailed, enums.ChannelMessageOutboxStatusIgnored, enums.ChannelMessageOutboxStatusUncertain})
		}
	case string(enums.ChannelMessageOutboxStatusIgnored), string(enums.ChannelMessageOutboxStatusUncertain):
		cnd.Eq("send_status", status)
	default:
		httpx.WriteJSON(ctx, errorsx.InvalidParamI18n("channel.outbox.statusChanged"))
		return
	}
	list, paging := services.ChannelMessageOutboxService.FindPageByCnd(cnd.Desc("id"))
	results := make([]response.ChannelMessageOutboxResponse, 0, len(list))
	for _, item := range list {
		result := response.BuildChannelMessageOutboxResponse(&item)
		if channel == "" {
			result.Payload = ""
		}
		results = append(results, result)
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: results, Page: paging})
}

func ChannelPostOutboxReview(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionWxWorkOutboxUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if !canManageAllOutbox(operator.Roles) {
		httpx.WriteJSON(ctx, errorsx.ForbiddenI18n("error.e0225"))
		return
	}
	var req request.ChannelMessageOutboxActionRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.ChannelMessageOutboxService.ReviewDelivery(req.ID, "", req.Action, operator))
}

func ChannelPostWxworkOutboxRetry(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionWxWorkOutboxUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.ChannelMessageOutboxActionRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelMessageOutboxService.RetryWxWorkFailure(req.ID, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelPostWxworkOutboxIgnore(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionWxWorkOutboxUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.ChannelMessageOutboxActionRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelMessageOutboxService.IgnoreWxWorkFailure(req.ID, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelPostCreate(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelCreate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.CreateChannelRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item, err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).CreateChannel(req, operator)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, buildChannelResponse(item))
}

func ChannelPostUpdate(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.UpdateChannelRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).UpdateChannel(req, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelPostRollback_ai_agent_rollout(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.RollbackChannelAIAgentRolloutRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).RollbackChannelAIAgentRollout(req.ID, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelPostUpdate_status(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.UpdateChannelStatusRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).UpdateStatus(req.ID, req.Status, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func ChannelPostReset_user_token_secret(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.ResetChannelUserTokenSecretRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	key, err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).ResetUserTokenSecret(req.ID, req.RevokePrevious, operator)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	httpx.WriteJSON(ctx, key)
}

func ChannelPostDelete(ctx *gin.Context) {
	operator, err := services.AuthService.RequirePermission(ctx, constants.PermissionChannelDelete)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.DeleteChannelRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.ChannelService.ForOrganization(dashboardOrganizationID(ctx)).DeleteChannel(req.ID, operator); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func buildChannelResponse(item *models.Channel) response.ChannelResponse {
	ret := response.BuildChannelResponse(item)
	if item == nil {
		return ret
	}
	if aiAgent := services.AIAgentService.ForOrganization(item.OrganizationID).Get(item.AIAgentID); aiAgent != nil {
		ret.AIAgentName = aiAgent.Name
	}
	if item.ChannelType == enums.ChannelTypeWeb {
		ret.ConfigJSON = "{}"
		if config, err := services.ChannelService.ParseWebChannelConfig(item.ConfigJSON); err == nil {
			ret.RequireUserToken = config.RequireUserToken
			config.UserTokenSecret, config.PreviousUserTokenSecret = "", ""
			if data, err := json.Marshal(config); err == nil {
				ret.ConfigJSON = string(data)
			}
		}
	}
	return ret
}
