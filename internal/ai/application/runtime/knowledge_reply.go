package runtime

import (
	"encoding/json"
	"strings"

	"reply/internal/ai/rag"
	"reply/internal/ai/tooling"
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/i18nx"
)

const maxReplyKnowledgeSources = 5

type knowledgeEvidence struct {
	ID int `json:"id"`
	dto.KnowledgeReplySource
	Excerpt string `json:"excerpt"`
}

func appendKnowledgeEvidence(evidence []knowledgeEvidence, hits []rag.RetrieveResult) []knowledgeEvidence {
	for _, hit := range hits {
		title := strings.TrimSpace(hit.DocumentTitle)
		if hit.FaqID > 0 {
			title = strings.TrimSpace(hit.FaqQuestion)
		}
		if title == "" {
			title = strings.TrimSpace(hit.Title)
		}
		title, err := tooling.NormalizeCustomerReply(title)
		excerpt := tooling.SanitizePreview(hit.Content)
		if err != nil || excerpt == "" {
			continue
		}
		section, _ := tooling.NormalizeCustomerReply(hit.SectionPath)
		evidence = append(evidence, knowledgeEvidence{
			ID: len(evidence) + 1,
			KnowledgeReplySource: dto.KnowledgeReplySource{
				Title: title, Section: section,
			},
			Excerpt: excerpt,
		})
	}
	return evidence
}

func knowledgeEvidenceJSON(evidence []knowledgeEvidence) string {
	if len(evidence) == 0 {
		return "[]"
	}
	text, _ := json.Marshal(evidence)
	return string(text)
}

func resolveKnowledgeReplySources(evidence []knowledgeEvidence, ids []int) []dto.KnowledgeReplySource {
	if len(ids) == 0 || len(ids) > maxReplyKnowledgeSources {
		return nil
	}
	sources := make([]dto.KnowledgeReplySource, 0, len(ids))
	seen := make(map[dto.KnowledgeReplySource]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || id > len(evidence) {
			return nil
		}
		source := evidence[id-1].KnowledgeReplySource
		if !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
	}
	return sources
}

func evaluateKnowledgeReply(mode enums.KnowledgeAnswerMode, state agentLoopExecutionState) (sources []dto.KnowledgeReplySource, useFallback bool) {
	if state.Decision != nil {
		if state.Decision.Action != ConversationActionReply {
			return nil, false
		}
		switch state.Decision.KnowledgeOutcome {
		case "grounded":
			sources := resolveKnowledgeReplySources(state.KnowledgeEvidence, state.Decision.KnowledgeSourceIDs)
			return sources, len(sources) == 0
		case "general":
			return nil, false
		case "unanswerable":
			return nil, true
		}
	}
	return nil, mode == enums.KnowledgeAnswerModeStrict && !state.HasBusinessResult
}

func knowledgeFallbackReply(agent models.AIAgent) string {
	if message := strings.TrimSpace(agent.FallbackMessage); message != "" {
		return message
	}
	if agent.FallbackMode == enums.AIAgentFallbackModeSuggestRetry {
		return i18nx.Get("conversation.knowledge.clarify")
	}
	return i18nx.Get("conversation.knowledge.noAnswer")
}
