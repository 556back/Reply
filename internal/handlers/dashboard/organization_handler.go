package dashboard

import (
	"reply/internal/builders"
	"reply/internal/middleware"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/httpx"
	"reply/internal/pkg/httpx/params"
	"reply/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func OrganizationUserList(ctx *gin.Context) {
	principal := services.AuthService.GetAuthPrincipal(ctx)
	tenants, activeID, err := services.OrganizationService.ListTenants(principal)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	organizations := make([]response.OrganizationResponse, 0, len(tenants))
	for _, tenant := range tenants {
		item := builders.BuildOrganization(&tenant.Organization, tenant.Role, tenant.Organization.ID == activeID)
		item.UnreadCount = services.NotificationService.ForOrganization(tenant.DataOrganizationID()).CountUnread(principal.UserID)
		organizations = append(organizations, *item)
	}
	httpx.WriteJSON(ctx, response.UserOrganizationListResponse{
		Organizations: organizations, CurrentOrganizationID: activeID, CanManageTenants: services.IsPlatformAdmin(principal),
	})
}

func OrganizationGetList(ctx *gin.Context) {
	items, paging, err := services.OrganizationService.ListManagedTenants(services.AuthService.GetAuthPrincipal(ctx), params.NewPagedSqlCnd(ctx))
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	results := make([]response.OrganizationResponse, 0, len(items))
	for _, organization := range items {
		results = append(results, *builders.BuildOrganization(&organization, constants.RoleCodeSuperAdmin, false))
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: results, Page: paging})
}

func OrganizationSwitch(ctx *gin.Context) {
	var req request.OrganizationSwitchRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	access, err := services.OrganizationService.RememberTenant(services.AuthService.GetAuthPrincipal(ctx), req.OrganizationID)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, builders.BuildOrganization(&access.Organization, access.Role, true))
}

func OrganizationGetContext(ctx *gin.Context) {
	id, err := middleware.SelectedTenant(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	access, err := services.OrganizationService.ResolveTenant(services.AuthService.GetAuthPrincipal(ctx), id)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, response.TenantContextResponse{
		Organization: *builders.BuildOrganization(&access.Organization, access.Role, true), Permissions: access.PermissionCodes(),
	})
}

func OrganizationPostCreate(ctx *gin.Context) {
	var req request.CreateTenantRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	access, err := services.OrganizationService.CreateTenant(services.AuthService.GetAuthPrincipal(ctx), req)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, builders.BuildOrganization(&access.Organization, access.Role, false))
}

func OrganizationPostUpdate(ctx *gin.Context) {
	var req request.UpdateTenantRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.OrganizationService.UpdateTenant(services.AuthService.GetAuthPrincipal(ctx), req))
}

func OrganizationPostDelete(ctx *gin.Context) {
	var req request.DeleteTenantRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.OrganizationService.DeleteTenant(services.AuthService.GetAuthPrincipal(ctx), req.ID))
}

func OrganizationMemberGetList(ctx *gin.Context) {
	id, err := middleware.SelectedTenant(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	members, paging, err := services.OrganizationService.ListTenantMembers(services.AuthService.GetAuthPrincipal(ctx), id, params.NewPagedSqlCnd(ctx))
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, &web.PageResult{Results: members, Page: paging})
}

func OrganizationMemberGetOptions(ctx *gin.Context) {
	members, err := services.OrganizationService.TenantMemberOptions(services.AuthService.GetAuthPrincipal(ctx))
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, members)
}

func OrganizationMemberPostSave(ctx *gin.Context) {
	id, err := middleware.SelectedTenant(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.SaveTenantMemberRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.OrganizationService.SaveTenantMember(services.AuthService.GetAuthPrincipal(ctx), id, req))
}

func OrganizationMemberPostRemove(ctx *gin.Context) {
	id, err := middleware.SelectedTenant(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.RemoveTenantMemberRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.OrganizationService.RemoveTenantMember(services.AuthService.GetAuthPrincipal(ctx), id, req.UserID))
}
