package request

import "reply/internal/pkg/enums"

type OrganizationSwitchRequest struct {
	OrganizationID int64 `json:"organizationId"`
}

type CreateTenantRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type UpdateTenantRequest struct {
	ID     int64         `json:"id"`
	Name   string        `json:"name"`
	Status *enums.Status `json:"status"`
}

type DeleteTenantRequest struct {
	ID int64 `json:"id"`
}

type SaveTenantMemberRequest struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

type RemoveTenantMemberRequest struct {
	UserID int64 `json:"userId"`
}
