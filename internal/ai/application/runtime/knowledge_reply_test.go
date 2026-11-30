package runtime

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	ai "reply/internal/ai"
	"reply/internal/ai/rag"
	"reply/internal/ai/runtime/retrievers"
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/toolx"
	svc "reply/internal/services"
)

func TestKnowledgeReplyUsesOnlySelectedEvidence(t *testing.T) {
	evidence := appendKnowledgeEvidence(nil, []rag.RetrieveResult{
		{FaqID: 81, FaqQuestion: "发票在哪里下载？", Content: "进入订单详情的发票页。"},
		{DocumentID: 21, DocumentTitle: "账号操作指南", SectionPath: "双重验证", Content: "在安全设置修改。"},
	})
	tests := []struct {
		name     string
		outcome  string
		ids      []int
		want     []dto.KnowledgeReplySource
		fallback bool
	}{
		{"selected only", "grounded", []int{2, 2}, []dto.KnowledgeReplySource{{Title: "账号操作指南", Section: "双重验证"}}, false},
		{"invalid id", "grounded", []int{1, 3}, nil, true},
		{"empty ids", "grounded", nil, nil, true},
		{"no supporting evidence", "unanswerable", []int{1}, nil, true},
		{"small talk", "general", nil, nil, false},
		{"missing decision fields", "", nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, fallback := evaluateKnowledgeReply(enums.KnowledgeAnswerModeStrict, agentLoopExecutionState{
				KnowledgeEvidence: evidence,
				Decision:          &ConversationDecision{Action: ConversationActionReply, KnowledgeOutcome: tt.outcome, KnowledgeSourceIDs: tt.ids},
			})
			if !slices.Equal(got, tt.want) || fallback != tt.fallback {
				t.Fatalf("sources = %+v, fallback = %t; want %+v, %t", got, fallback, tt.want, tt.fallback)
			}
		})
	}
}

func TestKnowledgeToolAddsSourcesToTheSameTurn(t *testing.T) {
	engine := NewAgentLoopEngine()
	engine.retrieve = func(_ context.Context, agent models.AIAgent, query string) (*retrievers.KnowledgeRetrieveResult, error) {
		if agent.KnowledgeIDs != "7" || query != "发票下载" {
			t.Fatalf("unexpected bound knowledge search: %q, %q", agent.KnowledgeIDs, query)
		}
		return &retrievers.KnowledgeRetrieveResult{ContextResults: []rag.RetrieveResult{
			{FaqID: 22, FaqQuestion: "发票下载入口", Content: "订单详情的发票页。"},
		}}, nil
	}
	state := agentLoopExecutionState{KnowledgeEvidence: appendKnowledgeEvidence(nil, []rag.RetrieveResult{
		{FaqID: 9, FaqQuestion: "更改账号", Content: "打开账号设置。"},
	})}
	var records []svc.AgentLoopToolCallInput
	execute := engine.toolSearchExecutor(
		RunInput{AIAgent: models.AIAgent{KnowledgeIDs: "7"}},
		agentLoopTurn{AllowedTools: []string{toolx.BuiltinKnowledgeRetrieve.Code}},
		&state,
		&records,
	)
	result, err := execute(context.Background(), ai.ToolCall{Name: toolx.BuiltinKnowledgeRetrieve.Code, Arguments: `{"query":"发票下载"}`})
	if err != nil {
		t.Fatal(err)
	}
	var returned []knowledgeEvidence
	if err := json.Unmarshal([]byte(result), &returned); err != nil || len(returned) != 1 || returned[0].ID != 2 || !strings.Contains(returned[0].Excerpt, "发票页") {
		t.Fatalf("unexpected tool response: %s, %v", result, err)
	}
	sources := resolveKnowledgeReplySources(state.KnowledgeEvidence, []int{2})
	if len(sources) != 1 || sources[0].Title != "发票下载入口" {
		t.Fatalf("unexpected resolved sources after another search: %+v", sources)
	}
}
