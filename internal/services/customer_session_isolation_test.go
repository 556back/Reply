package services

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/config"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/openidentity"

	"github.com/gin-gonic/gin"
)

func TestWebCustomerSessionAndConversationIsolation(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	originalConfig := config.GetCurrent()
	testConfig := config.Config{CustomerSession: config.CustomerSessionConfig{Secret: "test-only-widget-session-key"}}
	config.SetCurrent(&testConfig)
	t.Cleanup(func() { config.SetCurrent(originalConfig) })

	agentA := createWelcomeTestAIAgent(t, db, "")
	agentB := createWelcomeTestAIAgent(t, db, "")
	a := models.Channel{ChannelID: "business-a", ChannelType: enums.ChannelTypeWeb, AIAgentID: agentA.ID}
	b := models.Channel{ChannelID: "business-b", ChannelType: enums.ChannelTypeWeb, AIAgentID: agentB.ID}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&b).Error; err != nil {
		t.Fatal(err)
	}

	visitor := openidentity.ExternalUser{ExternalSource: enums.ExternalSourceExternal, ExternalID: "42"}
	verify := func(channel *models.Channel, token string) (*CustomerSessionVerifyResult, error) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		ctx.Request.Header.Set("Authorization", "Bearer "+token)
		return CustomerSessionService.VerifyRequest(ctx, channel)
	}
	exchange := func(channel *models.Channel, name string) (*models.Conversation, *openidentity.ExternalUser, string) {
		t.Helper()
		visitor.ExternalName = name
		session, err := CustomerSessionService.Exchange(channel, visitor)
		if err != nil {
			t.Fatal(err)
		}
		verified, err := verify(channel, session.CustomerSessionToken)
		if err != nil {
			t.Fatal(err)
		}
		conversation, err := ConversationService.Create(*verified.ExternalUser, channel.ID, channel.AIAgentID)
		if err != nil {
			t.Fatal(err)
		}
		return conversation, verified.ExternalUser, session.CustomerSessionToken
	}

	first, userA, tokenA := exchange(&a, "Visitor A")
	second, userB, _ := exchange(&b, "Visitor B")
	again, _, _ := exchange(&a, "Visitor A")
	if first.ID == second.ID || first.CustomerID == second.CustomerID || first.ID != again.ID {
		t.Fatal("matching must share the conversation within a channel and isolate customers across channels")
	}
	if first.AIAgentID != agentA.ID || second.AIAgentID != agentB.ID {
		t.Fatal("conversations must use their own channel's AI agent")
	}
	if _, err := verify(&b, tokenA); err == nil {
		t.Fatal("expected channel B to reject a session issued for channel A")
	}
	if !ConversationService.IsCustomerConversationOwner(first, *userA) ||
		ConversationService.IsCustomerConversationOwner(second, *userA) {
		t.Fatal("conversation ownership must include the issuing channel")
	}
	if _, err := MessageService.ValidateConversationSender(first.ID, enums.IMSenderTypeCustomer, nil, userB); err == nil {
		t.Fatal("expected cross-channel message access to fail")
	}
	if err := ConversationService.CloseCustomerConversation(first.ID, *userB); err == nil {
		t.Fatal("expected cross-channel close to fail")
	}
	socket := &ClientSession{External: userB, Role: realtimeRoleUser}
	if WsService.canSubscribeConversation(socket, first.ID) || !WsService.canSubscribeConversation(socket, second.ID) {
		t.Fatal("websocket topics must follow conversation ownership")
	}

	guest := openidentity.ExternalUser{ExternalSource: enums.ExternalSourceGuest, ExternalID: "anonymous"}
	guestSession, err := CustomerSessionService.Exchange(&a, guest)
	if err != nil {
		t.Fatal(err)
	}
	a.ConfigJSON = `{"requireUserToken":true}`
	if _, err := verify(&a, guestSession.CustomerSessionToken); err == nil {
		t.Fatal("previous guest sessions must stop working when the channel requires a signed user")
	}
}
