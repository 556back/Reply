package constants

import "slices"

const (
	RoleLevelUnassigned = iota
	RoleLevelStaff
	RoleLevelTeamLead
	RoleLevelAdmin
	RoleLevelSuperAdmin
)

func RoleLevel(codes []string) int {
	switch {
	case slices.Contains(codes, RoleCodeSuperAdmin):
		return RoleLevelSuperAdmin
	case slices.Contains(codes, RoleCodeAdmin):
		return RoleLevelAdmin
	case slices.Contains(codes, RoleCodeCsTeamLeader):
		return RoleLevelTeamLead
	case slices.Contains(codes, RoleCodeCsUser):
		return RoleLevelStaff
	default:
		return RoleLevelUnassigned
	}
}

func PermissionAllowedAtLevel(level int, code string) bool {
	switch code {
	case PermissionRoleCreate.Code, PermissionRoleUpdate.Code, PermissionRoleDelete.Code,
		PermissionRoleAssignPermission.Code, PermissionPermissionSync.Code, PermissionUserDelete.Code:
		return level == RoleLevelSuperAdmin
	case PermissionUserCreate.Code, PermissionUserUpdate.Code, PermissionUserAssignRole.Code,
		PermissionSessionRevoke.Code:
		return level >= RoleLevelAdmin
	}
	if level >= RoleLevelAdmin {
		return true
	}
	if _, builtin := PermissionMap[code]; !builtin {
		return true
	}
	roleCode := RoleCodeCsUser
	if level == RoleLevelTeamLead {
		roleCode = RoleCodeCsTeamLeader
	}
	return slices.ContainsFunc(RolePermissions[roleCode], func(permission Permission) bool {
		return permission.Code == code
	})
}
