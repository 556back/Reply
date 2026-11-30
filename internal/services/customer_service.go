package services

import (
	"crypto/md5"
	"encoding/hex"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/common/strs"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var CustomerService = newCustomerService()

func newCustomerService() *customerService {
	return &customerService{}
}

type customerService struct {
	organizationID int64
}

func (s *customerService) ForOrganization(organizationID int64) *customerService {
	return &customerService{organizationID: organizationID}
}

func (s *customerService) scopedDB(db *gorm.DB) *gorm.DB {
	return repositories.ForOrganization(db, s.organizationID)
}

func (s *customerService) Get(id int64) *models.Customer {
	return repositories.CustomerRepository.Get(s.scopedDB(sqls.DB()), id)
}

func (s *customerService) Take(where ...interface{}) *models.Customer {
	return repositories.CustomerRepository.Take(s.scopedDB(sqls.DB()), where...)
}

func (s *customerService) Find(cnd *sqls.Cnd) []models.Customer {
	return repositories.CustomerRepository.Find(s.scopedDB(sqls.DB()), cnd)
}

func (s *customerService) FindOne(cnd *sqls.Cnd) *models.Customer {
	return repositories.CustomerRepository.FindOne(s.scopedDB(sqls.DB()), cnd)
}

func (s *customerService) FindPageByParams(params *params.QueryParams) (list []models.Customer, paging *sqls.Paging) {
	return repositories.CustomerRepository.FindPageByParams(s.scopedDB(sqls.DB()), params)
}

func (s *customerService) FindPageByCnd(cnd *sqls.Cnd) (list []models.Customer, paging *sqls.Paging) {
	return repositories.CustomerRepository.FindPageByCnd(s.scopedDB(sqls.DB()), cnd)
}

// ListCustomers searches customer profiles and their active contact details.
func (s *customerService) ListCustomers(req request.CustomerListRequest) ([]models.Customer, *sqls.Paging) {
	return repositories.CustomerRepository.ListCustomers(sqls.DB(), s.organizationID, req)
}

func (s *customerService) Count(cnd *sqls.Cnd) int64 {
	return repositories.CustomerRepository.Count(s.scopedDB(sqls.DB()), cnd)
}

func (s *customerService) CountByCompanyIDs(companyIDs []int64) map[int64]int64 {
	return repositories.CustomerRepository.CountByCompanyIDs(s.scopedDB(sqls.DB()), companyIDs, int(enums.StatusDeleted))
}

func (s *customerService) EnsureExternalCustomer(ctx *sqls.TxContext, externalUser openidentity.ExternalUser) (int64, error) {
	if ctx == nil || ctx.Tx == nil {
		return 0, errorsx.InvalidParamI18n("error.e0086")
	}
	externalSource := externalUser.ExternalSource
	externalID := strings.TrimSpace(externalUser.ExternalID)
	if strings.TrimSpace(string(externalSource)) == "" || externalID == "" {
		return 0, errorsx.UnauthorizedI18n("error.e0149")
	}
	now := time.Now()
	localUserID, localUserEmail := supportUserProfileFromExternalUser(externalUser)
	channelID := externalUser.IdentityChannelID()
	if identity := repositories.CustomerIdentityRepository.GetBy(ctx.Tx, externalSource, externalID, channelID); identity != nil {
		if repositories.CustomerRepository.Get(s.scopedDB(ctx.Tx), identity.CustomerID) == nil {
			return 0, errorsx.UnauthorizedI18n("error.e0149")
		}
		updates := map[string]any{
			"last_active_at": now,
			"updated_at":     now,
		}
		if localUserID > 0 {
			updates["user_id"] = localUserID
		}
		if localUserEmail != "" {
			updates["primary_email"] = localUserEmail
		}
		if strs.IsNotBlank(externalUser.ExternalName) {
			updates["name"] = externalUser.ExternalName
		}
		if err := repositories.CustomerRepository.Updates(s.scopedDB(ctx.Tx), identity.CustomerID, updates); err != nil {
			return 0, err
		}

		ctx.RegisterCallback(func() {
			if strs.IsNotBlank(externalUser.ExternalName) {
				if err := s.syncConversationCustomerName(sqls.DB(), identity.CustomerID, externalUser.ExternalName, nil, now); err != nil {
					slog.Error("sync conversation customer name failed",
						"customerId", identity.CustomerID,
						"customerName", externalUser.ExternalName,
						"error", err,
					)
				}
			}
		})
		return identity.CustomerID, nil
	}

	customer := &models.Customer{
		OrganizationID: s.organizationID,
		UserID:         localUserID,
		Name:           buildExternalCustomerName(externalUser),
		LastActiveAt:   &now,
		PrimaryEmail:   localUserEmail,
		Status:         enums.StatusOk,
		AuditFields:    utils.BuildAuditFields(nil),
	}
	if err := repositories.CustomerRepository.Create(ctx.Tx, customer); err != nil {
		return 0, err
	}
	identity := &models.CustomerIdentity{
		CustomerID:     customer.ID,
		ExternalSource: externalSource,
		ExternalID:     externalID,
		Status:         enums.StatusOk,
		AuditFields:    utils.BuildAuditFields(nil),
	}
	if channelID > 0 {
		identity.ChannelID = &channelID
	}
	if err := repositories.CustomerIdentityRepository.Create(ctx.Tx, identity); err != nil {
		return 0, err
	}
	return customer.ID, nil
}

func supportUserProfileFromExternalUser(externalUser openidentity.ExternalUser) (int64, string) {
	if externalUser.ExternalSource != enums.ExternalSourceUser {
		return 0, ""
	}
	userID, err := strconv.ParseInt(strings.TrimSpace(externalUser.ExternalID), 10, 64)
	if err != nil || userID <= 0 {
		return 0, ""
	}
	user := UserService.Get(userID)
	if user == nil || user.Status != enums.StatusOk {
		return 0, ""
	}
	email := ""
	if user.Email != nil {
		email = strings.TrimSpace(*user.Email)
	}
	return user.ID, email
}

func buildExternalCustomerName(externalUser openidentity.ExternalUser) string {
	if strs.IsNotBlank(externalUser.ExternalName) {
		return externalUser.ExternalName
	}
	return "访客" + hashUUID(externalUser.ExternalID)
}

func hashUUID(uuid string) string {
	if uuid == "" {
		return "unknown"
	}

	h := md5.Sum([]byte(uuid))
	return hex.EncodeToString(h[:])[:8]
}

func (s *customerService) CreateCustomer(req request.CreateCustomerRequest, operator *dto.AuthPrincipal) (*models.Customer, error) {
	if operator == nil {
		return nil, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errorsx.InvalidParamI18n("error.e0156")
	}

	if req.CompanyID > 0 {
		company := CompanyService.ForOrganization(s.organizationID).Get(req.CompanyID)
		if company == nil {
			return nil, errorsx.InvalidParamI18n("error.e0204")
		}
	}

	item := &models.Customer{
		OrganizationID: s.organizationID,
		Name:           name,
		Gender:         enums.Gender(req.Gender),
		CompanyID:      req.CompanyID,
		PrimaryMobile:  strings.TrimSpace(req.PrimaryMobile),
		PrimaryEmail:   strings.TrimSpace(req.PrimaryEmail),
		Status:         enums.StatusOk,
		Remark:         strings.TrimSpace(req.Remark),
		AuditFields:    utils.BuildAuditFields(operator),
	}

	if err := repositories.CustomerRepository.Create(sqls.DB(), item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *customerService) UpdateCustomer(req request.UpdateCustomerRequest, operator *dto.AuthPrincipal) error {
	if operator == nil {
		return errorsx.UnauthorizedI18n("error.auth.expired")
	}
	item := s.Get(req.ID)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0155")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errorsx.InvalidParamI18n("error.e0156")
	}

	if req.CompanyID > 0 {
		company := CompanyService.ForOrganization(s.organizationID).Get(req.CompanyID)
		if company == nil {
			return errorsx.InvalidParamI18n("error.e0204")
		}
	}

	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		now := time.Now()
		if err := repositories.CustomerRepository.Updates(s.scopedDB(ctx.Tx), req.ID, map[string]any{
			"name":             name,
			"gender":           req.Gender,
			"company_id":       req.CompanyID,
			"primary_mobile":   strings.TrimSpace(req.PrimaryMobile),
			"primary_email":    strings.TrimSpace(req.PrimaryEmail),
			"remark":           strings.TrimSpace(req.Remark),
			"update_user_id":   operator.UserID,
			"update_user_name": operator.Username,
			"updated_at":       now,
		}); err != nil {
			return err
		}
		return s.syncConversationCustomerName(ctx.Tx, req.ID, name, operator, now)
	})
}

