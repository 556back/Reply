package builders

import (
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/response"
)

func BuildOrganization(organization *models.Organization, role string, active bool) *response.OrganizationResponse {
	if organization == nil {
		return nil
	}
	return &response.OrganizationResponse{
		DeletionPending: organization.DeletionPending,
		ID:              organization.ID,
		Code:            organization.Code,
		Name:            organization.Name,
		Logo:            organization.Logo,
		Plan:            organization.Plan,
		Status:          organization.Status,
		Role:            role,
		IsActive:        active,
		CreatedAt:       organization.CreatedAt,
		BusinessReady:   organization.ManagedTenant && organization.Code == constants.DefaultTenantCode,
	}
}
