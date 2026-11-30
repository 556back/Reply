package repositories

import (
	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *organizationMemberRepository) UpsertTenantMember(db *gorm.DB, member *models.OrganizationMember) error {
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "organization_id"}, {Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"role", "status", "updated_at", "update_user_id", "update_user_name"}),
	}).Create(member).Error
}

func DisableTenantMemberSupportAccess(db *gorm.DB, organizationID, userID int64) error {
	if err := ForOrganization(db, organizationID).Model(&models.AgentProfile{}).Where("user_id = ?", userID).
		Updates(map[string]any{"status": enums.StatusDisabled, "auto_assign_enabled": false}).Error; err != nil {
		return err
	}
	return ForOrganization(db, organizationID).Model(&models.AgentTeam{}).Where("leader_user_id = ?", userID).Update("leader_user_id", 0).Error
}

func RestoreTenantMemberSupportAccess(db *gorm.DB, organizationID, userID int64) error {
	return ForOrganization(db, organizationID).Model(&models.AgentProfile{}).Where("user_id = ? AND status = ?", userID, enums.StatusDisabled).
		Update("status", enums.StatusOk).Error
}
