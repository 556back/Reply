package repositories

import (
	"reply/internal/models"
	"reply/internal/pkg/enums"

	"reply/internal/pkg/httpx/params"
	"time"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ConversationRepository = newConversationRepository()

func newConversationRepository() *conversationRepository {
	return &conversationRepository{}
}

type conversationRepository struct {
}

func (r *conversationRepository) Get(db *gorm.DB, id int64) *models.Conversation {
	ret := &models.Conversation{}
	if err := db.First(ret, "id = ?", id).Error; err != nil {
		return nil
	}
	return ret
}

func (r *conversationRepository) Take(db *gorm.DB, where ...interface{}) *models.Conversation {
	ret := &models.Conversation{}
	if err := db.Take(ret, where...).Error; err != nil {
		return nil
	}
	return ret
}

func (r *conversationRepository) Find(db *gorm.DB, cnd *sqls.Cnd) (list []models.Conversation) {
	cnd.Find(db, &list)
	return
}

func (r *conversationRepository) FindOne(db *gorm.DB, cnd *sqls.Cnd) *models.Conversation {
	ret := &models.Conversation{}
	if err := cnd.FindOne(db, &ret); err != nil {
		return nil
	}
	return ret
}

func (r *conversationRepository) FindPageByParams(db *gorm.DB, params *params.QueryParams) (list []models.Conversation, paging *sqls.Paging) {
	return r.FindPageByCnd(db, &params.Cnd)
}

func (r *conversationRepository) FindPageByCnd(db *gorm.DB, cnd *sqls.Cnd) (list []models.Conversation, paging *sqls.Paging) {
	cnd.Find(db, &list)
	count := cnd.Count(db, &models.Conversation{})

	paging = &sqls.Paging{
		Page:  cnd.Paging.Page,
		Limit: cnd.Paging.Limit,
		Total: count,
	}
	return
}

func (r *conversationRepository) FindBySql(db *gorm.DB, sqlStr string, paramArr ...interface{}) (list []models.Conversation) {
	db.Raw(sqlStr, paramArr...).Scan(&list)
	return
}

func (r *conversationRepository) CountBySql(db *gorm.DB, sqlStr string, paramArr ...interface{}) (count int64) {
	db.Raw(sqlStr, paramArr...).Count(&count)
	return
}

func (r *conversationRepository) Count(db *gorm.DB, cnd *sqls.Cnd) int64 {
	return cnd.Count(db, &models.Conversation{})
}

func (r *conversationRepository) CountByAIAgentID(db *gorm.DB, aiAgentID int64) int64 {
	query := db.Model(&models.Conversation{})
	if aiAgentID > 0 {
		query = query.Where("ai_agent_id = ?", aiAgentID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0
	}
	return count
}

func (r *conversationRepository) CountHandoffByAIAgentID(db *gorm.DB, aiAgentID int64) int64 {
	query := db.Model(&models.Conversation{}).Where("handoff_at IS NOT NULL")
	if aiAgentID > 0 {
		query = query.Where("ai_agent_id = ?", aiAgentID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0
	}
	return count
}

func (r *conversationRepository) Create(db *gorm.DB, t *models.Conversation) (err error) {
	err = db.Create(t).Error
	return
}

func (r *conversationRepository) Update(db *gorm.DB, t *models.Conversation) (err error) {
	err = db.Save(t).Error
	return
}

func (r *conversationRepository) Updates(db *gorm.DB, id int64, columns map[string]interface{}) (err error) {
	err = db.Model(&models.Conversation{}).Where("id = ?", id).Updates(columns).Error
	return
}

func (r *conversationRepository) BeginHandoff(db *gorm.DB, conversation *models.Conversation, columns map[string]any) (bool, error) {
	result := db.Model(&models.Conversation{}).
		Where("id = ? AND channel_id = ? AND customer_id = ? AND service_mode = ?", conversation.ID, conversation.ChannelID, conversation.CustomerID, conversation.ServiceMode).
		Where("status = ? AND current_assignee_id = 0 AND handoff_at IS NULL", enums.IMConversationStatusAIServing).
		Updates(columns)
	return result.RowsAffected == 1, result.Error
}

func (r *conversationRepository) UpdateAfterAIMessage(db *gorm.DB, id int64, customerHandoffReason string, serviceNotice bool, columns map[string]any) (bool, error) {
	query := db.Model(&models.Conversation{}).Where("id = ? AND handoff_reason <> ?", id, customerHandoffReason)
	if serviceNotice {
		query = query.Where("status <> ?", enums.IMConversationStatusClosed)
	} else {
		query = query.Where("current_assignee_id = 0").
			Where("(status = ? OR (status = ? AND handoff_at IS NOT NULL))",
				enums.IMConversationStatusAIServing, enums.IMConversationStatusPending)
	}
	result := query.Updates(columns)
	return result.RowsAffected == 1, result.Error
}

func (r *conversationRepository) UpdateAfterAgentMessage(db *gorm.DB, id, assigneeID int64, columns map[string]any) (bool, error) {
	result := db.Model(&models.Conversation{}).Where("id = ? AND status = ? AND current_assignee_id = ?",
		id, enums.IMConversationStatusActive, assigneeID).Updates(columns)
	return result.RowsAffected == 1, result.Error
}

func (r *conversationRepository) AssignPending(db *gorm.DB, id int64, columns map[string]any) (bool, error) {
	return r.AssignPendingForTeam(db, id, 0, columns)
}

func (r *conversationRepository) AssignPendingForTeam(db *gorm.DB, id, teamID int64, columns map[string]any) (bool, error) {
	query := db.Model(&models.Conversation{}).
		Where("id = ? AND status = ? AND current_assignee_id = 0", id, enums.IMConversationStatusPending)
	if teamID > 0 {
		query = query.Where("current_team_id = ?", teamID)
	}
	result := query.Updates(columns)
	return result.RowsAffected == 1, result.Error
}

func (r *conversationRepository) FindRunnablePending(db *gorm.DB, now time.Time, limit int) ([]models.Conversation, error) {
	var items []models.Conversation
	aged := now.Add(-5 * time.Minute)
	const eligibleSince = "COALESCE(dispatch_next_at, handoff_at, created_at)"
	err := db.Where("status = ? AND current_assignee_id = 0", enums.IMConversationStatusPending).
		Where("(dispatch_next_at IS NULL OR dispatch_next_at <= ?)", now).
		Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN " + eligibleSince + " <= ? THEN 0 ELSE 1 END, CASE WHEN " + eligibleSince + " <= ? THEN 0 ELSE priority END DESC, " + eligibleSince + ", id",
			Vars: []any{aged, aged},
		}}).Limit(limit).Find(&items).Error
	return items, err
}

