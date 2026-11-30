package constants

const (
	DefaultTenantCode = "reply-default"
	TenantHeader      = "X-Reply-Organization"
)

func IsTenantRole(role string) bool {
	return role == RoleCodeAdmin || role == RoleCodeCsTeamLeader || role == RoleCodeCsUser
}

func TenantPermissionCodes(role string) []string {
	if role == RoleCodeSuperAdmin {
		return PermissionCodes()
	}
	permissions := RolePermissions[role]
	if role == RoleCodeAdmin {
		permissions = Permissions
	}
	codes := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		switch permission.GroupName {
		case "user", "role", "permission", "session", "mcp":
			continue
		}
		codes = append(codes, permission.Code)
	}
	return codes
}

func TenantScopedPermissionCodes(role string) []string {
	allowed := make(map[string]bool)
	for _, code := range TenantPermissionCodes(role) {
		allowed[code] = true
	}
	codes := make([]string, 0)
	for _, permission := range Permissions {
		switch permission.GroupName {
		case "aiConfig":
			if allowed[permission.Code] && (role == RoleCodeSuperAdmin || permission.Code == PermissionAIConfigView.Code) {
				codes = append(codes, permission.Code)
			}
		case "conversation":
			if allowed[permission.Code] && permission.Code != PermissionConversationLinkCustomer.Code {
				codes = append(codes, permission.Code)
			}
		case "agent", "agentTeam", "agentTeamSchedule", "knowledgeBase", "knowledgeDocument", "knowledgeFAQ", "aiAgent", "channel", "notification", "customer", "company", "ticket", "tag":
			if allowed[permission.Code] {
				codes = append(codes, permission.Code)
			}
		}
	}
	return codes
}
