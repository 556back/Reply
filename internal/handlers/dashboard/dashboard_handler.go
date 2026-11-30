package dashboard

import (
	"reply/internal/pkg/constants"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"reply/internal/pkg/httpx/params"
	"reply/internal/pkg/i18nx"

	"github.com/gin-gonic/gin"
)

func DashboardGetOverview(ctx *gin.Context) {
	operator := services.AuthService.GetAuthPrincipal(ctx)
	if operator == nil || constants.RoleLevel(operator.Roles) < constants.RoleLevelAdmin {
		httpx.WriteJSON(ctx, errorsx.ForbiddenI18n("error.e0225"))
		return
	}
	rangeValue, _ := params.Get(ctx, "range")
	httpx.WriteJSON(ctx, services.DashboardService.GetOverview(rangeValue, i18nx.Locale(ctx), operator.DataOrganizationID()))
}
