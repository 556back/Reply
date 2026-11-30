package migration

import (
	"reply/internal/models"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func init() {
	register(16, "replace instance-wide agent profile uniqueness with tenant uniqueness", func() error {
		return dropLegacyStaffingIndexes(sqls.DB())
	})
}

func dropLegacyStaffingIndexes(db *gorm.DB) error {
	profile := &models.AgentProfile{}
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(profile); err != nil {
		return err
	}
	for _, field := range []string{"user_id", "agent_code"} {
		index := db.NamingStrategy.IndexName(stmt.Schema.Table, field)
		if db.Migrator().HasIndex(profile, index) {
			if err := db.Migrator().DropIndex(profile, index); err != nil {
				return err
			}
		}
	}
	return nil
}
