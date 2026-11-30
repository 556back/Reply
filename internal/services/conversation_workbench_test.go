package services

import (
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"

	"github.com/mlogclub/simple/sqls"
)

func TestWorkbenchPendingCountMatchesUnfilteredQueue(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	now := time.Now()
	conversations := []models.Conversation{
		{LastMessageAt: now, LastActiveAt: now, Status: enums.IMConversationStatusPending, CustomerName: "Billing"},
		{LastMessageAt: now, LastActiveAt: now, Status: enums.IMConversationStatusPending, CustomerName: "Orders"},
		{LastMessageAt: now, LastActiveAt: now, Status: enums.IMConversationStatusActive, CurrentAssigneeID: 1},
		{LastMessageAt: now, LastActiveAt: now, Status: enums.IMConversationStatusClosed},
	}
	if err := db.Create(&conversations).Error; err != nil {
		t.Fatal(err)
	}

	_, page, err := ConversationService.ListConversations(1, request.AgentConversationFilterPending, "Billing", &sqls.Paging{Page: 1, Limit: 1})
	if err != nil || page.Total != 1 {
		t.Fatalf("expected one filtered conversation, page=%+v err=%v", page, err)
	}
	if count := ConversationService.CountPendingConversations(); count != 2 {
		t.Fatalf("expected both pending conversations, got %d", count)
	}
}

func TestWorkbenchLatestTransferReasons(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	if err := db.AutoMigrate(&models.ConversationAssignment{}); err != nil {
		t.Fatal(err)
	}
	transfers := []models.ConversationAssignment{
		{ConversationID: 1, AssignType: string(enums.IMAssignmentTypeTransfer), Reason: "Old transfer"},
		{ConversationID: 1, AssignType: string(enums.IMAssignmentTypeTransfer), Reason: "Latest transfer"},
		{ConversationID: 1, AssignType: string(enums.IMAssignmentTypeAssign), Reason: "Assignment only"},
		{ConversationID: 2, AssignType: string(enums.IMAssignmentTypeTransfer), Reason: "Other conversation"},
	}
	if err := db.Create(&transfers).Error; err != nil {
		t.Fatal(err)
	}
	reasons, err := ConversationAssignmentService.LatestTransferReasons([]int64{1, 3})
	if err != nil || len(reasons) != 1 || reasons[1] != "Latest transfer" {
		t.Fatalf("unexpected workbench transfer reasons: %v, err=%v", reasons, err)
	}
}