func (s *customerService) DeleteCustomer(id int64, operator dto.AuthPrincipal) error {
	item := s.Get(id)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0155")
	}
	return repositories.CustomerRepository.Updates(s.scopedDB(sqls.DB()), id, map[string]any{
		"status":           enums.StatusDeleted,
		"update_user_id":   operator.UserID,
		"update_user_name": operator.Username,
		"updated_at":       time.Now(),
	})
}

func (s *customerService) syncConversationCustomerName(db *gorm.DB, customerID int64, name string, operator *dto.AuthPrincipal, now time.Time) error {
	if customerID <= 0 {
		return nil
	}
	updates := map[string]any{
		"customer_name": name,
		"updated_at":    now,
	}
	if operator != nil {
		updates["update_user_id"] = operator.UserID
		updates["update_user_name"] = operator.Username
	}
	return repositories.ConversationRepository.UpdatesByCustomerID(repositories.ForOrganization(db, s.organizationID), customerID, updates)
}

func (s *customerService) UpdateStatus(id int64, status int, operator *dto.AuthPrincipal) error {
	if operator == nil {
		return errorsx.UnauthorizedI18n("error.auth.expired")
	}
	item := s.Get(id)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0155")
	}
	if status != int(enums.StatusOk) && status != int(enums.StatusDisabled) {
		return errorsx.InvalidParamI18n("error.e0254")
	}
	return repositories.CustomerRepository.Updates(s.scopedDB(sqls.DB()), id, map[string]any{
		"status":           status,
		"update_user_id":   operator.UserID,
		"update_user_name": operator.Username,
		"updated_at":       time.Now(),
	})
}

