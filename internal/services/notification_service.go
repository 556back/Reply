package services

import (
	"strings"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var NotificationService = newNotificationService()

func newNotificationService() *notificationService {
	return &notificationService{}
}

type notificationService struct {
	organizationID int64
}

func (s *notificationService) ForOrganization(organizationID int64) *notificationService {
	return &notificationService{organizationID: organizationID}
}

func (s *notificationService) scopedDB() *gorm.DB {
	return repositories.ForOrganization(sqls.DB(), s.organizationID)
}

func (s *notificationService) Create(req request.CreateNotificationRequest) (*models.Notification, error) {
	if req.RecipientUserID <= 0 {
		return nil, errorsx.InvalidParamI18n("error.e0212")
	}
	now := time.Now()
	item := &models.Notification{
		OrganizationID:   s.organizationID,
		RecipientUserID:  req.RecipientUserID,
		Title:            strings.TrimSpace(req.Title),
		Content:          strings.TrimSpace(req.Content),
		NotificationType: strings.TrimSpace(req.NotificationType),
		BizType:          strings.TrimSpace(req.BizType),
		BizID:            req.BizID,
		ActionURL:        strings.TrimSpace(req.ActionURL),
		Status:           enums.StatusOk,
		CreatedAt:        now,
	}
	if err := repositories.NotificationRepository.Create(sqls.DB(), item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *notificationService) CreateAndPush(req request.CreateNotificationRequest) (*models.Notification, error) {
	item, err := s.Create(req)
	if err != nil {
		return nil, err
	}
	WsService.publishOrganizationNotification(item.OrganizationID, item.RecipientUserID, response.NotificationResponse{
		ID:               item.ID,
		RecipientUserID:  item.RecipientUserID,
		Title:            item.Title,
		Content:          item.Content,
		NotificationType: item.NotificationType,
		BizType:          item.BizType,
		BizID:            item.BizID,
		ActionURL:        item.ActionURL,
		ReadAt:           utils.FormatTimePtr(item.ReadAt),
		CreatedAt:        utils.FormatTime(item.CreatedAt),
	})
	return item, nil
}

func (s *notificationService) FindPageByCnd(cnd *sqls.Cnd) ([]models.Notification, *sqls.Paging) {
	return repositories.NotificationRepository.FindPageByCnd(s.scopedDB(), cnd)
}

func (s *notificationService) CountUnread(userID int64) int64 {
	if userID <= 0 {
		return 0
	}
	return repositories.NotificationRepository.Count(s.scopedDB(), sqls.NewCnd().
		Eq("recipient_user_id", userID).
		Eq("status", enums.StatusOk).
		Where("read_at IS NULL"))
}

func (s *notificationService) MarkRead(id int64, userID int64) error {
	if id <= 0 {
		return errorsx.InvalidParamI18n("error.e0337")
	}
	item := repositories.NotificationRepository.Get(s.scopedDB(), id)
	if item == nil || item.RecipientUserID != userID {
		return errorsx.InvalidParamI18n("error.e0337")
	}
	if item.ReadAt != nil {
		return nil
	}
	now := time.Now()
	return repositories.NotificationRepository.Updates(s.scopedDB(), id, map[string]any{
		"read_at": now,
	})
}

func (s *notificationService) MarkAllRead(userID int64) error {
	if userID <= 0 {
		return errorsx.InvalidParamI18n("error.e0212")
	}
	return repositories.NotificationRepository.MarkAllRead(s.scopedDB(), userID, time.Now())
}
