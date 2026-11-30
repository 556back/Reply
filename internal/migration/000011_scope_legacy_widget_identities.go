package migration

import (
	"slices"

	"reply/internal/models"
	"reply/internal/pkg/enums"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func init() {
	register(11, "scope legacy widget customer identities", func() error {
		return sqls.DB().Transaction(scopeLegacyWidgetIdentities)
	})
}

func scopeLegacyWidgetIdentities(db *gorm.DB) error {
	var channelIDs []int64
	if err := db.Model(&models.Channel{}).
		Where("channel_type IN ?", []string{enums.ChannelTypeWeb, enums.ChannelTypeWechatMP}).
		Limit(2).Pluck("id", &channelIDs).Error; err != nil {
		return err
	}
	// The old identity records do not establish the issuing channel. Only
	// migrate a single-widget installation with unambiguous conversation history.
	if len(channelIDs) != 1 {
		return nil
	}
	channelID := channelIDs[0]
	sources := []enums.ExternalSource{enums.ExternalSourceExternal, enums.ExternalSourceGuest}
	customers := db.Model(&models.Conversation{}).Select("customer_id").
		Group("customer_id").Having("MIN(channel_id) = ? AND MAX(channel_id) = ?", channelID, channelID)
	uniqueIdentities := db.Model(&models.CustomerIdentity{}).Select("MIN(id)").
		Where("external_source IN ?", sources).
		Group("external_source, external_id").Having("COUNT(*) = 1")

	var identityIDs []int64
	if err := db.Model(&models.CustomerIdentity{}).
		Where("channel_id IS NULL AND id IN (?) AND customer_id IN (?)", uniqueIdentities, customers).
		Pluck("id", &identityIDs).Error; err != nil {
		return err
	}
	for ids := range slices.Chunk(identityIDs, 500) {
		if err := db.Model(&models.CustomerIdentity{}).
			Where("id IN ? AND channel_id IS NULL", ids).UpdateColumn("channel_id", channelID).Error; err != nil {
			return err
		}
	}
	return nil
}
