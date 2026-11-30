package services_test

import (
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/services"
)

func TestConversationDispatchPrefersOldestAndProtectsCapacity(t *testing.T) {
	db := setupConversationHumanDispatchTestDB(t)
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	createHumanDispatchTeam(t, db, 1, "Queue")
	createHumanDispatchActiveSchedule(t, db, 1)
	createHumanDispatchAgentProfile(t, db, 101, 1, enums.ServiceStatusIdle, 1, true, enums.StatusOk)
	agent := models.AIAgent{Name: "Queue agent", TeamIDs: "1", Status: enums.StatusOk}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}

	first := createHumanDispatchConversation(t, db, agent.ID, enums.IMConversationStatusPending)
	if err := db.Model(&first).Update("created_at", time.Now().Add(-10*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	second := createHumanDispatchConversation(t, db, agent.ID, enums.IMConversationStatusPending)
	if err := db.Model(&second).Update("priority", 10).Error; err != nil {
		t.Fatal(err)
	}
	if assigned, err := services.ConversationDispatchService.DispatchPendingConversations(1); err != nil || assigned != 1 {
		t.Fatalf("dispatch oldest: %d, %v", assigned, err)
	}
	if services.ConversationService.Get(first.ID).CurrentAssigneeID != 101 {
		t.Fatal("oldest conversation did not get the seat")
	}
	if assigned, err := services.ConversationDispatchService.DispatchPendingConversations(1); err != nil || assigned != 0 {
		t.Fatalf("capacity exceeded: %d, %v", assigned, err)
	}
	if got := services.ConversationService.Get(second.ID); got.DispatchReason != "all_candidates_at_capacity" || got.DispatchNextAt == nil {
		t.Fatalf("blocked conversation should have a reason and retry time: %+v", got)
	}

	if err := db.Model(&first).Updates(map[string]any{"status": enums.IMConversationStatusClosed}).Error; err != nil {
		t.Fatal(err)
	}
	third := createHumanDispatchConversation(t, db, agent.ID, enums.IMConversationStatusPending)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []int64{second.ID, third.ID} {
		go func() {
			<-start
			_, err := services.ConversationDispatchService.DispatchConversation(id)
			results <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	if err := db.Model(&models.Conversation{}).Where("status = ? AND current_assignee_id = 101", enums.IMConversationStatusActive).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("concurrent capacity count %d, %v", count, err)
	}
}
