package services

import (
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
)

var ConversationTagService = newConversationTagService()

func newConversationTagService() *conversationTagService {
	return &conversationTagService{}
}

type conversationTagService struct {
}

func (s *conversationTagService) Get(id int64) *models.ConversationTag {
	return repositories.ConversationTagRepository.Get(sqls.DB(), id)
}

func (s *conversationTagService) Take(where ...interface{}) *models.ConversationTag {
	return repositories.ConversationTagRepository.Take(sqls.DB(), where...)
}

func (s *conversationTagService) Find(cnd *sqls.Cnd) []models.ConversationTag {
	return repositories.ConversationTagRepository.Find(sqls.DB(), cnd)
}

func (s *conversationTagService) FindOne(cnd *sqls.Cnd) *models.ConversationTag {
	return repositories.ConversationTagRepository.FindOne(sqls.DB(), cnd)
}

func (s *conversationTagService) FindPageByParams(params *params.QueryParams) (list []models.ConversationTag, paging *sqls.Paging) {
	return repositories.ConversationTagRepository.FindPageByParams(sqls.DB(), params)
}

func (s *conversationTagService) FindPageByCnd(cnd *sqls.Cnd) (list []models.ConversationTag, paging *sqls.Paging) {
	return repositories.ConversationTagRepository.FindPageByCnd(sqls.DB(), cnd)
}

func (s *conversationTagService) Count(cnd *sqls.Cnd) int64 {
	return repositories.ConversationTagRepository.Count(sqls.DB(), cnd)
}

func (s *conversationTagService) Create(t *models.ConversationTag) error {
	return repositories.ConversationTagRepository.Create(sqls.DB(), t)
}

func (s *conversationTagService) Update(t *models.ConversationTag) error {
	return repositories.ConversationTagRepository.Update(sqls.DB(), t)
}

func (s *conversationTagService) Updates(id int64, columns map[string]interface{}) error {
	return repositories.ConversationTagRepository.Updates(sqls.DB(), id, columns)
}

func (s *conversationTagService) UpdateColumn(id int64, name string, value interface{}) error {
	return repositories.ConversationTagRepository.UpdateColumn(sqls.DB(), id, name, value)
}

func (s *conversationTagService) Delete(id int64) {
	repositories.ConversationTagRepository.Delete(sqls.DB(), id)
}

func (s *conversationTagService) IsExists(conversationID int64, tagID int64) bool {
	return repositories.ConversationTagRepository.FindOne(sqls.DB(), sqls.NewCnd().Where("conversation_id = ? AND tag_id = ?", conversationID, tagID)) != nil
}

func (s *conversationTagService) AddTag(req request.AddConversationTagRequest, operator *dto.AuthPrincipal) error {
	if _, err := ConversationService.RequireStaffConversation(req.ConversationID, operator); err != nil {
		return err
	}
	tag := TagService.ForOrganization(operator.DataOrganizationID()).Get(req.TagID)
	if tag == nil || tag.Status != enums.StatusOk {
		return errorsx.InvalidParamI18n("error.conversation.tagNotFound")
	}
	if s.IsExists(req.ConversationID, req.TagID) {
		return nil
	}
	return repositories.ConversationTagRepository.Create(sqls.DB(), &models.ConversationTag{
		ConversationID: req.ConversationID,
		TagID:          req.TagID,
		AuditFields:    utils.BuildAuditFields(operator),
	})
}

func (s *conversationTagService) RemoveTag(req request.RemoveConversationTagRequest, operator *dto.AuthPrincipal) error {
	if _, err := ConversationService.RequireStaffConversation(req.ConversationID, operator); err != nil {
		return err
	}
	return sqls.DB().Where("conversation_id = ? AND tag_id = ?", req.ConversationID, req.TagID).Delete(&models.ConversationTag{}).Error
}

func (s *conversationTagService) ListStaffTags(organizationID int64, conversationIDs []int64) map[int64][]models.Tag {
	result := make(map[int64][]models.Tag)
	if len(conversationIDs) == 0 {
		return result
	}
	db := repositories.ForOrganizationChild(sqls.DB(), organizationID, &models.Conversation{}, "conversation_id")
	relations := repositories.ConversationTagRepository.Find(db, sqls.NewCnd().In("conversation_id", conversationIDs).Asc("id"))
	if len(relations) == 0 {
		return result
	}
	tagIDs := make([]int64, 0, len(relations))
	for _, relation := range relations {
		tagIDs = append(tagIDs, relation.TagID)
	}
	tags := TagService.ForOrganization(organizationID).Find(sqls.NewCnd().In("id", normalizeInt64IDs(tagIDs)))
	byID := make(map[int64]models.Tag, len(tags))
	for _, tag := range tags {
		byID[tag.ID] = tag
	}
	for _, relation := range relations {
		if tag, ok := byID[relation.TagID]; ok {
			result[relation.ConversationID] = append(result[relation.ConversationID], tag)
		}
	}
	return result
}
