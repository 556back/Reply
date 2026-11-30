package migration

import (
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"
)

func TestDefaultTenantBackfillPreservesConcurrentMembershipChoices(t *testing.T) {
	db := setupBootstrapAdminTestDB(t)
	if err := db.AutoMigrate(&models.Organization{}, &models.OrganizationMember{}); err != nil {
		t.Fatal(err)
	}
	roles, err := ensureRoles(db)
	if err != nil {
		t.Fatal(err)
	}
	staff := models.User{Username: "legacy-staff", UserType: enums.UserTypeEmployee}
	if err := db.Create(&staff).Error; err != nil {
		t.Fatal(err)
	}
	grants := []models.UserRole{
		{UserID: staff.ID, RoleID: roles[constants.RoleCodeCsUser].ID},
		{UserID: staff.ID, RoleID: roles[constants.RoleCodeCsTeamLeader].ID},
	}
	if err := db.Create(&grants).Error; err != nil {
		t.Fatal(err)
	}
	if err := backfillDefaultTenant(db); err != nil {
		t.Fatal(err)
	}
	organization := repositories.OrganizationRepository.GetByCode(db, constants.DefaultTenantCode)
	if organization == nil || !organization.ManagedTenant {
		t.Fatal("default business tenant was not created")
	}
	member := repositories.OrganizationMemberRepository.GetByOrgAndUser(db, organization.ID, staff.ID)
	if member == nil || member.Role != constants.RoleCodeCsTeamLeader {
		t.Fatalf("expected the employee's higher role to become the tenant role, got %+v", member)
	}
	if err := db.Model(member).Update("status", enums.StatusDisabled).Error; err != nil {
		t.Fatal(err)
	}
	if err := backfillDefaultTenant(db); err != nil {
		t.Fatal(err)
	}
	if member := repositories.OrganizationMemberRepository.GetByOrgAndUser(db, organization.ID, staff.ID); member == nil || member.Status != enums.StatusDisabled {
		t.Fatal("a repeated migration restored a revoked membership")
	}
}
