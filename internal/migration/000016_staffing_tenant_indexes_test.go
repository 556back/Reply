package migration

import (
	"testing"

	"reply/internal/models"
)

func TestStaffingMigrationAllowsTheSameEmployeeInTwoTenants(t *testing.T) {
	db := setupBootstrapAdminTestDB(t)
	if err := db.AutoMigrate(&models.AgentProfile{}); err != nil {
		t.Fatal(err)
	}
	for _, index := range []string{
		"CREATE UNIQUE INDEX idx_t_agent_profile_user_id ON t_agent_profile(user_id)",
		"CREATE UNIQUE INDEX idx_t_agent_profile_agent_code ON t_agent_profile(agent_code)",
	} {
		if err := db.Exec(index).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := dropLegacyStaffingIndexes(db); err != nil {
			t.Fatal(err)
		}
	}
	for _, organizationID := range []int64{0, 2} {
		profile := models.AgentProfile{OrganizationID: organizationID, UserID: 42, AgentCode: "agent-1"}
		if err := db.Create(&profile).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, profile := range []models.AgentProfile{
		{OrganizationID: 2, UserID: 42, AgentCode: "different-code"},
		{OrganizationID: 2, UserID: 43, AgentCode: "agent-1"},
	} {
		if err := db.Create(&profile).Error; err == nil {
			t.Fatal("tenant-local uniqueness was lost")
		}
	}
}
