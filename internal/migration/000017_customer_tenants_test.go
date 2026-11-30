package migration

import (
	"testing"
	"time"

	"reply/internal/models"
)

func TestCustomerMigrationPreservesOwnershipAndTenantCompanyNames(t *testing.T) {
	db := setupBootstrapAdminTestDB(t)
	if err := db.AutoMigrate(&models.Customer{}, &models.Company{}, &models.CustomerIdentity{}, &models.Conversation{}, &models.Channel{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX uk_company_name ON t_company(name)").Error; err != nil {
		t.Fatal(err)
	}
	const tenant = int64(23)
	channel := models.Channel{OrganizationID: tenant, ChannelID: "tenant-channel"}
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	customers := []models.Customer{{Name: "Channel visitor"}, {Name: "Conversation visitor"}, {Name: "Default customer"}}
	if err := db.Create(&customers).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, item := range []any{
		&models.CustomerIdentity{CustomerID: customers[0].ID, ChannelID: &channel.ID, ExternalID: "widget-visitor"},
		&models.Conversation{CustomerID: customers[1].ID, OrganizationID: tenant, LastMessageAt: now, LastActiveAt: now},
		&models.Conversation{CustomerID: customers[2].ID, LastMessageAt: now, LastActiveAt: now},
	} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	conflicting := models.Conversation{CustomerID: customers[0].ID, LastMessageAt: now, LastActiveAt: now}
	if err := db.Create(&conflicting).Error; err != nil {
		t.Fatal(err)
	}
	if err := migrateCustomerTenants(db); err == nil {
		t.Fatal("the migration accepted a customer with conflicting references")
	}
	var moved int64
	if err := db.Model(&models.Customer{}).Where("organization_id <> 0").Count(&moved).Error; err != nil || moved != 0 {
		t.Fatalf("the failed migration changed %d customers: %v", moved, err)
	}
	if err := db.Delete(&conflicting).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrateCustomerTenants(db); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []int64{tenant, tenant, 0} {
		var customer models.Customer
		if err := db.First(&customer, customers[i].ID).Error; err != nil || customer.OrganizationID != want {
			t.Fatalf("customer %d mapped to %d, want %d: %v", customer.ID, customer.OrganizationID, want, err)
		}
	}
	for _, organizationID := range []int64{tenant, 0} {
		if err := db.Create(&models.Company{OrganizationID: organizationID, Name: "Shared name"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.Company{OrganizationID: tenant, Name: "Shared name"}).Error; err == nil {
		t.Fatal("company names must remain unique within a tenant")
	}
}
