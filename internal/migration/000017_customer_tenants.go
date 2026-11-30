package migration

import (
	"fmt"

	"reply/internal/models"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func init() {
	register(17, "assign legacy Web customers to their tenant", func() error {
		return migrateCustomerTenants(sqls.DB())
	})
}

func migrateCustomerTenants(db *gorm.DB) error {
	if err := backfillCustomerOrganizations(db); err != nil {
		return err
	}
	company := &models.Company{}
	if db.Migrator().HasIndex(company, "uk_company_name") {
		return db.Migrator().DropIndex(company, "uk_company_name")
	}
	return nil
}

func backfillCustomerOrganizations(db *gorm.DB) error {
	customerTable := db.NamingStrategy.TableName("Customer")
	identityTable := db.NamingStrategy.TableName("CustomerIdentity")
	channelTable := db.NamingStrategy.TableName("Channel")
	conversationTable := db.NamingStrategy.TableName("Conversation")

	// Unscoped identities belong to the default workspace. Include default
	// conversations so ambiguous ownership cannot move a shared customer.
	claims := fmt.Sprintf(`
		SELECT identity.customer_id, COALESCE(channel.organization_id, 0) AS organization_id
		FROM %s AS identity LEFT JOIN %s AS channel ON channel.id = identity.channel_id
		UNION ALL
		SELECT customer_id, organization_id FROM %s WHERE customer_id > 0`,
		identityTable, channelTable, conversationTable)
	owners := `SELECT customer_id, MIN(organization_id) AS first_org, MAX(organization_id) AS last_org
		FROM (` + claims + `) AS claims GROUP BY customer_id`

	return db.Transaction(func(tx *gorm.DB) error {
		var conflicts int64
		if err := tx.Raw(fmt.Sprintf(`SELECT COUNT(*) FROM %s AS customer
			JOIN (%s) AS owner ON owner.customer_id = customer.id
			WHERE owner.first_org <> owner.last_org
			OR (customer.organization_id <> 0 AND customer.organization_id <> owner.last_org)`, customerTable, owners)).Scan(&conflicts).Error; err != nil {
			return err
		}
		if conflicts > 0 {
			return fmt.Errorf("customer tenant backfill found %d customers with conflicting tenant references", conflicts)
		}
		return tx.Exec(fmt.Sprintf(`UPDATE %s AS customer
			JOIN (%s) AS owner ON owner.customer_id = customer.id
			SET customer.organization_id = owner.last_org
			WHERE customer.organization_id = 0 AND owner.last_org > 0`, customerTable, owners)).Error
	})
}
