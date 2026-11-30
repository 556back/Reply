package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	aitooling "reply/internal/ai/tooling"

	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"
	svc "reply/internal/services"

	"github.com/mlogclub/simple/sqls"
)

type replyCommitService struct{}

type replyCommitInput struct {
	Conversation     models.Conversation
	Message          models.Message
	AIAgent          models.AIAgent
	ReplyText        string
	ClientPrefix     string
	WorkflowRunID    int64
	KnowledgeSources []dto.KnowledgeReplySource
	IncrementRound   bool
}

func newReplyCommitService() *replyCommitService {
	return &replyCommitService{}
}

func (s *replyCommitService) SendAIReply(input replyCommitInput) (*models.Message, error) {
	replyText, err := aitooling.NormalizeCustomerReply(input.ReplyText)
	if err != nil {
		return nil, err
	}
	payload := ""
	if len(input.KnowledgeSources) > 0 {
		data, err := json.Marshal(dto.KnowledgeReplyPayload{KnowledgeSources: input.KnowledgeSources})
		if err != nil {
			return nil, err
		}
		payload = string(data)
	}
	replyMessage, err := svc.MessageService.SendAIMessageWithRequestIDAndWorkflowRunID(
		input.Conversation.ID,
		input.AIAgent.ID,
		fmt.Sprintf("%s_%d", strings.TrimSpace(input.ClientPrefix), input.Message.ID),
		enums.IMMessageTypeText,
		replyText,
		payload,
		s.buildAIPrincipal(input.AIAgent),
		input.Message.RequestID,
		input.WorkflowRunID,
	)
	if err != nil || !input.IncrementRound {
		return replyMessage, err
	}
	if err := s.IncrementAIReplyRounds(input.Conversation.ID, input.Conversation.AIReplyRounds+1, input.AIAgent.Name); err != nil {
		return nil, err
	}
	return replyMessage, err
}

func (s *replyCommitService) CommitAIReply(input replyCommitInput) (*models.Message, error) {
	input.IncrementRound = true
	return s.SendAIReply(input)
}

func (s *replyCommitService) IncrementAIReplyRounds(conversationID int64, nextRounds int, aiAgentName string) error {
	return repositories.ConversationRepository.Updates(sqls.DB(), conversationID, map[string]any{
		"ai_reply_rounds":  nextRounds,
		"update_user_id":   0,
		"update_user_name": strings.TrimSpace(aiAgentName),
		"updated_at":       time.Now(),
	})
}

func (s *replyCommitService) buildAIPrincipal(aiAgent models.AIAgent) *dto.AuthPrincipal {
	username := "AI"
	if strings.TrimSpace(aiAgent.Name) != "" {
		username = aiAgent.Name
	}
	return &dto.AuthPrincipal{
		UserID:   0,
		Username: username,
		Nickname: username,
	}
}
