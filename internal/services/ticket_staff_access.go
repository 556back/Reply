package services

import (
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func (s *ticketService) ScopeStaffQuery(cnd *sqls.Cnd, operator *dto.AuthPrincipal) *sqls.Cnd {
	return NewStaffTeamScope(operator).filterTickets(cnd)
}

func (scope StaffTeamScope) filterTickets(cnd *sqls.Cnd) *sqls.Cnd {
	cnd.Eq("organization_id", scope.dataOrganizationID)
	switch {
	case scope.admin:
		return cnd
	case scope.userID <= 0:
		return cnd.Where("1 = 0")
	case len(scope.managedTeamIDs) == 0:
		return cnd.Where("(current_assignee_id = ? OR (current_assignee_id = 0 AND create_user_id = ?))", scope.userID, scope.userID)
	default:
		return cnd.Where(`(current_assignee_id = ?
			OR current_assignee_id IN (SELECT user_id FROM t_agent_profile WHERE organization_id = ? AND team_id IN ? AND status = ?)
			OR (current_assignee_id = 0 AND (
				create_user_id = ?
				OR conversation_id IN (SELECT id FROM t_conversation WHERE organization_id = ? AND current_team_id IN ?)
				OR (conversation_id = 0 AND create_user_id IN (SELECT user_id FROM t_agent_profile WHERE organization_id = ? AND team_id IN ? AND status = ?))
			)))`, scope.userID, scope.dataOrganizationID, scope.managedTeamIDs, enums.StatusOk, scope.userID, scope.dataOrganizationID, scope.managedTeamIDs, scope.dataOrganizationID, scope.managedTeamIDs, enums.StatusOk)
	}
}

func (scope StaffTeamScope) requireTicket(db *gorm.DB, ticketID int64) (*models.Ticket, error) {
	ticket := repositories.TicketRepository.FindOne(db, scope.filterTickets(sqls.NewCnd().Eq("id", ticketID)))
	if ticket == nil {
		return nil, errorsx.InvalidParamI18n("error.e0178")
	}
	return ticket, nil
}

func (scope StaffTeamScope) requireTicketAssignee(db *gorm.DB, userID int64) error {
	if err := requireTenantStaffWithDB(db, scope.organizationID, userID); err != nil {
		return err
	}
	if scope.admin || userID == 0 || userID == scope.userID {
		return nil
	}
	profile := repositories.AgentProfileRepository.FindOne(repositories.ForOrganization(db, scope.dataOrganizationID), sqls.NewCnd().Eq("user_id", userID).Eq("status", enums.StatusOk))
	if profile == nil || !scope.CanView(profile.TeamID) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	return nil
}
