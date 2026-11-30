package services_test

import (
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/services"

	"github.com/mlogclub/simple/sqls"
)

func TestStaffAccessSeparatesManagedTeamsAndPersonalWork(t *testing.T) {
	setupTicketTestDB(t)
	db := sqls.DB()
	lead := createTestOperator(t, "team-lead")
	lead.Roles = []string{constants.RoleCodeCsTeamLeader}
	staff := createTestOperator(t, "staff-member")
	staff.Roles = []string{constants.RoleCodeCsUser}
	other := createTestOperator(t, "other-member")
	admin := createTestOperator(t, "operations-admin")
	teams := []models.AgentTeam{{Name: "A", LeaderUserID: lead.UserID}, {Name: "B"}, {Name: "C", LeaderUserID: lead.UserID}}
	if err := db.Create(&teams).Error; err != nil {
		t.Fatal(err)
	}
	profiles := []models.AgentProfile{
		{UserID: staff.UserID, TeamID: teams[0].ID, AgentCode: "a"},
		{UserID: other.UserID, TeamID: teams[1].ID, AgentCode: "b"},
	}
	if err := db.Create(&profiles).Error; err != nil {
		t.Fatal(err)
	}
	items := []models.Conversation{
		{CurrentTeamID: teams[0].ID, CurrentAssigneeID: staff.UserID, Status: enums.IMConversationStatusActive},
		{CurrentTeamID: teams[1].ID, CurrentAssigneeID: other.UserID, Status: enums.IMConversationStatusActive},
		{CurrentTeamID: teams[2].ID, Status: enums.IMConversationStatusPending},
		{Status: enums.IMConversationStatusPending},
	}
	now := time.Now()
	for i := range items {
		items[i].LastMessageAt = now
		items[i].LastActiveAt = now
		if err := db.Create(&items[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, check := range []struct {
		operator *dto.AuthPrincipal
		want     int
	}{{admin, 4}, {lead, 2}, {staff, 1}} {
		rows := services.ConversationService.Find(services.ConversationService.ScopeStaffQuery(sqls.NewCnd(), check.operator))
		if len(rows) != check.want {
			t.Fatalf("%s can see %d conversations, want %d", check.operator.Username, len(rows), check.want)
		}
	}
	for _, assigneeID := range []int64{staff.UserID, other.UserID} {
		req := createTestTicketRequest("scoped ticket")
		req.CurrentAssigneeID = assigneeID
		ticket, err := services.TicketService.CreateTicket(req, admin)
		if err != nil {
			t.Fatal(err)
		}
		for _, actor := range []*dto.AuthPrincipal{lead, staff} {
			if _, err := services.TicketService.GetDetail(ticket.ID, actor); (err == nil) != (assigneeID == staff.UserID) {
				t.Fatalf("unexpected ticket access for %s: %v", actor.Username, err)
			}
		}
	}
	if summary := services.TicketService.GetSummary(lead); summary.All != 1 {
		t.Fatalf("lead has %d tickets, want 1", summary.All)
	}
	tomorrow := time.Now().AddDate(0, 0, 1)
	schedule := request.CreateAgentTeamScheduleRequest{
		TeamID: teams[2].ID, StartAt: formatTestDateTime(tomorrow, "08:00:00"),
		EndAt: formatTestDateTime(tomorrow, "09:00:00"),
	}
	if _, err := services.AgentTeamScheduleService.CreateAgentTeamSchedule(schedule, lead); err != nil {
		t.Fatalf("lead could not schedule a managed team: %v", err)
	}
	schedule.TeamID = teams[1].ID
	if _, err := services.AgentTeamScheduleService.CreateAgentTeamSchedule(schedule, lead); err == nil {
		t.Fatal("lead could schedule an unrelated team")
	}
	schedule.TeamID = teams[0].ID
	if _, err := services.AgentTeamScheduleService.CreateAgentTeamSchedule(schedule, staff); err == nil {
		t.Fatal("ordinary staff could schedule their team")
	}
}
