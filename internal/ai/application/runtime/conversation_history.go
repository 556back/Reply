package runtime

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"reply/internal/models"
	"reply/internal/pkg/utils"
)

const (
	defaultHistoryMessages = 12
	maxHistoryMessages     = 20
	maxHistoryBytes        = 8 * 1024
	maxHistoryMessageBytes = 2 * 1024
)

func (e *AgentLoopEngine) loadConversationHistory(ctx context.Context, req RunInput) []models.Message {
	if e.history == nil || req.Conversation.ID <= 0 {
		return nil
	}
	limit := req.AIAgent.ContextWindow
	if limit <= 0 {
		limit = defaultHistoryMessages
	}
	items, err := e.history(ctx, req.Conversation.ID, req.UserMessage.ID, min(limit, maxHistoryMessages))
	if err != nil {
		slog.WarnContext(ctx, "Load Agent conversation history failed", "conversation_id", req.Conversation.ID, "message_id", req.UserMessage.ID, "error", err)
		return nil
	}
	history := make([]models.Message, 0, len(items))
	remaining := maxHistoryBytes
	for i := len(items) - 1; i >= 0 && remaining > 0; i-- {
		item := items[i]
		content := utils.BuildRuntimeMessageText(item.MessageType, item.Content)
		if content == "" {
			continue
		}
		item.Content = truncateHistoryText(content, min(remaining, maxHistoryMessageBytes))
		if item.Content == "" {
			break
		}
		remaining -= len(item.Content)
		history = append(history, item)
	}
	slices.Reverse(history)
	return history
}

// truncateHistoryText keeps the byte budget without splitting a UTF-8 character.
func truncateHistoryText(content string, limit int) string {
	if len(content) <= limit {
		return content
	}
	const suffix = "…"
	if limit <= len(suffix) {
		return ""
	}
	end := limit - len(suffix)
	for end > 0 && !utf8.RuneStart(content[end]) {
		end--
	}
	return content[:end] + suffix
}

func buildAgentLoopUserPrompt(req RunInput) string {
	parts := make([]string, 0, 3)
	if name := strings.TrimSpace(req.Conversation.CustomerName); name != "" {
		parts = append(parts, "Customer: "+name)
	}
	// The offline evaluator supplies its scenario as a summary on a synthetic conversation.
	if summary := strings.TrimSpace(req.Conversation.LastMessageSummary); req.Conversation.ID == 0 && summary != "" {
		parts = append(parts, "Recent summary: "+summary)
	}
	current := strings.TrimSpace(req.UserMessage.Content)
	if len(parts) == 0 {
		return current
	}
	parts = append(parts, "\nCurrent customer message:\n"+current)
	return "Customer context:\n" + strings.Join(parts, "\n")
}
