package repositories

import (
	"reply/internal/models"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var KnowledgeChunkRepository = newKnowledgeChunkRepository()

func newKnowledgeChunkRepository() *knowledgeChunkRepository {
	return &knowledgeChunkRepository{}
}

type knowledgeChunkRepository struct {
}

func (r *knowledgeChunkRepository) Get(db *gorm.DB, id int64) *models.KnowledgeChunk {
	ret := &models.KnowledgeChunk{}
	if err := db.First(ret, "id = ?", id).Error; err != nil {
		return nil
	}
	return ret
}

func (r *knowledgeChunkRepository) Take(db *gorm.DB, where ...interface{}) *models.KnowledgeChunk {
	ret := &models.KnowledgeChunk{}
	if err := db.Take(ret, where...).Error; err != nil {
		return nil
	}
	return ret
}

func (r *knowledgeChunkRepository) Find(db *gorm.DB, cnd *sqls.Cnd) (list []models.KnowledgeChunk) {
	cnd.Find(db, &list)
	return
}

func (r *knowledgeChunkRepository) FindOne(db *gorm.DB, cnd *sqls.Cnd) *models.KnowledgeChunk {
	ret := &models.KnowledgeChunk{}
	if err := cnd.FindOne(db, &ret); err != nil {
		return nil
	}
	return ret
}

func (r *knowledgeChunkRepository) FindPageByParams(db *gorm.DB, params *params.QueryParams) (list []models.KnowledgeChunk, paging *sqls.Paging) {
	return r.FindPageByCnd(db, &params.Cnd)
}

func (r *knowledgeChunkRepository) FindPageByCnd(db *gorm.DB, cnd *sqls.Cnd) (list []models.KnowledgeChunk, paging *sqls.Paging) {
	cnd.Find(db, &list)
	count := cnd.Count(db, &models.KnowledgeChunk{})

	paging = &sqls.Paging{
		Page:  cnd.Paging.Page,
		Limit: cnd.Paging.Limit,
		Total: count,
	}
	return
}

func (r *knowledgeChunkRepository) Count(db *gorm.DB, cnd *sqls.Cnd) int64 {
	return cnd.Count(db, &models.KnowledgeChunk{})
}

func (r *knowledgeChunkRepository) Create(db *gorm.DB, t *models.KnowledgeChunk) (err error) {
	err = db.Create(t).Error
	return
}

func (r *knowledgeChunkRepository) BatchCreate(db *gorm.DB, list []models.KnowledgeChunk) (err error) {
	err = db.Create(&list).Error
	return
}

func (r *knowledgeChunkRepository) ReplaceByDocumentID(db *gorm.DB, documentID int64, list []models.KnowledgeChunk) error {
	return r.replaceChunks(db, "document_id", documentID, list)
}

func (r *knowledgeChunkRepository) ReplaceByFaqID(db *gorm.DB, faqID int64, item *models.KnowledgeChunk) error {
	if item == nil {
		return r.replaceChunks(db, "faq_id", faqID, nil)
	}
	return r.replaceChunks(db, "faq_id", faqID, []models.KnowledgeChunk{*item})
}

func (r *knowledgeChunkRepository) replaceChunks(db *gorm.DB, field string, id int64, list []models.KnowledgeChunk) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := r.removeIndexedChunks(tx, field, id); err != nil {
			return err
		}
		if len(list) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(list, 50).Error; err != nil {
			return err
		}
		return r.IndexTerms(tx, list)
	})
}

func (r *knowledgeChunkRepository) Update(db *gorm.DB, t *models.KnowledgeChunk) (err error) {
	err = db.Save(t).Error
	return
}

func (r *knowledgeChunkRepository) Updates(db *gorm.DB, id int64, columns map[string]interface{}) (err error) {
	err = db.Model(&models.KnowledgeChunk{}).Where("id = ?", id).Updates(columns).Error
	return
}

func (r *knowledgeChunkRepository) UpdateColumn(db *gorm.DB, id int64, name string, value interface{}) (err error) {
	err = db.Model(&models.KnowledgeChunk{}).Where("id = ?", id).UpdateColumn(name, value).Error
	return
}

func (r *knowledgeChunkRepository) Delete(db *gorm.DB, id int64) {
	db.Delete(&models.KnowledgeChunk{}, "id = ?", id)
}

func (r *knowledgeChunkRepository) DeleteByDocumentID(db *gorm.DB, documentID int64) error {
	return r.replaceChunks(db, "document_id", documentID, nil)
}

func (r *knowledgeChunkRepository) DeleteByFaqID(db *gorm.DB, faqID int64) error {
	return r.replaceChunks(db, "faq_id", faqID, nil)
}

func (r *knowledgeChunkRepository) DeleteByKnowledgeBaseID(db *gorm.DB, knowledgeBaseID int64) error {
	return r.replaceChunks(db, "knowledge_base_id", knowledgeBaseID, nil)
}

func (r *knowledgeChunkRepository) SearchCandidatesByIDs(db *gorm.DB, ids []int64, vectorIDs []string) ([]models.KnowledgeChunk, error) {
	var chunks []models.KnowledgeChunk
	if len(ids) == 0 && len(vectorIDs) == 0 {
		return nil, nil
	}
	err := db.Where("id IN ? OR vector_id IN ?", ids, vectorIDs).Find(&chunks).Error
	return chunks, err
}

func (r *knowledgeChunkRepository) FindByDocumentID(db *gorm.DB, documentID int64) (list []models.KnowledgeChunk) {
	db.Where("document_id = ?", documentID).Order("chunk_no asc").Find(&list)
	return
}

func (r *knowledgeChunkRepository) FindByFaqID(db *gorm.DB, faqID int64) (list []models.KnowledgeChunk) {
	db.Where("faq_id = ?", faqID).Order("chunk_no asc").Find(&list)
	return
}

func (r *knowledgeChunkRepository) FindByKnowledgeBaseID(db *gorm.DB, knowledgeBaseID int64) (list []models.KnowledgeChunk) {
	db.Where("knowledge_base_id = ?", knowledgeBaseID).Order("id asc").Find(&list)
	return
}

func (r *knowledgeChunkRepository) FindByVectorIDs(db *gorm.DB, vectorIDs []string) (list []models.KnowledgeChunk) {
	if len(vectorIDs) == 0 {
		return nil
	}
	db.Where("vector_id IN ?", vectorIDs).Find(&list)
	return
}

func (r *knowledgeChunkRepository) CountByDocumentID(db *gorm.DB, documentID int64) int64 {
	var count int64
	db.Model(&models.KnowledgeChunk{}).Where("document_id = ?", documentID).Count(&count)
	return count
}

func (r *knowledgeChunkRepository) CountByFaqID(db *gorm.DB, faqID int64) int64 {
	var count int64
	db.Model(&models.KnowledgeChunk{}).Where("faq_id = ?", faqID).Count(&count)
	return count
}

func (r *knowledgeChunkRepository) CountByKnowledgeBaseID(db *gorm.DB, knowledgeBaseID int64) int64 {
	var count int64
	db.Model(&models.KnowledgeChunk{}).Where("knowledge_base_id = ?", knowledgeBaseID).Count(&count)
	return count
}
