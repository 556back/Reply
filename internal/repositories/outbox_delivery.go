package repositories

import (
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
)

func (r *channelMessageOutboxRepository) FindReady(db *gorm.DB, channel string, now time.Time, limit int) ([]models.ChannelMessageOutbox, error) {
	var items []models.ChannelMessageOutbox
	table := db.NamingStrategy.TableName("ChannelMessageOutbox")
	query := db.Table(table+" AS task").
		Where("task.channel_type = ? AND task.send_status IN ?", channel, outboxReadyStatuses).
		Where("(task.next_retry_at <= ? OR (task.send_status = ? AND task.next_retry_at IS NULL))", now, enums.ChannelMessageOutboxStatusPending).
		Where(`NOT EXISTS (
			SELECT 1 FROM `+table+` AS earlier
			WHERE earlier.channel_type = task.channel_type AND earlier.conversation_id = task.conversation_id
			AND earlier.message_id < task.message_id
			AND (earlier.send_status IN ? OR (earlier.send_status = ? AND earlier.next_retry_at IS NOT NULL))
		)`, []enums.ChannelMessageOutboxStatus{enums.ChannelMessageOutboxStatusPending, enums.ChannelMessageOutboxStatusSending}, enums.ChannelMessageOutboxStatusFailed)
	err := query.Order("task.next_retry_at").Order("task.id").Limit(limit).Find(&items).Error
	return items, err
}

var outboxReadyStatuses = []enums.ChannelMessageOutboxStatus{
	enums.ChannelMessageOutboxStatusPending, enums.ChannelMessageOutboxStatusFailed,
}

func (r *channelMessageOutboxRepository) ClaimDelivery(db *gorm.DB, id int64, channel, leaseToken string, now, leaseUntil time.Time) (bool, error) {
	result := db.Model(&models.ChannelMessageOutbox{}).
		Where("id = ? AND channel_type = ? AND send_status IN ?", id, channel, outboxReadyStatuses).
		Where("(next_retry_at <= ? OR (send_status = ? AND next_retry_at IS NULL))", now, enums.ChannelMessageOutboxStatusPending).
		Updates(map[string]any{"send_status": enums.ChannelMessageOutboxStatusSending, "lease_token": leaseToken, "lease_until": leaseUntil, "updated_at": now})
	return result.RowsAffected == 1, result.Error
}

func (r *channelMessageOutboxRepository) FinishDelivery(db *gorm.DB, id int64, leaseToken string, columns map[string]any) (bool, error) {
	columns["lease_token"] = ""
	columns["lease_until"] = nil
	result := db.Model(&models.ChannelMessageOutbox{}).
		Where("id = ? AND send_status = ? AND lease_token = ?", id, enums.ChannelMessageOutboxStatusSending, leaseToken).
		Updates(columns)
	return result.RowsAffected == 1, result.Error
}

func (r *channelMessageOutboxRepository) RecoverExpiredDeliveries(db *gorm.DB, channel string, now time.Time, retry bool) error {
	expired := func() *gorm.DB {
		return db.Model(&models.ChannelMessageOutbox{}).
			Where("channel_type = ? AND send_status = ?", channel, enums.ChannelMessageOutboxStatusSending).
			Where("(lease_until <= ? OR (lease_until IS NULL AND updated_at <= ?))", now, now.Add(-10*time.Minute))
	}
	columns := map[string]any{"lease_token": "", "lease_until": nil, "next_retry_at": nil, "updated_at": now}
	if retry {
		columns["retry_count"] = gorm.Expr("retry_count + 1")
		columns["send_status"], columns["last_error"] = enums.ChannelMessageOutboxStatusIgnored, "ai_reply_failed"
		if err := expired().Where("retry_count >= 4").Updates(columns).Error; err != nil {
			return err
		}
		columns["send_status"], columns["last_error"] = enums.ChannelMessageOutboxStatusPending, ""
	} else {
		columns["send_status"], columns["last_error"] = enums.ChannelMessageOutboxStatusUncertain, "delivery_receipt_unknown"
	}
	return expired().Updates(columns).Error
}

func (r *channelMessageOutboxRepository) UpdateReviewableDelivery(db *gorm.DB, id int64, previous string, columns map[string]any) (bool, error) {
	result := db.Model(&models.ChannelMessageOutbox{}).Where("id = ? AND send_status = ?", id, previous).Updates(columns)
	return result.RowsAffected == 1, result.Error
}
