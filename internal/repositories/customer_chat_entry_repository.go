package repositories

import (
	"time"

	"reply/internal/models"

	"gorm.io/gorm"
)

func FindCustomerChatEntry(db *gorm.DB, hash string, channelID int64, now time.Time) (*models.CustomerChatEntry, error) {
	var entry models.CustomerChatEntry
	query := db.Where("code_hash = ? AND channel_id = ? AND expires_at > ?", hash, channelID, now).First(&entry)
	return &entry, query.Error
}

func DeleteCustomerChatEntry(db *gorm.DB, hash string, channelID int64, now time.Time) (bool, error) {
	query := db.Where("code_hash = ? AND channel_id = ? AND expires_at > ?", hash, channelID, now).Delete(&models.CustomerChatEntry{})
	return query.RowsAffected == 1, query.Error
}

func CreateCustomerChatEntry(db *gorm.DB, entry *models.CustomerChatEntry) error {
	return db.Create(entry).Error
}

func DeleteExpiredCustomerChatEntries(db *gorm.DB, now time.Time) error {
	return db.Where("expires_at <= ?", now).Delete(&models.CustomerChatEntry{}).Error
}
