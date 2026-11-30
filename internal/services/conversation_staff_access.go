package services

import (
	"slices"

	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

type staffConversationScope struct {
	StaffTeamScope
}

func (s *conversationService) staffScope(operator *dto.AuthPrincipal) staffConversationScope {
	return staffConversationScope{NewStaffTeamScope(operator)}
}

func (scope staffConversationScope) canRead(conversation *models.Conversation) bool {
	if conversation == nil || conversation.OrganizationID != scope.dataOrganizationID || scope.userID <= 0 {
		return false
	}
	return scope.admin || conversation.CurrentAssigneeID == scope.userID ||
		slices.Contains(scope.managedTeamIDs, conversation.CurrentTeamID) ||
		(scope.memberTeamID > 0 && conversation.CurrentTeamID == scope.memberTeamID &&
			conversation.Status == enums.IMConversationStatusPending)
}

func (s *conversationService) CanReadStaffConversation(conversation *models.Conversation, operator *dto.AuthPrincipal) bool {
	return s.staffScope(operator).canRead(conversation)
}

func (s *conversationService) RequireStaffConversation(id int64, operator *dto.AuthPrincipal) (*models.Conversation, error) {
	item := repositories.ConversationRepository.Get(repositories.ForOrganization(sqls.DB(), operator.DataOrganizationID()), id)
	if item == nil {
		return nil, errorsx.InvalidParamI18n("error.e0116")
	}
	if !s.CanReadStaffConversation(item, operator) {
		return nil, errorsx.ForbiddenI18n("error.e0225")
	}
	return item, nil
}

func (s *conversationService) ScopeStaffQuery(cnd *sqls.Cnd, operator *dto.AuthPrincipal) *sqls.Cnd {
	scope := s.staffScope(operator)
	cnd.Eq("organization_id", scope.dataOrganizationID)
	switch {
	case scope.admin:
		return cnd
	case scope.userID <= 0:
		return cnd.Where("1 = 0")
	case len(scope.managedTeamIDs) > 0:
		if scope.memberTeamID <= 0 {
			return cnd.Where("(current_assignee_id = ? OR current_team_id IN ?)", scope.userID, scope.managedTeamIDs)
		}
		return cnd.Where("(current_assignee_id = ? OR current_team_id IN ? OR (current_team_id = ? AND status = ?))",
			scope.userID, scope.managedTeamIDs, scope.memberTeamID, enums.IMConversationStatusPending)
	case scope.memberTeamID <= 0:
		return cnd.Eq("current_assignee_id", scope.userID)
	default:
		return cnd.Where("(current_assignee_id = ? OR (current_team_id = ? AND status = ?))",
			scope.userID, scope.memberTeamID, enums.IMConversationStatusPending)
	}
}

func (s *conversationService) ClaimConversation(id int64, reason string, operator *dto.AuthPrincipal) error {
	scope := s.staffScope(operator)
	profile := AgentProfileService.ForOrganization(scope.dataOrganizationID).GetByUserID(scope.userID)
	conversation := s.Get(id)
	if !scope.canRead(conversation) || profile == nil || profile.Status != enums.StatusOk ||
		(!scope.admin && (scope.memberTeamID <= 0 || conversation.CurrentTeamID != scope.memberTeamID)) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	return s.assignStaffConversation(id, profile, reason, operator)
}
