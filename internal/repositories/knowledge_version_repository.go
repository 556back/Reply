package repositories

import (
	"time"

	"reply/internal/models"
	"reply/internal/pkg/enums"

	"gorm.io/gorm"
)

var KnowledgeVersionRepository knowledgeVersionRepository

type knowledgeVersionRepository struct{}

func EditableKnowledgeRows(db *gorm.DB) *gorm.DB {
	return db.Where("knowledge_base_id > 0")
}

// LockBase serializes publication, rollback, and deletion for the same knowledge base.
func (knowledgeVersionRepository) LockBase(db *gorm.DB, id int64) (*models.KnowledgeBase, error) {
	if err := db.Model(&models.KnowledgeBase{}).Where("id = ?", id).
		UpdateColumn("published_version_id", gorm.Expr("published_version_id")).Error; err != nil {
		return nil, err
	}
	var base models.KnowledgeBase
	err := db.First(&base, "id = ?", id).Error
	return &base, err
}

func (knowledgeVersionRepository) List(db *gorm.DB, baseID int64, page, limit int) ([]models.KnowledgeVersion, int64, error) {
	query := db.Model(&models.KnowledgeVersion{}).Where("knowledge_base_id = ?", baseID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var versions []models.KnowledgeVersion
	if total == 0 || int64(page-1) > (total-1)/int64(limit) {
		return versions, total, nil
	}
	err := query.Omit("settings", "lease_token").Order("version DESC").Offset((page - 1) * limit).Limit(limit).Find(&versions).Error
	return versions, total, err
}

func (knowledgeVersionRepository) Get(db *gorm.DB, baseID, id int64) (*models.KnowledgeVersion, error) {
	var version models.KnowledgeVersion
	err := db.First(&version, "knowledge_base_id = ? AND id = ?", baseID, id).Error
	return &version, err
}

func (knowledgeVersionRepository) GetIndexVersion(db *gorm.DB, id int64) (*models.KnowledgeVersion, error) {
	var version models.KnowledgeVersion
	err := db.First(&version, "id = ?", id).Error
	return &version, err
}

func (knowledgeVersionRepository) FindReadyByIDs(db *gorm.DB, ids []int64) ([]models.KnowledgeVersion, error) {
	var versions []models.KnowledgeVersion
	if len(ids) == 0 {
		return versions, nil
	}
	err := db.Where("id IN ? AND status = ?", ids, enums.KnowledgeVersionStatusReady).Find(&versions).Error
	return versions, err
}

func (knowledgeVersionRepository) NextNumber(db *gorm.DB, baseID int64) (int, error) {
	var latest int
	err := db.Model(&models.KnowledgeVersion{}).Where("knowledge_base_id = ?", baseID).
		Select("COALESCE(MAX(version), 0)").Scan(&latest).Error
	return latest + 1, err
}

func (knowledgeVersionRepository) Create(db *gorm.DB, version *models.KnowledgeVersion) error {
	return db.Create(version).Error
}

func (knowledgeVersionRepository) SetPending(db *gorm.DB, baseID, versionID int64) error {
	return db.Model(&models.KnowledgeBase{}).Where("id = ?", baseID).
		UpdateColumn("pending_version_id", versionID).Error
}

func (knowledgeVersionRepository) Activate(db *gorm.DB, baseID int64, v *models.KnowledgeVersion, actor string, now time.Time) error {
	if err := db.Model(v).UpdateColumns(map[string]any{"activated_at": now, "activated_by": actor}).Error; err != nil {
		return err
	}
	return db.Model(&models.KnowledgeBase{}).Where("id = ?", baseID).UpdateColumns(map[string]any{
		"versioned": true, "published_version_id": v.ID, "pending_version_id": 0,
	}).Error
}

func readyKnowledgeBuild(db *gorm.DB, now time.Time) *gorm.DB {
	return db.Model(&models.KnowledgeVersion{}).Where("status = ? AND (lease_until IS NULL OR lease_until <= ?)", enums.KnowledgeVersionStatusBuilding, now)
}

func (knowledgeVersionRepository) NextBuild(db *gorm.DB, now time.Time) (models.KnowledgeVersion, error) {
	var v models.KnowledgeVersion
	result := readyKnowledgeBuild(db, now).Omit("settings").Order("id").Limit(1).Find(&v)
	if result.Error == nil && result.RowsAffected == 0 {
		return v, gorm.ErrRecordNotFound
	}
	return v, result.Error
}

func (knowledgeVersionRepository) Claim(db *gorm.DB, id int64, token string, now, until time.Time) (bool, error) {
	result := readyKnowledgeBuild(db, now).Where("id = ?", id).
		UpdateColumns(map[string]any{"lease_token": token, "lease_until": until})
	return result.RowsAffected == 1, result.Error
}

func (knowledgeVersionRepository) Finish(db *gorm.DB, id int64, token string, status enums.KnowledgeVersionStatus) (bool, error) {
	result := db.Model(&models.KnowledgeVersion{}).
		Where("id = ? AND status = ? AND lease_token = ?", id, enums.KnowledgeVersionStatusBuilding, token).
		UpdateColumns(map[string]any{"status": status, "lease_until": nil, "lease_token": ""})
	return result.RowsAffected == 1, result.Error
}

func (knowledgeVersionRepository) ReadContent(db *gorm.DB, namespace int64) ([]models.KnowledgeDirectory, []models.KnowledgeDocument, []models.KnowledgeFAQ, error) {
	var directories []models.KnowledgeDirectory
	var documents []models.KnowledgeDocument
	var faqs []models.KnowledgeFAQ
	scope := func(tx *gorm.DB) *gorm.DB {
		return tx.Where("knowledge_base_id = ? AND status = ?", namespace, enums.StatusOk).Order("id")
	}
	for _, records := range []any{&directories, &documents, &faqs} {
		if err := db.Scopes(scope).Find(records).Error; err != nil {
			return nil, nil, nil, err
		}
	}
	return directories, documents, faqs, nil
}

func (knowledgeVersionRepository) CreateContent(db *gorm.DB, documents []models.KnowledgeDocument, faqs []models.KnowledgeFAQ) error {
	if len(documents) > 0 {
		if err := db.CreateInBatches(&documents, 10).Error; err != nil {
			return err
		}
	}
	if len(faqs) > 0 {
		return db.CreateInBatches(&faqs, 20).Error
	}
	return nil
}

func (knowledgeVersionRepository) IndexItems(db *gorm.DB, namespace int64) (docs, faqs []int64, err error) {
	err = db.Model(&models.KnowledgeDocument{}).Where("knowledge_base_id = ?", namespace).Order("id").Pluck("id", &docs).Error
	if err == nil {
		err = db.Model(&models.KnowledgeFAQ{}).Where("knowledge_base_id = ?", namespace).Order("id").Pluck("id", &faqs).Error
	}
	return
}

func (knowledgeVersionRepository) DeleteHistory(db *gorm.DB, baseID int64) ([]int64, error) {
	var ids []int64
	if err := db.Model(&models.KnowledgeVersion{}).Where("knowledge_base_id = ?", baseID).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	for _, id := range ids {
		for _, record := range []any{&models.KnowledgeDirectory{}, &models.KnowledgeDocument{}, &models.KnowledgeFAQ{}} {
			if err := db.Delete(record, "knowledge_base_id = ?", -id).Error; err != nil {
				return nil, err
			}
		}
		if err := KnowledgeChunkRepository.DeleteByKnowledgeBaseID(db, -id); err != nil {
			return nil, err
		}
	}
	return ids, db.Delete(&models.KnowledgeVersion{}, "knowledge_base_id = ?", baseID).Error
}
