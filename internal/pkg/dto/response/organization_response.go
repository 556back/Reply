package response

import (
	"reply/internal/pkg/enums"
	"time"
)

type OrganizationResponse struct {
	DeletionPending bool         `json:"deletionPending"`
	UnreadCount     int64        `json:"unreadCount"`
	BusinessReady   bool         `json:"businessReady"`
	ID              int64        `json:"id"`
	Code            string       `json:"code"`
	Name            string       `json:"name"`
	Logo            string       `json:"logo"`
	Plan            string       `json:"plan"`
	Status          enums.Status `json:"status"`
	Role            string       `json:"role,omitempty"`
	IsActive        bool         `json:"isActive"`
	CreatedAt       time.Time    `json:"createdAt"`
}

type UserOrganizationListResponse struct {
	CanManageTenants      bool                   `json:"canManageTenants"`
	CurrentOrganizationID int64                  `json:"currentOrganizationId"`
	Organizations         []OrganizationResponse `json:"organizations"`
}

type TenantContextResponse struct {
	Organization OrganizationResponse `json:"organization"`
	Permissions  []string             `json:"permissions"`
}

type TenantMemberResponse struct {
	UserID   int64  `json:"userId"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
}
