package migration

import (
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
	"reply/internal/testdb"
)

func TestScopeLegacyWidgetIdentities(t *testing.T) {
	for _, multiple := range []bool{false, true} {
		name := "one channel with known history"
		if multiple {
			name = "multiple channels with ambiguous history"
		}
		t.Run(name, func(t *testing.T) {
			db, err := testdb.Open(t, &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })
			if err := db.AutoMigrate(&models.Channel{}, &models.Conversation{}, &models.CustomerIdentity{}); err != nil {
				t.Fatal(err)
			}
			channel := models.Channel{ChannelID: "old-web", ChannelType: enums.ChannelTypeWeb}
			if err := db.Create(&channel).Error; err != nil {
				t.Fatal(err)
			}
			if multiple {
				other := models.Channel{ChannelID: "deleted-web", ChannelType: enums.ChannelTypeWeb, Status: enums.StatusDeleted}
				if err := db.Create(&other).Error; err != nil {
					t.Fatal(err)
				}
			}
			identities := []models.CustomerIdentity{
				{CustomerID: 1, ExternalSource: enums.ExternalSourceExternal, ExternalID: "known"},
				{CustomerID: 2, ExternalSource: enums.ExternalSourceExternal, ExternalID: "no-history"},
			}
			if err := db.Create(&identities).Error; err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			if err := db.Create(&models.Conversation{LastMessageAt: now, LastActiveAt: now, CustomerID: 1, ChannelID: channel.ID}).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := db.Transaction(scopeLegacyWidgetIdentities); err != nil {
					t.Fatal(err)
				}
			}
			var actual []models.CustomerIdentity
			if err := db.Order("customer_id").Find(&actual).Error; err != nil {
				t.Fatal(err)
			}
			if len(actual) != 2 || actual[1].ChannelID != nil {
				t.Fatal("legacy identities must remain intact and unmapped when there is no history")
			}
			if multiple {
				if actual[0].ChannelID != nil {
					t.Fatal("identity must stay unscoped when an older installation has multiple channels")
				}
			} else if actual[0].ChannelID == nil || *actual[0].ChannelID != channel.ID {
				t.Fatal("known identity must retain its original customer in the existing channel")
			}
		})
	}
}
