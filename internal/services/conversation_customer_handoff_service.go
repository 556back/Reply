package services

import (
	"errors"
	"log/slog"
	"slices"
	"time"

	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

const customerHandoffReason = "customer_requested"

func (s *conversationHumanDispatchService) HandoffByCustomer(conversationID, channelID int64, external openidentity.ExternalUser) (enums.IMConversationStatus, error) {
	conversation := ConversationService.Get(conversationID)
	if conversation == nil {
		return 0, errorsx.InvalidParamI18n("error.e0116")
	}
	if conversation.ChannelID != channelID || !ConversationService.IsCustomerConversationOwner(conversation, external) {
		return 0, errorsx.ForbiddenI18n("error.e0222")
	}
	if conversation.Status == enums.IMConversationStatusClosed {
		return 0, errorsx.InvalidParamI18n("error.e0119")
	}
	if conversation.Status == enums.IMConversationStatusActive || conversation.Status == enums.IMConversationStatusPending {
		return conversation.Status, nil
	}
	if conversation.ServiceMode != enums.IMConversationServiceModeAIFirst {
		return 0, errorsx.InvalidParamI18n("conversation.handoff.unavailable")
	}
	aiAgent := AIAgentService.ForOrganization(conversation.OrganizationID).GetServingAgent(conversation.AIAgentID)
	if aiAgent == nil || aiAgent.Status != enums.StatusOk {
		return 0, errorsx.InvalidParamI18n("conversation.handoff.unavailable")
	}

	now := time.Now()
	candidates, report, err := ConversationDispatchService.pickDispatchCandidates(conversation.OrganizationID, orderedPositiveIDs(aiAgent.TeamIDs), now)
	if err != nil {
		return 0, customerHandoffFailed(conversationID, err)
	}
	if len(report.ActiveScheduleTeams) == 0 {
		// Leave the conversation with AI so the visitor can retry during service hours.
		return enums.IMConversationStatusAIServing, nil
	}

	teamID := report.ActiveScheduleTeams[0]
	var started bool
	err = sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		userIDs := make([]int64, 0, len(candidates))
		for _, candidate := range candidates {
			userIDs = append(userIDs, candidate.profile.UserID)
		}
		slices.Sort(userIDs)
		// Order the shared staff locks before taking a conversation write lock.
		for _, userID := range slices.Compact(userIDs) {
			if err := repositories.LockDispatchUser(ctx.Tx, userID); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		var err error
		started, err = repositories.ConversationRepository.BeginHandoff(ctx.Tx, conversation, map[string]any{
			"status":           enums.IMConversationStatusPending,
			"current_team_id":  teamID,
			"handoff_at":       now,
			"handoff_reason":   customerHandoffReason,
			"dispatch_reason":  report.Reason,
			"update_user_id":   0,
			"update_user_name": displayExternalName(&external),
			"updated_at":       now,
		})
		if err != nil || !started {
			return err
		}
		if err := ConversationEventLogService.CreateEvent(ctx, conversationID, enums.IMEventTypeTransfer, enums.IMSenderTypeCustomer, 0, "访客请求转人工", customerHandoffReason); err != nil {
			return err
		}
		for _, candidate := range candidates {
			err := ConversationDispatchService.assignPendingConversation(ctx, conversationID, candidate.profile, "自动分配", now)
			if !errors.Is(err, errDispatchCapacity) {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, customerHandoffFailed(conversationID, err)
	}

	current := ConversationService.Get(conversationID)
	if current == nil {
		return 0, errorsx.InvalidParamI18n("error.e0116")
	}
	if current.ChannelID != channelID || current.CustomerID != conversation.CustomerID {
		return 0, errorsx.ForbiddenI18n("error.e0222")
	}
	if current.Status == enums.IMConversationStatusClosed {
		return 0, errorsx.InvalidParamI18n("error.e0119")
	}
	if started {
		switch {
		case current.CurrentAssigneeID > 0:
			publishAutoAssignedConversation(current)
		case current.Status == enums.IMConversationStatusPending:
			WsService.PublishConversationChanged(current, enums.IMRealtimeEventConversationUpdated)
		}
	}
	return current.Status, nil
}

func customerHandoffFailed(conversationID int64, err error) error {
	slog.Error("customer handoff failed", "conversation_id", conversationID, "error", err)
	return errorsx.BusinessErrorI18n(0, "conversation.handoff.failed")
}
