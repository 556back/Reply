package repositories

import (
	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LockDispatchUser serializes automatic assignment across all tenant profiles.
func LockDispatchUser(db *gorm.DB, userID int64) error {
	var user models.User
	return db.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Take(&user, "id = ? AND status = ? AND deleted_at IS NULL", userID, enums.StatusOk).Error
}

func DispatchCapacity(db *gorm.DB, userID int64) (int, error) {
	var capacity int
	err := db.Model(&models.AgentProfile{}).
		Where("user_id = ? AND status = ? AND auto_assign_enabled = ? AND max_concurrent_count > 0", userID, enums.StatusOk, true).
		Select("COALESCE(MIN(max_concurrent_count), 0)").Scan(&capacity).Error
	return capacity, err
}

// LockDispatchProfile takes a write lock before reading the capacity.
func (r *agentProfileRepository) LockDispatchProfile(db *gorm.DB, id int64) error {
	return db.Model(&models.AgentProfile{}).Where("id = ?", id).
		UpdateColumn("id", gorm.Expr("id")).Error
}
