package repositories

import (
	"reply/internal/models"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ConversationReadStateRepository = newConversationReadStateRepository()

func newConversationReadStateRepository() *conversationReadStateRepository {
	return &conversationReadStateRepository{}
}

type conversationReadStateRepository struct {
}

func (r *conversationReadStateRepository) Get(db *gorm.DB, id int64) *models.ConversationReadState {
	ret := &models.ConversationReadState{}
	if err := db.First(ret, "id = ?", id).Error; err != nil {
		return nil
	}
	return ret
}

func (r *conversationReadStateRepository) Take(db *gorm.DB, where ...interface{}) *models.ConversationReadState {
	ret := &models.ConversationReadState{}
	if err := db.Take(ret, where...).Error; err != nil {
		return nil
	}
	return ret
}

func (r *conversationReadStateRepository) Find(db *gorm.DB, cnd *sqls.Cnd) (list []models.ConversationReadState) {
	cnd.Find(db, &list)
	return
}

func (r *conversationReadStateRepository) FindOne(db *gorm.DB, cnd *sqls.Cnd) *models.ConversationReadState {
	ret := &models.ConversationReadState{}
	if err := cnd.FindOne(db, &ret); err != nil {
		return nil
	}
	return ret
}

func (r *conversationReadStateRepository) FindPageByParams(db *gorm.DB, params *params.QueryParams) (list []models.ConversationReadState, paging *sqls.Paging) {
	return r.FindPageByCnd(db, &params.Cnd)
}

func (r *conversationReadStateRepository) FindPageByCnd(db *gorm.DB, cnd *sqls.Cnd) (list []models.ConversationReadState, paging *sqls.Paging) {
	cnd.Find(db, &list)
	count := cnd.Count(db, &models.ConversationReadState{})

	paging = &sqls.Paging{
		Page:  cnd.Paging.Page,
		Limit: cnd.Paging.Limit,
		Total: count,
	}
	return
}

func (r *conversationReadStateRepository) Count(db *gorm.DB, cnd *sqls.Cnd) int64 {
	return cnd.Count(db, &models.ConversationReadState{})
}

func (r *conversationReadStateRepository) Create(db *gorm.DB, t *models.ConversationReadState) (err error) {
	err = db.Create(t).Error
	return
}

// Advance serializes cursor creation and updates on the unique reader key.
func (r *conversationReadStateRepository) Advance(db *gorm.DB, item *models.ConversationReadState) error {
	newer := func(column string, value any) clause.Assignment {
		return clause.Assignment{
			Column: clause.Column{Name: column},
			Value:  gorm.Expr("IF(last_read_message_id < ?, ?, "+column+")", item.LastReadMessageID, value),
		}
	}
	return db.Clauses(clause.OnConflict{DoUpdates: clause.Set{
		newer("last_read_at", item.LastReadAt),
		newer("updated_at", item.UpdatedAt),
		newer("update_user_id", item.UpdateUserID),
		newer("update_user_name", item.UpdateUserName),
		// MySQL evaluates assignments in order. Advance the cursor last.
		newer("last_read_message_id", item.LastReadMessageID),
	}}).Create(item).Error
}

func (r *conversationReadStateRepository) Update(db *gorm.DB, t *models.ConversationReadState) (err error) {
	err = db.Save(t).Error
	return
}

func (r *conversationReadStateRepository) Updates(db *gorm.DB, id int64, columns map[string]any) (err error) {
	err = db.Model(&models.ConversationReadState{}).Where("id = ?", id).Updates(columns).Error
	return
}

func (r *conversationReadStateRepository) UpdateColumn(db *gorm.DB, id int64, name string, value any) (err error) {
	err = db.Model(&models.ConversationReadState{}).Where("id = ?", id).UpdateColumn(name, value).Error
	return
}

func (r *conversationReadStateRepository) Delete(db *gorm.DB, id int64) {
	db.Delete(&models.ConversationReadState{}, "id = ?", id)
}
