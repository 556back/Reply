package services

import (
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"
	"log/slog"
	"strings"
	"time"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
)

var ChannelMessageOutboxService = newChannelMessageOutboxService()

func newChannelMessageOutboxService() *channelMessageOutboxService {
	return &channelMessageOutboxService{}
}

type channelMessageOutboxService struct {
}

func (s *channelMessageOutboxService) Get(id int64) *models.ChannelMessageOutbox {
	return repositories.ChannelMessageOutboxRepository.Get(sqls.DB(), id)
}

func (s *channelMessageOutboxService) Take(where ...interface{}) *models.ChannelMessageOutbox {
	return repositories.ChannelMessageOutboxRepository.Take(sqls.DB(), where...)
}

func (s *channelMessageOutboxService) Find(cnd *sqls.Cnd) []models.ChannelMessageOutbox {
	return repositories.ChannelMessageOutboxRepository.Find(sqls.DB(), cnd)
}

func (s *channelMessageOutboxService) FindOne(cnd *sqls.Cnd) *models.ChannelMessageOutbox {
	return repositories.ChannelMessageOutboxRepository.FindOne(sqls.DB(), cnd)
}

func (s *channelMessageOutboxService) FindPageByParams(params *params.QueryParams) (list []models.ChannelMessageOutbox, paging *sqls.Paging) {
	return repositories.ChannelMessageOutboxRepository.FindPageByParams(sqls.DB(), params)
}

func (s *channelMessageOutboxService) FindPageByCnd(cnd *sqls.Cnd) (list []models.ChannelMessageOutbox, paging *sqls.Paging) {
	return repositories.ChannelMessageOutboxRepository.FindPageByCnd(sqls.DB(), cnd)
}

func (s *channelMessageOutboxService) Count(cnd *sqls.Cnd) int64 {
	return repositories.ChannelMessageOutboxRepository.Count(sqls.DB(), cnd)
}

func (s *channelMessageOutboxService) Create(t *models.ChannelMessageOutbox) error {
	return repositories.ChannelMessageOutboxRepository.Create(sqls.DB(), t)
}

func (s *channelMessageOutboxService) Update(t *models.ChannelMessageOutbox) error {
	return repositories.ChannelMessageOutboxRepository.Update(sqls.DB(), t)
}

func (s *channelMessageOutboxService) Updates(id int64, columns map[string]interface{}) error {
	return repositories.ChannelMessageOutboxRepository.Updates(sqls.DB(), id, columns)
}

func (s *channelMessageOutboxService) UpdateColumn(id int64, name string, value interface{}) error {
	return repositories.ChannelMessageOutboxRepository.UpdateColumn(sqls.DB(), id, name, value)
}

func (s *channelMessageOutboxService) Delete(id int64) {
	repositories.ChannelMessageOutboxRepository.Delete(sqls.DB(), id)
}

// GetByMessageID retrieves the outbox entry by message ID and channel type.
func (s *channelMessageOutboxService) GetByMessageID(channelType string, messageID int64) *models.ChannelMessageOutbox {
	return repositories.ChannelMessageOutboxRepository.Take(sqls.DB(), "channel_type = ? AND message_id = ?", channelType, messageID)
}

func (s *channelMessageOutboxService) ListPending(channelType string, limit int) []models.ChannelMessageOutbox {
	if limit <= 0 {
		limit = 20
	}
	channelType = strings.TrimSpace(channelType)
	db, now := sqls.DB(), time.Now()
	if err := repositories.ChannelMessageOutboxRepository.RecoverExpiredDeliveries(db, channelType, now, channelType == AIReplyOutboxType); err != nil {
		slog.Error("outbox lease recovery failed", "channel_type", channelType, "error", err)
	}
	items, err := repositories.ChannelMessageOutboxRepository.FindReady(db, channelType, now, limit)
	if err != nil {
		slog.Error("outbox query failed", "channel_type", channelType, "error", err)
	}
	return items
}

func (s *channelMessageOutboxService) RetryWxWorkFailure(id int64, operator *dto.AuthPrincipal) error {
	return s.ReviewDelivery(id, enums.ChannelTypeWxWorkKF, "retry", operator)
}

func (s *channelMessageOutboxService) IgnoreWxWorkFailure(id int64, operator *dto.AuthPrincipal) error {
	return s.ReviewDelivery(id, enums.ChannelTypeWxWorkKF, "ignore", operator)
}

func (s *channelMessageOutboxService) ReviewDelivery(id int64, channel, action string, operator *dto.AuthPrincipal) error {
	item := s.Get(id)
	if item == nil || (channel != "" && item.ChannelType != channel) {
		return errorsx.InvalidParamI18n("channel.outbox.recordMissing")
	}
	current := enums.ChannelMessageOutboxStatus(item.SendStatus)
	now := time.Now()
	columns := map[string]any{"next_retry_at": nil, "updated_at": now}
	switch {
	case action == "retry" && (current == enums.ChannelMessageOutboxStatusFailed ||
		current == enums.ChannelMessageOutboxStatusUncertain || current == enums.ChannelMessageOutboxStatusIgnored):
		columns["send_status"] = enums.ChannelMessageOutboxStatusPending
		columns["retry_count"] = 0
		columns["last_error"] = ""
	case action == "ignore" && (current == enums.ChannelMessageOutboxStatusFailed || current == enums.ChannelMessageOutboxStatusUncertain):
		columns["send_status"] = enums.ChannelMessageOutboxStatusIgnored
	case action == "confirm_sent" && current == enums.ChannelMessageOutboxStatusUncertain:
		columns["send_status"] = enums.ChannelMessageOutboxStatusSent
		columns["sent_at"] = now
		columns["last_error"] = ""
	default:
		return errorsx.InvalidParamI18n("channel.outbox.statusChanged")
	}
	if operator != nil {
		columns["update_user_id"] = operator.UserID
		columns["update_user_name"] = operator.Username
	}
	updated, err := repositories.ChannelMessageOutboxRepository.UpdateReviewableDelivery(sqls.DB(), id, item.SendStatus, columns)
	if err != nil {
		return err
	}
	if !updated {
		return errorsx.InvalidParamI18n("channel.outbox.statusChanged")
	}
	return nil
}
