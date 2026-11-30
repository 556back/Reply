package services

import (
	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/repositories"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/sqls"
)

func (s *channelService) customerSigningKeys(channel *models.Channel) (openidentity.ChannelTokenKeys, bool, error) {
	secret, required, err := s.CustomerUserTokenSettings(channel)
	keys := openidentity.ChannelTokenKeys{Secret: secret}
	if err == nil && channel.ChannelType == enums.ChannelTypeWeb {
		cfg, parseErr := s.ParseWebChannelConfig(channel.ConfigJSON)
		if parseErr != nil {
			return keys, required, parseErr
		}
		keys.KeyID = cfg.UserTokenKeyID
		keys.PreviousSecret = cfg.PreviousUserTokenSecret
		keys.PreviousKeyID = cfg.PreviousUserTokenKeyID
		keys.PreviousExpiresAt = cfg.PreviousUserTokenExpiresAt
	}
	return keys, required, err
}

func (s *channelService) ResolveCustomerIdentity(ctx *gin.Context, channel *models.Channel) (*openidentity.ExternalUser, error) {
	keys, required, err := s.customerSigningKeys(channel)
	if err != nil {
		return nil, err
	}
	return openidentity.GetExternalUserWithKeys(ctx, keys, channel.ChannelID, required)
}

func (s *channelService) updateChannelConfig(current *models.Channel, columns map[string]any) error {
	updated, err := repositories.ChannelRepository.UpdateIfConfigMatches(s.scopedDB(sqls.DB()), current.ID, current.ConfigJSON, columns)
	if err != nil {
		return err
	}
	if !updated {
		return errorsx.InvalidParamI18n("channel.webCheck.configChanged")
	}
	return nil
}
