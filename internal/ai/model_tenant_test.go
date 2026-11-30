package ai

import (
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/testdb"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func TestEnabledModelUsesOnlyTheSelectedTenant(t *testing.T) {
	db, err := testdb.Open(t, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	previousDB := sqls.DB()
	sqls.SetDB(db)
	t.Cleanup(func() { sqls.SetDB(previousDB) })
	if err := db.AutoMigrate(&models.AIConfig{}); err != nil {
		t.Fatal(err)
	}

	configs := []models.AIConfig{
		{Name: "Default embedding", ModelType: enums.AIModelTypeEmbedding, SortNo: 10},
		{Name: "Tenant embedding", ModelType: enums.AIModelTypeEmbedding, OrganizationID: 42},
	}
	if err := db.Create(&configs).Error; err != nil {
		t.Fatal(err)
	}
	for _, config := range configs {
		ctx := WithOrganization(t.Context(), config.OrganizationID)
		model, err := Embedding.GetModel(ctx)
		if err != nil || model.ID != config.ID {
			t.Fatalf("tenant %d selected model %+v, err=%v", config.OrganizationID, model, err)
		}
	}
	if model, err := Embedding.GetModel(WithOrganization(t.Context(), 43)); model != nil || err == nil {
		t.Fatal("tenant without an embedding model was given a model from another tenant")
	}
}
