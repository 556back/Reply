package migration

import (
	"slices"
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/constants"

	"github.com/mlogclub/simple/sqls"
)

func TestAlignStaffRolesKeepsExistingAccountsAndCustomGrants(t *testing.T) {
	db := setupBootstrapAdminTestDB(t)
	sqls.SetDB(db)
	t.Cleanup(func() { sqls.SetDB(nil) })
	if err := db.AutoMigrate(&models.Permission{}, &models.RolePermission{}); err != nil {
		t.Fatal(err)
	}
	permissions, err := ensurePermissions(db)
	if err != nil {
		t.Fatal(err)
	}
	roles, err := ensureRoles(db)
	if err != nil {
		t.Fatal(err)
	}
	lead := roles[constants.RoleCodeCsTeamLeader]
	custom := models.Role{Code: "custom-ops", SortNo: 1}
	if err := db.Create(&custom).Error; err != nil {
		t.Fatal(err)
	}
	account := models.UserRole{UserID: 42, RoleID: lead.ID}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	channelUpdate := permissions[constants.PermissionChannelUpdate.Code].ID
	grants := []models.RolePermission{
		{RoleID: lead.ID, PermissionID: channelUpdate},
		{RoleID: custom.ID, PermissionID: channelUpdate},
	}
	if err := db.Create(&grants).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(lead).Update("sort_no", 20).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrationFuncs[14].Fn(); err != nil {
			t.Fatal(err)
		}
	}
	var order []string
	if err := db.Model(&models.Role{}).Order("sort_no").Pluck("code", &order).Error; err != nil {
		t.Fatal(err)
	}
	if want := []string{constants.RoleCodeSuperAdmin, constants.RoleCodeAdmin, constants.RoleCodeCsTeamLeader, constants.RoleCodeCsUser, custom.Code}; !slices.Equal(order, want) {
		t.Fatalf("role order = %v, want %v", order, want)
	}
	for _, check := range []struct {
		roleID       int64
		permissionID int64
		want         int64
	}{
		{lead.ID, channelUpdate, 0},
		{lead.ID, permissions[constants.PermissionConversationAssign.Code].ID, 1},
		{custom.ID, channelUpdate, 1},
	} {
		var count int64
		if err := db.Model(&models.RolePermission{}).Where("role_id = ? AND permission_id = ?", check.roleID, check.permissionID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != check.want {
			t.Fatalf("role %d permission %d has %d grants, want %d", check.roleID, check.permissionID, count, check.want)
		}
	}
	if err := db.First(&account, account.ID).Error; err != nil || account.RoleID != lead.ID {
		t.Fatalf("existing role assignment changed: %v", err)
	}
}
