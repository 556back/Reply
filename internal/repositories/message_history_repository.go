package repositories

import (
	"slices"

	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
)

// FindConversationHistory returns the latest visible chat messages before the
// trigger, in chronological order. A zero cursor is used for synthetic turns.
func (r *messageRepository) FindConversationHistory(db *gorm.DB, conversationID, beforeMessageID int64, limit int) ([]models.Message, error) {
	query := db.Where("conversation_id = ? AND recalled_at IS NULL", conversationID).
		Where("sender_type IN ?", []enums.IMSenderType{enums.IMSenderTypeCustomer, enums.IMSenderTypeAI, enums.IMSenderTypeAgent}).
		Where("send_status NOT IN ?", []enums.IMMessageStatus{enums.IMMessageStatusSending, enums.IMMessageStatusFailed, enums.IMMessageStatusRecalled}).
		Where("(TRIM(content) <> '' OR message_type IN ?)", []enums.IMMessageType{enums.IMMessageTypeImage, enums.IMMessageTypeAttachment})
	if beforeMessageID > 0 {
		query = query.Where("id < ?", beforeMessageID)
	}
	var messages []models.Message
	if err := query.Order("id DESC").Limit(limit).Find(&messages).Error; err != nil {
		return nil, err
	}
	slices.Reverse(messages)
	return messages, nil
}
