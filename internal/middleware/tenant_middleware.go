package middleware

import (
	"reply/internal/pkg/constants"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/httpx"
	"reply/internal/services"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func SelectedTenant(ctx *gin.Context) (int64, error) {
	selection := strings.TrimSpace(ctx.GetHeader(constants.TenantHeader))
	if selection == "" && strings.EqualFold(ctx.GetHeader("Upgrade"), "websocket") {
		selection = ctx.Query("tenant")
	}
	if selection == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(selection, 10, 64)
	if err != nil || id <= 0 {
		return 0, errorsx.InvalidParamI18n("error.organization.invalidSelection")
	}
	return id, nil
}

func PlatformAdminMiddleware(ctx *gin.Context) {
	if !services.IsPlatformAdmin(services.AuthService.GetAuthPrincipal(ctx)) {
		httpx.WriteJSON(ctx, errorsx.ForbiddenI18n("error.e0225"))
		ctx.Abort()
		return
	}
	ctx.Next()
}

func DefaultTenantBusinessMiddleware(ctx *gin.Context) {
	bindTenant(ctx, true)
}

func TenantScopedMiddleware(ctx *gin.Context) {
	bindTenant(ctx, false)
}

func bindTenant(ctx *gin.Context, requireBusinessReady bool) {
	id, err := SelectedTenant(ctx)
	if err == nil {
		var access services.TenantAccess
		access, err = services.OrganizationService.ResolveTenant(services.AuthService.GetAuthPrincipal(ctx), id)
		if err == nil && requireBusinessReady && !access.BusinessReady() {
			err = errorsx.ForbiddenI18n("error.organization.businessPending")
		}
		if err == nil {
			services.AuthService.BindTenant(ctx, access)
		}
	}
	if err != nil {
		httpx.WriteJSON(ctx, err)
		ctx.Abort()
		return
	}
	ctx.Next()
}
