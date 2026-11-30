package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/common/strs"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

const AIReplyOutboxType = "ai_reply"
const outboxLeaseDuration = 12 * time.Minute

var errOutboxLeaseLost = errors.New("outbox lease lost")
var aiReplyBatchRunning atomic.Bool

func (s *channelMessageOutboxService) EnqueueCommittedMessage(db *gorm.DB, conversation *models.Conversation, message *models.Message) error {
	task := models.ChannelMessageOutbox{
		ConversationID: conversation.ID, MessageID: message.ID,
		SendStatus: string(enums.ChannelMessageOutboxStatusPending), NextRetryAt: &message.CreatedAt,
		AuditFields: message.AuditFields,
	}
	switch message.SenderType {
	case enums.IMSenderTypeCustomer:
		if conversation.Status != enums.IMConversationStatusAIServing || conversation.AIAgentID <= 0 || strings.TrimSpace(message.Content) == "" {
			return nil
		}
		task.ChannelType = AIReplyOutboxType
	case enums.IMSenderTypeAgent, enums.IMSenderTypeAI:
		channel := repositories.ChannelRepository.Get(db, conversation.ChannelID)
		if channel == nil || !acceptsOutboundMessage(channel.ChannelType, message.MessageType) {
			return nil
		}
		task.ChannelType = channel.ChannelType
		payload, err := json.Marshal(map[string]any{
			"conversationId": conversation.ID, "messageId": message.ID, "messageType": message.MessageType,
			"content": strings.TrimSpace(message.Content), "payload": strings.TrimSpace(message.Payload), "senderId": message.SenderID,
		})
		if err != nil {
			return err
		}
		task.Payload = string(payload)
	default:
		return nil
	}
	return repositories.ChannelMessageOutboxRepository.Create(db, &task)
}

func acceptsOutboundMessage(channel string, messageType enums.IMMessageType) bool {
	text := messageType == enums.IMMessageTypeText || messageType == enums.IMMessageTypeHTML
	switch channel {
	case enums.ChannelTypeWxWorkKF, enums.ChannelTypeTelegram, enums.ChannelTypeZaloOA, enums.ChannelTypeEmail:
		return text
	case enums.ChannelTypeSlack, enums.ChannelTypeDiscord, enums.ChannelTypeLark:
		return text || messageType == enums.IMMessageTypeImage || messageType == enums.IMMessageTypeAttachment
	default:
		return false
	}
}

func (s *channelMessageOutboxService) Claim(id int64, channel string) (*models.ChannelMessageOutbox, error) {
	now := time.Now()
	token := strs.UUID()
	db := sqls.DB()
	claimed, err := repositories.ChannelMessageOutboxRepository.ClaimDelivery(db, id, channel, token, now, now.Add(outboxLeaseDuration))
	if err != nil || !claimed {
		return nil, err
	}
	item := repositories.ChannelMessageOutboxRepository.Get(db, id)
	if item == nil || item.LeaseToken != token {
		return nil, errOutboxLeaseLost
	}
	return item, nil
}

func (s *channelMessageOutboxService) Finish(db *gorm.DB, item *models.ChannelMessageOutbox, columns map[string]any) error {
	applied, err := repositories.ChannelMessageOutboxRepository.FinishDelivery(db, item.ID, item.LeaseToken, columns)
	if err == nil && !applied {
		return errOutboxLeaseLost
	}
	return err
}

// A transport failure may occur after the other end has accepted the message.
// Hold those records for reconciliation when the remote result is unknown.
func (s *channelMessageOutboxService) HoldAmbiguousDelivery(item *models.ChannelMessageOutbox, err error) (bool, error) {
	var transportError net.Error
	if !errors.As(err, &transportError) && !errors.Is(err, context.Canceled) {
		return false, nil
	}
	return true, s.Finish(sqls.DB(), item, map[string]any{
		"send_status": enums.ChannelMessageOutboxStatusUncertain, "last_error": "delivery_receipt_unknown",
		"next_retry_at": nil, "updated_at": time.Now(),
	})
}

func (s *channelMessageOutboxService) DispatchAIReplies() {
	if RunAIReplyJob == nil || !aiReplyBatchRunning.CompareAndSwap(false, true) {
		return
	}
	defer aiReplyBatchRunning.Store(false)

	var group sync.WaitGroup
	for _, candidate := range s.ListPending(AIReplyOutboxType, 4) {
		group.Go(func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Error("AI reply task panicked", "outbox_id", candidate.ID)
				}
			}()
			if err := s.processAIReply(candidate.ID); err != nil {
				slog.Warn("AI reply task could not finish", "outbox_id", candidate.ID, "error", err)
			}
		})
	}
	group.Wait()
}

func (s *channelMessageOutboxService) processAIReply(id int64) error {
	item, err := s.Claim(id, AIReplyOutboxType)
	if err != nil || item == nil {
		return err
	}
	conversation := ConversationService.Get(item.ConversationID)
	message := MessageService.Get(item.MessageID)
	if conversation != nil && message != nil && conversation.Status == enums.IMConversationStatusAIServing && conversation.CurrentAssigneeID == 0 {
		if !hasAIReply(conversation.ID, message.ID) {
			ctx, cancel := context.WithTimeout(context.Background(), outboxLeaseDuration-time.Minute)
			err = RunAIReplyJob(ctx, *conversation, *message)
			cancel()
		}
		if err != nil && !hasAIReply(conversation.ID, message.ID) {
			return s.failAIReply(item)
		}
	}
	now := time.Now()
	return s.Finish(sqls.DB(), item, map[string]any{
		"send_status": enums.ChannelMessageOutboxStatusSent, "sent_at": now, "updated_at": now, "last_error": "", "next_retry_at": nil,
	})
}

func hasAIReply(conversationID, sourceMessageID int64) bool {
	keys := []string{"ai_reply", "ai_interrupt", "ai_resume", "ai_interrupt_expired", "ai_interrupt_resume"}
	for i, prefix := range keys {
		keys[i] = fmt.Sprintf("%s_%d", prefix, sourceMessageID)
	}
	return repositories.MessageRepository.Take(sqls.DB(), "conversation_id = ? AND sender_type = ? AND client_msg_id IN ?",
		conversationID, enums.IMSenderTypeAI, keys) != nil
}

func (s *channelMessageOutboxService) failAIReply(item *models.ChannelMessageOutbox) error {
	now := time.Now()
	attempts := item.RetryCount + 1
	status := enums.ChannelMessageOutboxStatusFailed
	var next *time.Time
	if attempts >= 5 {
		status = enums.ChannelMessageOutboxStatusIgnored
	} else {
		retryAt := now.Add(time.Duration(1<<attempts) * time.Second)
		next = &retryAt
	}
	return s.Finish(sqls.DB(), item, map[string]any{
		"send_status": status, "retry_count": attempts, "last_error": "ai_reply_failed",
		"next_retry_at": next, "updated_at": now,
	})
}
