package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

const customerChatEntryTTL = time.Minute

func (s *customerSessionService) IssueChatEntry(channel *models.Channel, external openidentity.ExternalUser) (string, error) {
	if channel == nil || channel.ChannelType != enums.ChannelTypeWeb || channel.Status != enums.StatusOk ||
		(external.ExternalSource != enums.ExternalSourceExternal && external.ExternalSource != enums.ExternalSourceUser) {
		return "", errorsx.UnauthorizedI18n("error.e0265")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	code := hex.EncodeToString(random)
	entry := models.CustomerChatEntry{
		CodeHash: customerEntryHash(code), ChannelID: channel.ID, ExternalSource: external.ExternalSource,
		ExternalID: external.ExternalID, ExternalName: external.ExternalName, ExpiresAt: time.Now().Add(customerChatEntryTTL),
	}
	return code, repositories.CreateCustomerChatEntry(sqls.DB(), &entry)
}

func (s *customerSessionService) ExchangeChatEntry(channel *models.Channel, code string) (*response.CustomerSessionExchangeResponse, error) {
	if channel == nil || channel.ChannelType != enums.ChannelTypeWeb || channel.Status != enums.StatusOk || len(code) != 64 {
		return nil, errorsx.UnauthorizedI18n("error.e0265")
	}
	now, hash := time.Now(), customerEntryHash(code)
	db := sqls.DB()
	entry, err := repositories.FindCustomerChatEntry(db, hash, channel.ID, now)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.UnauthorizedI18n("error.e0265")
	}
	if err != nil {
		return nil, err
	}
	var result *response.CustomerSessionExchangeResponse
	err = sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		consumed, err := repositories.DeleteCustomerChatEntry(ctx.Tx, hash, channel.ID, time.Now())
		if err != nil {
			return err
		}
		if !consumed {
			return errorsx.UnauthorizedI18n("error.e0265")
		}
		result, err = s.exchangeInTransaction(ctx, channel, openidentity.ExternalUser{
			ExternalSource: entry.ExternalSource, ExternalID: entry.ExternalID, ExternalName: entry.ExternalName,
		})
		return err
	})
	return result, err
}

func customerEntryHash(code string) string {
	digest := sha256.Sum256([]byte(code))
	return hex.EncodeToString(digest[:])
}

func (s *customerSessionService) DeleteExpiredChatEntries() error {
	return repositories.DeleteExpiredCustomerChatEntries(sqls.DB(), time.Now())
}
