package repositories

import (
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func LockScheduledEmployee(db *gorm.DB, userID int64) error {
	return db.Model(&models.User{}).Where("id = ?", userID).UpdateColumn("id", gorm.Expr("id")).Error
}

func PersonalScheduleOverlap(db *gorm.DB, organizationID, userID, ignoredID int64, start, end time.Time) (sameTenant, otherTenant bool, err error) {
	var slots []models.AgentTeamSchedule
	activeTenants := db.Model(&models.Organization{}).Select("id").Where("managed_tenant = ? AND status = ?", true, enums.StatusOk)
	activeProfiles := db.Model(&models.AgentProfile{}).Select("id").Where("status = ?", enums.StatusOk)
	err = db.Select("organization_id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("scheduled_user_id = ? AND agent_profile_id > 0 AND id <> ? AND status = ? AND start_at < ? AND end_at > ?",
			userID, ignoredID, enums.StatusOk, end, start).
		Where("(organization_id = 0 OR organization_id IN (?))", activeTenants).
		Where("agent_profile_id IN (?)", activeProfiles).
		Find(&slots).Error
	for _, slot := range slots {
		if slot.OrganizationID == organizationID {
			sameTenant = true
		} else {
			otherTenant = true
		}
	}
	return sameTenant, otherTenant, err
}

func PersonalScheduleAvailability(db *gorm.DB, organizationID int64, profileIDs []int64, day, now time.Time) (map[int64]bool, error) {
	onShift := make(map[int64]bool)
	if len(profileIDs) == 0 {
		return onShift, nil
	}
	var slots []models.AgentTeamSchedule
	if err := ForOrganization(db, organizationID).Select("agent_profile_id", "start_at", "end_at").
		Where("agent_profile_id IN ? AND status = ? AND start_at < ? AND end_at > ?", profileIDs, enums.StatusOk, day.AddDate(0, 0, 1), day).
		Find(&slots).Error; err != nil {
		return nil, err
	}
	for _, slot := range slots {
		onShift[slot.AgentProfileID] = onShift[slot.AgentProfileID] || (!slot.StartAt.After(now) && slot.EndAt.After(now))
	}
	return onShift, nil
}
