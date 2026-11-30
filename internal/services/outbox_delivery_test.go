package services

import (
	"context"
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"
)

func TestAIOutboxRecoversExpiredLeaseAndPreservesTurnOrder(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	agent := createWelcomeTestAIAgent(t, db, "")
	visitor := welcomeTestExternalUser("lease-recovery")
	conversation, err := ConversationService.Create(visitor, 11, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, clientID := range []string{"first", "second"} {
		msg, err := MessageService.SendCustomerMessage(conversation.ID, clientID, enums.IMMessageTypeText, clientID, "", visitor)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, msg.ID)
	}
	queue := ChannelMessageOutboxService
	ready := queue.ListPending(AIReplyOutboxType, 10)
	if len(ready) != 1 || ready[0].MessageID != ids[0] {
		t.Fatalf("unexpected first ready turn: %v", ready)
	}
	stale, err := queue.Claim(ready[0].ID, AIReplyOutboxType)
	if err != nil || stale == nil {
		t.Fatalf("claim first task: %v", err)
	}
	if duplicate, err := queue.Claim(stale.ID, AIReplyOutboxType); err != nil || duplicate != nil {
		t.Fatalf("duplicate claim: %v, %v", duplicate, err)
	}
	if err := db.Model(stale).UpdateColumn("lease_until", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	previous := RunAIReplyJob
	var executed []int64
	RunAIReplyJob = func(_ context.Context, _ models.Conversation, msg models.Message) error {
		executed = append(executed, msg.ID)
		return nil
	}
	t.Cleanup(func() { RunAIReplyJob = previous })
	queue.DispatchAIReplies()
	queue.DispatchAIReplies()
	if len(executed) != 2 || executed[0] != ids[0] || executed[1] != ids[1] {
		t.Fatalf("unexpected replay order: %v", executed)
	}
	if err := queue.Finish(db, stale, map[string]any{"send_status": enums.ChannelMessageOutboxStatusFailed}); err != errOutboxLeaseLost {
		t.Fatalf("expired lease could finish a recovered task: %v", err)
	}
}

func TestOutboxHoldsUnknownExternalReceipt(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	queue := ChannelMessageOutboxService
	task := models.ChannelMessageOutbox{
		ChannelType: enums.ChannelTypeTelegram, ConversationID: 1, MessageID: 1,
		SendStatus: string(enums.ChannelMessageOutboxStatusPending),
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	claimed, err := queue.Claim(task.ID, task.ChannelType)
	if err != nil || claimed == nil {
		t.Fatalf("claim: %v", err)
	}
	if err := db.Model(&task).UpdateColumn("lease_until", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if tasks := queue.ListPending(task.ChannelType, 10); len(tasks) != 0 {
		t.Fatal("unknown external receipt was retried")
	}
	if got := queue.Get(task.ID); got.SendStatus != string(enums.ChannelMessageOutboxStatusUncertain) {
		t.Fatalf("unexpected state: %s", got.SendStatus)
	}
	if err := queue.ReviewDelivery(task.ID, "", "confirm_sent", nil); err != nil {
		t.Fatal(err)
	}
	if got := queue.Get(task.ID); got.SendStatus != string(enums.ChannelMessageOutboxStatusSent) {
		t.Fatalf("unexpected reviewed state: %s", got.SendStatus)
	}
}

func TestCustomerMessageRollsBackWhenAIOutboxCannotBeWritten(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	agent := createWelcomeTestAIAgent(t, db, "")
	visitor := welcomeTestExternalUser("atomic-reply")
	conversation, err := ConversationService.Create(visitor, 11, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropTable(&models.ChannelMessageOutbox{}); err != nil {
		t.Fatal(err)
	}
	if _, err := MessageService.SendCustomerMessage(conversation.ID, "rolled-back", enums.IMMessageTypeText, "Question", "", visitor); err == nil {
		t.Fatal("expected a failed transaction")
	}
	var messages int64
	if err := db.Model(&models.Message{}).Where("conversation_id = ?", conversation.ID).Count(&messages).Error; err != nil || messages != 0 {
		t.Fatalf("message survived outbox failure: count=%d err=%v", messages, err)
	}
}
