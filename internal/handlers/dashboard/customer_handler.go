package dashboard

import (
	"reply/internal/builders"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"reply/internal/pkg/httpx/params"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/web"
)

func CustomerPostList(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var req request.CustomerListRequest
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	list, paging := services.CustomerService.ForOrganization(user.DataOrganizationID()).ListCustomers(req)
	companyIDs := make([]int64, 0, len(list))
	for _, item := range list {
		if item.CompanyID > 0 {
			companyIDs = append(companyIDs, item.CompanyID)
		}
	}
	companies := services.CompanyService.ForOrganization(user.DataOrganizationID()).FindByIDs(companyIDs)
	httpx.WriteJSON(ctx, &web.PageResult{Results: builders.BuildCustomerList(list, companies), Page: paging})
}

func CustomerGetBy(ctx *gin.Context) {
	id, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item := services.CustomerService.ForOrganization(user.DataOrganizationID()).Get(id)
	if item == nil || item.Status == enums.StatusDeleted {
		httpx.WriteJSON(ctx, nil)
		return
	}
	ret := buildCustomerInTenant(item)
	httpx.WriteJSON(ctx, &ret)
}

// PostSave_profile POST /save_profile — 客户主信息与联系方式在同一事务中保存。
func CustomerPostSave_profile(ctx *gin.Context) {
	req := request.SaveCustomerProfileRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	createMode := req.ID == nil || *req.ID <= 0
	var user *dto.AuthPrincipal
	var err error
	if createMode {
		user, err = services.AuthService.RequirePermission(ctx, constants.PermissionCustomerCreate)
	} else {
		user, err = services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	}
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item, err := services.CustomerService.ForOrganization(user.DataOrganizationID()).SaveCustomerProfile(req, user)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	ret := buildCustomerInTenant(item)
	httpx.WriteJSON(ctx, &ret)
}

func CustomerPostCreate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerCreate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.CreateCustomerRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item, err := services.CustomerService.ForOrganization(user.DataOrganizationID()).CreateCustomer(req, user)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	ret := buildCustomerInTenant(item)
	httpx.WriteJSON(ctx, &ret)
}

func CustomerPostUpdate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.UpdateCustomerRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.CustomerService.ForOrganization(user.DataOrganizationID()).UpdateCustomer(req, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func CustomerPostDelete(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerDelete)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.DeleteCustomerRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.CustomerService.ForOrganization(user.DataOrganizationID()).DeleteCustomer(req.ID, *user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func CustomerPostUpdate_status(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.UpdateCustomerStatusRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.CustomerService.ForOrganization(user.DataOrganizationID()).UpdateStatus(req.ID, req.Status, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func buildCustomerInTenant(item *models.Customer) *response.CustomerResponse {
	company := services.CompanyService.ForOrganization(item.OrganizationID).Get(item.CompanyID)
	return builders.BuildCustomer(item, company)
}
