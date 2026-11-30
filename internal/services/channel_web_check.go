package services

import (
	"errors"
	"slices"
	"strings"

	"reply/internal/pkg/config"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/pkg/utils"

	"github.com/mlogclub/simple/sqls"
)

func (s *channelService) TestWebChannel(id int64, userToken string) error {
	channel := s.Get(id)
	if channel == nil || channel.ChannelType != enums.ChannelTypeWeb || channel.Status != enums.StatusOk {
		return errorsx.InvalidParamI18n("error.e0209")
	}
	keys, required, err := s.customerSigningKeys(channel)
	if err != nil {
		return err
	}
	if strings.TrimSpace(config.Current().CustomerSession.Secret) == "" {
		return errorsx.BusinessErrorI18n(1, "error.customerSession.secretMissing")
	}
	agent := AIAgentService.ForOrganization(channel.OrganizationID).GetServingAgent(channel.AIAgentID)
	if agent == nil || agent.Status != enums.StatusOk {
		return errorsx.InvalidParamI18n("channel.webCheck.agentUnavailable")
	}
	userToken = strings.TrimSpace(userToken)
	if required || userToken != "" {
		_, err := openidentity.VerifyChannelUserTokenWithKeys(userToken, keys, channel.ChannelID, required)
		if err != nil {
			// A rejected visitor token must not expire the dashboard operator's session.
			var localized *errorsx.I18nError
			if errors.As(err, &localized) {
				return errorsx.InvalidParamI18n(localized.Key, localized.Args...)
			}
			return errorsx.InvalidParamI18n("error.e0265")
		}
	}
	return nil
}

func (s *channelService) TestWebChannelAgent(channelID, profileID int64) error {
	channel := s.Get(channelID)
	if channel == nil {
		return errorsx.InvalidParamI18n("error.e0209")
	}
	agent := AIAgentService.ForOrganization(channel.OrganizationID).GetServingAgent(channel.AIAgentID)
	profile := AgentProfileService.ForOrganization(channel.OrganizationID).Get(profileID)
	if agent == nil || profile == nil || profile.Status != enums.StatusOk || profile.TeamID <= 0 ||
		!slices.Contains(utils.SplitInt64s(agent.TeamIDs), profile.TeamID) {
		return errorsx.InvalidParamI18n("channel.webCheck.staffUnavailable")
	}
	user := UserService.Get(profile.UserID)
	if user == nil || user.Status != enums.StatusOk {
		return errorsx.InvalidParamI18n("channel.webCheck.staffUnavailable")
	}
	roles, err := AuthService.loadUserRoleCodes(sqls.DB(), user.ID)
	if err != nil {
		return err
	}
	access, err := OrganizationService.ResolveTenant(&dto.AuthPrincipal{
		UserID: user.ID, UserType: user.UserType, Roles: roles,
	}, channel.OrganizationID)
	if err != nil {
		return errorsx.InvalidParamI18n("channel.webCheck.staffUnavailable")
	}
	permissions := access.PermissionCodes()
	for _, required := range []constants.Permission{
		constants.PermissionConversationView, constants.PermissionConversationClaim, constants.PermissionConversationSend,
		constants.PermissionConversationTransfer, constants.PermissionConversationClose,
	} {
		if !slices.Contains(permissions, required.Code) {
			return errorsx.InvalidParamI18n("channel.webCheck.staffPermission", required.Code)
		}
	}
	return nil
}
