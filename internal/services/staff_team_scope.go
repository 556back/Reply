package services

import (
	"slices"

	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

type StaffTeamScope struct {
	organizationID     int64
	dataOrganizationID int64
	userID             int64
	admin              bool
	memberTeamID       int64
	managedTeamIDs     []int64
}

func NewStaffTeamScope(operator *dto.AuthPrincipal) StaffTeamScope {
	return loadStaffTeamScope(sqls.DB(), operator)
}

func loadStaffTeamScope(db *gorm.DB, operator *dto.AuthPrincipal) StaffTeamScope {
	if operator == nil || operator.UserID <= 0 {
		return StaffTeamScope{}
	}
	level := constants.RoleLevel(operator.Roles)
	scope := StaffTeamScope{organizationID: operator.OrganizationID, dataOrganizationID: operator.DataOrganizationID(), userID: operator.UserID, admin: level >= constants.RoleLevelAdmin}
	if scope.admin {
		return scope
	}
	db = repositories.ForOrganization(db, operator.DataOrganizationID())
	profile := repositories.AgentProfileRepository.FindOne(db, sqls.NewCnd().Eq("user_id", scope.userID).Eq("status", enums.StatusOk))
	if profile != nil {
		scope.memberTeamID = profile.TeamID
	}
	if level == constants.RoleLevelTeamLead {
		for _, team := range repositories.AgentTeamRepository.Find(db, sqls.NewCnd().Eq("leader_user_id", scope.userID).Eq("status", enums.StatusOk)) {
			scope.managedTeamIDs = append(scope.managedTeamIDs, team.ID)
		}
	}
	return scope
}

func (scope StaffTeamScope) CanView(teamID int64) bool {
	return scope.admin || (teamID > 0 && (teamID == scope.memberTeamID || slices.Contains(scope.managedTeamIDs, teamID)))
}

func (scope StaffTeamScope) CanManageTeam(teamID int64) bool {
	return scope.admin || slices.Contains(scope.managedTeamIDs, teamID)
}

func (scope StaffTeamScope) CanViewSchedule(schedule models.AgentTeamSchedule) bool {
	return scope.CanView(schedule.TeamID) && (schedule.AgentProfileID == 0 || schedule.ScheduledUserID == scope.userID || scope.CanManageTeam(schedule.TeamID))
}

func (scope StaffTeamScope) FilterSchedules(cnd *sqls.Cnd) *sqls.Cnd {
	cnd = scope.Filter(cnd, "team_id")
	if scope.admin {
		return cnd
	}
	if len(scope.managedTeamIDs) == 0 {
		return cnd.Where("(agent_profile_id = 0 OR scheduled_user_id = ?)", scope.userID)
	}
	return cnd.Where("(agent_profile_id = 0 OR scheduled_user_id = ? OR team_id IN ?)", scope.userID, scope.managedTeamIDs)
}

func (scope StaffTeamScope) Filter(cnd *sqls.Cnd, teamColumn string) *sqls.Cnd {
	if scope.admin {
		return cnd
	}
	teamIDs := slices.Clone(scope.managedTeamIDs)
	if scope.memberTeamID > 0 && !slices.Contains(teamIDs, scope.memberTeamID) {
		teamIDs = append(teamIDs, scope.memberTeamID)
	}
	if len(teamIDs) == 0 {
		return cnd.Where("1 = 0")
	}
	return cnd.In(teamColumn, teamIDs)
}

func (scope StaffTeamScope) RequireManagedTeams(teamIDs ...int64) error {
	if scope.admin {
		return nil
	}
	for _, teamID := range teamIDs {
		if !scope.CanManageTeam(teamID) {
			return errorsx.ForbiddenI18n("error.e0225")
		}
	}
	return nil
}