func (r *conversationRepository) DeferPendingDispatch(db *gorm.DB, id int64, reason string, next time.Time) error {
	return db.Model(&models.Conversation{}).Where("id = ? AND status = ? AND current_assignee_id = 0", id, enums.IMConversationStatusPending).
		UpdateColumns(map[string]any{"dispatch_next_at": next, "dispatch_reason": reason}).Error
}

func (r *conversationRepository) CountActiveForAssignee(db *gorm.DB, userID int64) (int64, error) {
	var count int64
	err := db.Model(&models.Conversation{}).
		Where("status = ? AND current_assignee_id = ?", enums.IMConversationStatusActive, userID).Count(&count).Error
	return count, err
}

func (r *conversationRepository) UpdatesByCustomerID(db *gorm.DB, customerID int64, columns map[string]interface{}) (err error) {
	err = db.Model(&models.Conversation{}).Where("customer_id = ?", customerID).Updates(columns).Error
	return
}

func (r *conversationRepository) UpdateColumn(db *gorm.DB, id int64, name string, value interface{}) (err error) {
	err = db.Model(&models.Conversation{}).Where("id = ?", id).UpdateColumn(name, value).Error
	return
}

func (r *conversationRepository) Delete(db *gorm.DB, id int64) {
	db.Delete(&models.Conversation{}, "id = ?", id)
}