// SaveCustomerProfile 单事务保存客户主信息与联系方式全量（新建或更新）。
func (s *customerService) SaveCustomerProfile(req request.SaveCustomerProfileRequest, operator *dto.AuthPrincipal) (*models.Customer, error) {
	if operator == nil {
		return nil, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errorsx.InvalidParamI18n("error.e0156")
	}
	if req.CompanyID > 0 {
		if CompanyService.ForOrganization(s.organizationID).Get(req.CompanyID) == nil {
			return nil, errorsx.InvalidParamI18n("error.e0204")
		}
	}
	createMode := req.ID == nil || *req.ID <= 0

	var out *models.Customer
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		var customerID int64
		if createMode {
			c := &models.Customer{
				OrganizationID: s.organizationID,
				Name:           name,
				Gender:         enums.Gender(req.Gender),
				CompanyID:      req.CompanyID,
				PrimaryMobile:  "",
				PrimaryEmail:   "",
				Status:         enums.StatusOk,
				Remark:         strings.TrimSpace(req.Remark),
				AuditFields:    utils.BuildAuditFields(operator),
			}
			if err := repositories.CustomerRepository.Create(ctx.Tx, c); err != nil {
				return err
			}
			customerID = c.ID
			out = c
		} else {
			customerID = *req.ID
			cur := repositories.CustomerRepository.Get(s.scopedDB(ctx.Tx), customerID)
			if cur == nil {
				return errorsx.InvalidParamI18n("error.e0155")
			}
			now := time.Now()
			if err := repositories.CustomerRepository.Updates(s.scopedDB(ctx.Tx), customerID, map[string]any{
				"name":             name,
				"gender":           req.Gender,
				"company_id":       req.CompanyID,
				"remark":           strings.TrimSpace(req.Remark),
				"update_user_id":   operator.UserID,
				"update_user_name": operator.Username,
				"updated_at":       now,
			}); err != nil {
				return err
			}
			if err := s.syncConversationCustomerName(ctx.Tx, customerID, name, operator, now); err != nil {
				return err
			}
			out = repositories.CustomerRepository.Get(s.scopedDB(ctx.Tx), customerID)
		}
		return CustomerContactService.ForOrganization(s.organizationID).ReplaceAllForCustomerInTx(ctx, customerID, req.Contacts, operator)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
