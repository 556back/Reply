package runtime

import (
	"context"
	"errors"
	"strings"
	"time"

	applicationruntime "reply/internal/ai/application/runtime"
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/i18nx"
	"reply/internal/pkg/tracex"
	"reply/internal/pkg/utils"
	svc "reply/internal/services"
)

func (s *aiReplyService) resolveReplyTimeout(aiAgent models.AIAgent) time.Duration {
	if aiAgent.ReplyTimeoutSeconds <= 0 {
		return time.Duration(defaultAIReplyAsyncTimeoutSeconds) * time.Second
	}
	if aiAgent.ReplyTimeoutSeconds > maxAIReplyAsyncTimeoutSeconds {
		return time.Duration(maxAIReplyAsyncTimeoutSeconds) * time.Second
	}
	return time.Duration(aiAgent.ReplyTimeoutSeconds) * time.Second
}

func (s *aiReplyService) RunReplyJob(ctx context.Context, conversation models.Conversation, message models.Message) error {
	aiAgent := svc.AIAgentService.ForOrganization(conversation.OrganizationID).GetServingAgent(conversation.AIAgentID)
	if aiAgent == nil || aiAgent.Status != enums.StatusOk {
		return nil
	}
	ctx, cancel := context.WithTimeout(tracex.ContextWithRequestID(ctx, message.RequestID), s.resolveReplyTimeout(*aiAgent))
	defer cancel()
	return s.TriggerReply(ctx, conversation, message, *aiAgent)
}

func (s *aiReplyService) TriggerReply(ctx context.Context, conversation models.Conversation, message models.Message, aiAgent models.AIAgent) (retErr error) {
	var summary *applicationruntime.RunResult
	replyCtx := aiReplyContext{
		Conversation: conversation,
		Message:      message,
		AIAgent:      aiAgent,
		SummaryRef:   &summary,
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.eligibility != nil && !s.eligibility.CanReply(conversation, message, aiAgent) {
		return nil
	}
	channelService := svc.ChannelService.ForOrganization(conversation.OrganizationID)
	channel := channelService.Get(conversation.ChannelID)
	if conversation.OrganizationID != 0 && !channelService.PublicEntryEnabled(channel) {
		return nil
	}
	if !IsAIAgentRolloutEligible(conversation, aiAgent, channel) {
		return nil
	}
	if pendingInterrupt := svc.ConversationInterruptService.FindLatestPendingByConversationID(conversation.ID); pendingInterrupt != nil {
		replyCtx.PendingInterrupt = pendingInterrupt
		return s.resumePendingInterrupt(ctx, replyCtx)
	}
	return s.executeReply(ctx, replyCtx)
}

func (s *aiReplyService) resumePendingInterrupt(ctx context.Context, replyCtx aiReplyContext) error {
	return s.interrupts.ResumePendingInterrupt(ctx, s, replyCtx)
}

func (s *aiReplyService) executeReply(ctx context.Context, replyCtx aiReplyContext) error {
	summary, err := s.executor.Run(ctx, runtimeReplyRunInput{
		Conversation: replyCtx.Conversation,
		Message:      replyCtx.Message,
		AIAgent:      replyCtx.AIAgent,
	})
	replyCtx.setSummary(summary)
	if err != nil {
		if len(utils.SplitInt64s(replyCtx.AIAgent.KnowledgeIDs)) > 0 {
			_, replyErr := s.commit.SendAIReply(replyCommitInput{
				Conversation: replyCtx.Conversation,
				Message:      replyCtx.Message,
				AIAgent:      replyCtx.AIAgent,
				ReplyText:    i18nx.Get("conversation.knowledge.unavailable"),
				ClientPrefix: "ai_reply",
			})
			return errors.Join(err, replyErr)
		}
		return err
	}
	if summary != nil && summary.Interrupted {
		return s.interrupts.HandleInterruptedSummary(s, replyCtx, summary)
	}
	if summary != nil && summary.HandoffRequested {
		if _, err := svc.ConversationHumanDispatchService.HandoffByAIWithRequestID(
			replyCtx.Conversation.ID,
			replyCtx.AIAgent,
			summary.HandoffReason,
			replyCtx.Message.RequestID,
		); err != nil {
			return err
		}
		return nil
	}
	if summary != nil && strings.TrimSpace(summary.ReplyText) != "" {
		_, err := s.commit.CommitAIReply(replyCommitInput{
			Conversation:     replyCtx.Conversation,
			Message:          replyCtx.Message,
			AIAgent:          replyCtx.AIAgent,
			ReplyText:        summary.ReplyText,
			ClientPrefix:     "ai_reply",
			WorkflowRunID:    summary.WorkflowRunID,
			KnowledgeSources: summary.KnowledgeSources,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
