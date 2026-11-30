package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	ai "reply/internal/ai"
	"reply/internal/ai/rag"
	"reply/internal/ai/runtime/retrievers"
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/toolx"
	svc "reply/internal/services"

	"reply/internal/testdb"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func TestAgentApplicationRemembersConversationAcrossRuns(t *testing.T) {
	const (
		firstQuestion   = "蓝牙耳机能退货吗？"
		firstReply      = "您可以为蓝牙耳机申请退货。"
		humanReply      = "请保留包装。"
		followUp        = "那要在几天内？"
		contextualQuery = "蓝牙耳机退货期限"
		followUpReply   = "请在签收后七天内申请。"
	)
	type chatMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []chatMessage }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode model input: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		call := calls.Add(1)
		choice := map[string]any{"role": "assistant", "content": "完成"}
		finishReason := "stop"
		respondWithTool := func(name, arguments string) {
			finishReason = "tool_calls"
			choice["content"] = ""
			choice["tool_calls"] = []map[string]any{{
				"id": fmt.Sprintf("call-%d", call), "type": "function",
				"function": map[string]string{"name": name, "arguments": arguments},
			}}
		}
		decision := func(reply string) {
			respondWithTool("conversation_decision", fmt.Sprintf(`{"action":"reply","reply":%q,"handoffInitiator":"none","knowledgeOutcome":"grounded","knowledgeSourceIds":[1]}`, reply))
		}
		switch call {
		case 1:
			if len(input.Messages) != 2 || input.Messages[0].Role != "system" || input.Messages[1].Role != "user" || !strings.HasPrefix(input.Messages[1].Content, firstQuestion) {
				t.Errorf("unexpected first turn: %+v", input.Messages)
			}
			decision(firstReply)
		case 3:
			want := []chatMessage{{"user", firstQuestion}, {"assistant", firstReply}, {"assistant", humanReply}, {"user", followUp}}
			if len(input.Messages) != len(want)+1 || input.Messages[0].Role != "system" || !slices.Equal(input.Messages[1:], want) {
				t.Errorf("unexpected follow-up model history: %+v", input.Messages)
			}
			respondWithTool("tool_search", fmt.Sprintf(`{"toolCode":%q,"arguments":{"query":%q}}`, toolx.BuiltinKnowledgeRetrieve.Code, contextualQuery))
		case 4:
			if len(input.Messages) != 7 || input.Messages[6].Role != "tool" || !strings.Contains(input.Messages[6].Content, followUpReply) {
				t.Errorf("contextual knowledge evidence missing: %+v", input.Messages)
			}
			decision(followUpReply)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "test-response", "object": "chat.completion", "model": "test-model",
			"choices": []map[string]any{{"index": 0, "message": choice, "finish_reason": finishReason}},
		})
	}))
	t.Cleanup(server.Close)

	db, err := testdb.Open(t, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.AIConfig{}, &models.AIAgent{}, &models.AgentRevision{}, &models.Conversation{}, &models.Message{}, &models.AgentRun{}, &models.AgentStep{}, &models.AgentToolCall{}); err != nil {
		t.Fatal(err)
	}
	sqls.SetDB(db)
	create := func(item any) {
		t.Helper()
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	config := &models.AIConfig{Status: enums.StatusOk, Provider: enums.AIProviderOpenAI, BaseURL: server.URL + "/v1", ModelName: "test-model", APIKey: "test-key"}
	create(config)
	agent := &models.AIAgent{Status: enums.StatusOk, AIConfigID: config.ID}
	create(agent)
	revision := &models.AgentRevision{AgentID: agent.ID, Status: enums.StatusOk, Definition: `{"agent":{"knowledgeIds":"7","contextWindow":3,"maxSteps":6}}`}
	create(revision)
	if err := db.Model(agent).Update("published_revision_id", revision.ID).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	conversation := &models.Conversation{LastMessageAt: now, LastActiveAt: now, AIAgentID: agent.ID}
	otherConversation := &models.Conversation{LastMessageAt: now, LastActiveAt: now, AIAgentID: agent.ID}
	create(conversation)
	create(otherConversation)
	var nextMessage int
	addMessage := func(id int64, sender enums.IMSenderType, text string, status enums.IMMessageStatus, recalledAt *time.Time) int64 {
		nextMessage++
		message := &models.Message{ConversationID: id, SenderType: sender, MessageType: enums.IMMessageTypeText, Content: text, SendStatus: status, RecalledAt: recalledAt, ClientMsgID: fmt.Sprint(nextMessage)}
		create(message)
		return message.ID
	}
	var queries []string
	retrieve := func(_ context.Context, _ models.AIAgent, query string) (*retrievers.KnowledgeRetrieveResult, error) {
		queries = append(queries, query)
		switch query {
		case firstQuestion:
			return &retrievers.KnowledgeRetrieveResult{ContextResults: []rag.RetrieveResult{{FaqID: 1, FaqQuestion: firstQuestion, Content: firstReply}}}, nil
		case contextualQuery:
			return &retrievers.KnowledgeRetrieveResult{ContextResults: []rag.RetrieveResult{{FaqID: 2, FaqQuestion: contextualQuery, Content: followUpReply}}}, nil
		default:
			return nil, nil
		}
	}
	run := func(messageID int64) *RunResult {
		t.Helper()
		service := NewAgentApplicationService()
		service.runtime.engine.retrieve = retrieve
		result, err := service.Run(t.Context(), ApplicationRunInput{ConversationID: conversation.ID, MessageID: messageID, AIAgentID: agent.ID})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := run(addMessage(conversation.ID, enums.IMSenderTypeCustomer, firstQuestion, enums.IMMessageStatusSent, nil))
	if first.ReplyText != firstReply || first.HistoryMessageCount != 0 {
		t.Fatalf("unexpected first run: %+v", first)
	}
	addMessage(conversation.ID, enums.IMSenderTypeAI, first.ReplyText, enums.IMMessageStatusSent, nil)
	addMessage(conversation.ID, enums.IMSenderTypeAgent, humanReply, enums.IMMessageStatusRead, nil)
	addMessage(otherConversation.ID, enums.IMSenderTypeCustomer, "其他会话", enums.IMMessageStatusSent, nil)
	now = time.Now()
	addMessage(conversation.ID, enums.IMSenderTypeCustomer, "已撤回的消息", enums.IMMessageStatusSent, &now)
	addMessage(conversation.ID, enums.IMSenderTypeAI, "已撤回状态", enums.IMMessageStatusRecalled, nil)
	addMessage(conversation.ID, enums.IMSenderTypeAI, "发送失败的回复", enums.IMMessageStatusFailed, nil)
	addMessage(conversation.ID, enums.IMSenderTypeSystem, "会话已分配", enums.IMMessageStatusSent, nil)
	followUpID := addMessage(conversation.ID, enums.IMSenderTypeCustomer, followUp, enums.IMMessageStatusSent, nil)
	addMessage(conversation.ID, enums.IMSenderTypeCustomer, "后续消息", enums.IMMessageStatusSent, nil)
	if err := db.Model(conversation).Update("last_message_summary", "后续消息").Error; err != nil {
		t.Fatal(err)
	}
	second := run(followUpID)
	if second.ReplyText != followUpReply || second.HistoryMessageCount != 3 || len(second.KnowledgeSources) != 1 || second.KnowledgeSources[0].Title != contextualQuery {
		t.Fatalf("unexpected follow-up run: %+v", second)
	}
	if !slices.Equal(queries, []string{firstQuestion, followUp, contextualQuery}) || calls.Load() != 5 {
		t.Fatalf("unexpected searches or model calls: %v, %d", queries, calls.Load())
	}
}

func TestAgentReadToolsUseTriggerHistory(t *testing.T) {
	const current = "What is the deadline?"
	const prior = "I want to return my headphones."
	const future = "A later message must stay out."
	var records []svc.AgentLoopToolCallInput
	execute := NewAgentLoopEngine().toolSearchExecutor(RunInput{
		Conversation: models.Conversation{ID: 1, LastMessageSummary: future},
		UserMessage:  models.Message{SenderType: enums.IMSenderTypeCustomer, Content: current},
	}, agentLoopTurn{
		History:      []models.Message{{SenderType: enums.IMSenderTypeCustomer, Content: prior}},
		AllowedTools: agentLoopSafeBuiltinCodes(),
		ToolPolicy:   parseAgentLoopToolPolicy(""),
	}, &agentLoopExecutionState{}, &records)
	for _, code := range []string{toolx.BuiltinConversationContext.Code, toolx.GraphAnalyzeConversation.Code} {
		observation, err := execute(t.Context(), ai.ToolCall{Name: code, Arguments: "{}"})
		if err != nil || !strings.Contains(observation, current) || !strings.Contains(observation, prior) || strings.Contains(observation, future) {
			t.Fatalf("tool %s used a different turn's context: %q, %v", code, observation, err)
		}
	}
}

func TestConversationHistoryUsesBoundedUTF8Window(t *testing.T) {
	engine := NewAgentLoopEngine()
	longText := "ab" + strings.Repeat("你好", maxHistoryMessageBytes)
	engine.history = func(_ context.Context, conversationID, beforeMessageID int64, limit int) ([]models.Message, error) {
		if conversationID != 1 || beforeMessageID != 30 || limit != maxHistoryMessages {
			t.Fatalf("unexpected history window: conversation=%d before=%d limit=%d", conversationID, beforeMessageID, limit)
		}
		items := make([]models.Message, limit)
		for i := range items {
			items[i] = models.Message{ID: int64(i + 1), SenderType: enums.IMSenderTypeCustomer, Content: longText}
		}
		return items, nil
	}
	history := engine.loadConversationHistory(t.Context(), RunInput{
		Conversation: models.Conversation{ID: 1}, UserMessage: models.Message{ID: 30}, AIAgent: models.AIAgent{ContextWindow: 99},
	})
	if len(history) != 4 || history[0].ID != 17 || history[3].ID != 20 {
		t.Fatalf("expected only the four most recent messages, got %d", len(history))
	}
	for _, item := range history {
		if !utf8.ValidString(item.Content) || len(item.Content) > maxHistoryMessageBytes || !strings.HasSuffix(item.Content, "…") {
			t.Fatalf("invalid truncation for message %d, byte length %d", item.ID, len(item.Content))
		}
	}
}
