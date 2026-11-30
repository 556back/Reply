package services_test

import (
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/openidentity"
	"reply/internal/services"

	"gorm.io/gorm"
)

func TestCustomerHandoffKeepsConversationAndIsIdempotent(t *testing.T) {
	for _, test := range []struct {
		name   string
		onDuty bool
		agent  bool
		want   enums.IMConversationStatus
	}{
		{"off hours", false, false, enums.IMConversationStatusAIServing},
		{"queued", true, false, enums.IMConversationStatusPending},
		{"assigned", true, true, enums.IMConversationStatusActive},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := setupConversationHumanDispatchTestDB(t)
			visitor, conversation := createCustomerHandoffConversation(t, db, enums.IMConversationServiceModeAIFirst)
			createHumanDispatchTeam(t, db, 1, "Support")
			if test.onDuty {
				createHumanDispatchActiveSchedule(t, db, 1)
			}
			if test.agent {
				createHumanDispatchAgentProfile(t, db, 101, 1, enums.ServiceStatusIdle, 3, true, enums.StatusOk)
			}
			history := models.Message{ConversationID: conversation.ID, SenderType: enums.IMSenderTypeCustomer, Content: "Previous question"}
			if err := db.Create(&history).Error; err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			sqlDB.SetMaxOpenConns(1)
			type result struct {
				status enums.IMConversationStatus
				err    error
			}
			start := make(chan struct{})
			results := make(chan result, 2)
			for range cap(results) {
				go func() {
					<-start
					status, err := services.ConversationHumanDispatchService.HandoffByCustomer(conversation.ID, 1, visitor)
					results <- result{status, err}
				}()
			}
			close(start)
			for range cap(results) {
				outcome := <-results
				if outcome.err != nil || outcome.status != test.want {
					t.Fatalf("HandoffByCustomer() = %v, %v; want %v", outcome.status, outcome.err, test.want)
				}
			}
			current := services.ConversationService.Get(conversation.ID)
			if current == nil || current.Status != test.want ||
				(current.HandoffAt != nil) != test.onDuty ||
				(current.CurrentTeamID == 1) != test.onDuty ||
				(current.CurrentAssigneeID == 101) != test.agent {
				t.Fatalf("unexpected conversation after handoff: %+v", current)
			}
			var requests int64
			if err := db.Model(&models.ConversationEventLog{}).
				Where("conversation_id = ? AND event_type = ? AND operator_type = ?", conversation.ID, enums.IMEventTypeTransfer, enums.IMSenderTypeCustomer).
				Count(&requests).Error; err != nil || (requests == 1) != test.onDuty || requests > 1 {
				t.Fatalf("unexpected number of handoff requests: %d, %v", requests, err)
			}
			var assignments int64
			if err := db.Model(&models.ConversationAssignment{}).Where("conversation_id = ?", conversation.ID).
				Count(&assignments).Error; err != nil || (assignments == 1) != test.agent || assignments > 1 {
				t.Fatalf("unexpected number of assignments: %d, %v", assignments, err)
			}
			if err := db.Where("conversation_id = ?", conversation.ID).First(&models.Message{}, history.ID).Error; err != nil {
				t.Fatalf("conversation history missing after handoff: %v", err)
			}
		})
	}
}

func TestCustomerHandoffRejectsWrongCustomerChannelAndServiceMode(t *testing.T) {
	db := setupConversationHumanDispatchTestDB(t)
	visitor, conversation := createCustomerHandoffConversation(t, db, enums.IMConversationServiceModeAIFirst)
	other := visitor
	other.ExternalID = "other-visitor"
	wrongChannel := visitor
	wrongChannel.ChannelID = 2
	for _, test := range []struct {
		channelID int64
		user      openidentity.ExternalUser
	}{
		{1, other},
		{2, visitor},
		{1, wrongChannel},
	} {
		if _, err := services.ConversationHumanDispatchService.HandoffByCustomer(conversation.ID, test.channelID, test.user); err == nil {
			t.Fatal("expected handoff outside the owning channel and customer to fail")
		}
	}

	aiOnlyVisitor, aiOnly := createCustomerHandoffConversation(t, db, enums.IMConversationServiceModeAIOnly)
	if _, err := services.ConversationHumanDispatchService.HandoffByCustomer(aiOnly.ID, 1, aiOnlyVisitor); err == nil {
		t.Fatal("expected AI-only conversation to reject handoff")
	}
	if err := services.ConversationService.CloseCustomerConversation(conversation.ID, visitor); err != nil {
		t.Fatal(err)
	}
	if _, err := services.ConversationHumanDispatchService.HandoffByCustomer(conversation.ID, 1, visitor); err == nil {
		t.Fatal("expected closed conversation to reject handoff")
	}
}

func TestCustomerHandoffRollsBackWhenAssignmentFails(t *testing.T) {
	db := setupConversationHumanDispatchTestDB(t)
	visitor, conversation := createCustomerHandoffConversation(t, db, enums.IMConversationServiceModeAIFirst)
	createHumanDispatchTeam(t, db, 1, "Support")
	createHumanDispatchActiveSchedule(t, db, 1)
	createHumanDispatchAgentProfile(t, db, 101, 1, enums.ServiceStatusIdle, 3, true, enums.StatusOk)
	if err := db.Migrator().DropTable(&models.ConversationAssignment{}); err != nil {
		t.Fatal(err)
	}
	if _, err := services.ConversationHumanDispatchService.HandoffByCustomer(conversation.ID, 1, visitor); err == nil {
		t.Fatal("expected assignment write to fail")
	}
	current := services.ConversationService.Get(conversation.ID)
	if current == nil || current.Status != enums.IMConversationStatusAIServing || current.HandoffAt != nil {
		t.Fatalf("handoff remained after rollback: %+v", current)
	}
	var requests int64
	if err := db.Model(&models.ConversationEventLog{}).Where("event_type = ?", enums.IMEventTypeTransfer).
		Count(&requests).Error; err != nil || requests != 0 {
		t.Fatalf("handoff event remained after rollback: %d, %v", requests, err)
	}
}

func createCustomerHandoffConversation(t *testing.T, db *gorm.DB, mode enums.IMConversationServiceMode) (openidentity.ExternalUser, *models.Conversation) {
	t.Helper()
	agent := createHumanDispatchAIAgent(t, db, mode, "1")
	visitor := openidentity.ExternalUser{
		ExternalSource: enums.ExternalSourceGuest,
		ExternalID:     "visitor-" + enums.GetIMConversationServiceModeLabel(mode),
		ChannelID:      1,
	}
	conversation, err := services.ConversationService.Create(visitor, 1, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	return visitor, conversation
}
