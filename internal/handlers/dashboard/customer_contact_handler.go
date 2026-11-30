package dashboard

import (
	"reply/internal/builders"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"reply/internal/pkg/httpx/params"

	"github.com/gin-gonic/gin"
)

// AnyList GET/POST /customer-contact/list?customerId=
func CustomerContactAnyList(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerView)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	customerID, _ := params.GetInt64(ctx, "customerId")
	if customerID <= 0 {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0065"))
		return
	}
	list := services.CustomerContactService.ForOrganization(user.DataOrganizationID()).FindActiveByCustomerID(customerID)
	httpx.WriteJSON(ctx, builders.BuildCustomerContactList(list))
}

func CustomerContactPostCreate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.CreateCustomerContactRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	item, err := services.CustomerContactService.ForOrganization(user.DataOrganizationID()).CreateCustomerContact(req, user)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	ret := builders.BuildCustomerContactResponse(item)
	httpx.WriteJSON(ctx, &ret)
}

func CustomerContactPostUpdate(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.UpdateCustomerContactRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.CustomerContactService.ForOrganization(user.DataOrganizationID()).UpdateCustomerContact(req, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}

func CustomerContactPostDelete(ctx *gin.Context) {
	user, err := services.AuthService.RequirePermission(ctx, constants.PermissionCustomerUpdate)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	req := request.DeleteCustomerContactRequest{}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if err := services.CustomerContactService.ForOrganization(user.DataOrganizationID()).DeleteCustomerContact(req.ID, user); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, nil)
}
