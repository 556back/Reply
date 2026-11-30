package services

import (
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"
	"strings"
	"time"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var CompanyService = newCompanyService()

func newCompanyService() *companyService {
	return &companyService{}
}

type companyService struct {
	organizationID int64
}

func (s *companyService) ForOrganization(organizationID int64) *companyService {
	return &companyService{organizationID: organizationID}
}

func (s *companyService) scopedDB(db *gorm.DB) *gorm.DB {
	return repositories.ForOrganization(db, s.organizationID)
}

func (s *companyService) Get(id int64) *models.Company {
	if id <= 0 {
		return nil
	}
	return repositories.CompanyRepository.Get(s.scopedDB(sqls.DB()), id)
}

func (s *companyService) Take(where ...interface{}) *models.Company {
	return repositories.CompanyRepository.Take(s.scopedDB(sqls.DB()), where...)
}

func (s *companyService) Find(cnd *sqls.Cnd) []models.Company {
	return repositories.CompanyRepository.Find(s.scopedDB(sqls.DB()), cnd)
}

func (s *companyService) FindByIDs(ids []int64) map[int64]*models.Company {
	if len(ids) == 0 {
		return nil
	}
	companies := s.Find(sqls.NewCnd().In("id", ids))
	byID := make(map[int64]*models.Company, len(companies))
	for i := range companies {
		byID[companies[i].ID] = &companies[i]
	}
	return byID
}

func (s *companyService) FindOne(cnd *sqls.Cnd) *models.Company {
	return repositories.CompanyRepository.FindOne(s.scopedDB(sqls.DB()), cnd)
}

func (s *companyService) FindPageByParams(params *params.QueryParams) (list []models.Company, paging *sqls.Paging) {
	return repositories.CompanyRepository.FindPageByParams(s.scopedDB(sqls.DB()), params)
}

func (s *companyService) FindPageByCnd(cnd *sqls.Cnd) (list []models.Company, paging *sqls.Paging) {
	return repositories.CompanyRepository.FindPageByCnd(s.scopedDB(sqls.DB()), cnd)
}

func (s *companyService) Count(cnd *sqls.Cnd) int64 {
	return repositories.CompanyRepository.Count(s.scopedDB(sqls.DB()), cnd)
}

func (s *companyService) CreateCompany(req request.CreateCompanyRequest, operator *dto.AuthPrincipal) (*models.Company, error) {
	if operator == nil {
		return nil, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errorsx.InvalidParamI18n("error.e0125")
	}

	existing := repositories.CompanyRepository.GetByName(s.scopedDB(sqls.DB()), name)
	if existing != nil && existing.Status != enums.StatusDeleted {
		return nil, errorsx.InvalidParamI18n("error.e0126")
	}

	item := &models.Company{
		OrganizationID: s.organizationID,
		Name:           name,
		Code:           strings.TrimSpace(req.Code),
		Status:         enums.StatusOk,
		Remark:         strings.TrimSpace(req.Remark),
		AuditFields:    utils.BuildAuditFields(operator),
	}
	if err := repositories.CompanyRepository.Create(sqls.DB(), item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *companyService) UpdateCompany(req request.UpdateCompanyRequest, operator *dto.AuthPrincipal) error {
	if operator == nil {
		return errorsx.UnauthorizedI18n("error.auth.expired")
	}
	item := s.Get(req.ID)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0124")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errorsx.InvalidParamI18n("error.e0125")
	}

	existing := repositories.CompanyRepository.GetByName(s.scopedDB(sqls.DB()), name)
	if existing != nil && existing.ID != req.ID {
		return errorsx.InvalidParamI18n("error.e0126")
	}

	now := time.Now()
	if err := repositories.CompanyRepository.Updates(s.scopedDB(sqls.DB()), req.ID, map[string]any{
		"name":             name,
		"code":             strings.TrimSpace(req.Code),
		"remark":           strings.TrimSpace(req.Remark),
		"update_user_id":   operator.UserID,
		"update_user_name": operator.Username,
		"updated_at":       now,
	}); err != nil {
		return err
	}
	return nil
}

func (s *companyService) DeleteCompany(id int64, operator dto.AuthPrincipal) error {
	item := s.Get(id)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0124")
	}

	return repositories.CompanyRepository.Updates(s.scopedDB(sqls.DB()), id, map[string]any{
		"status":           enums.StatusDeleted,
		"update_user_id":   operator.UserID,
		"update_user_name": operator.Username,
		"updated_at":       time.Now(),
	})
}

func (s *companyService) UpdateStatus(id int64, status int, operator *dto.AuthPrincipal) error {
	if operator == nil {
		return errorsx.UnauthorizedI18n("error.auth.expired")
	}
	item := s.Get(id)
	if item == nil {
		return errorsx.InvalidParamI18n("error.e0124")
	}
	if status != int(enums.StatusOk) && status != int(enums.StatusDisabled) {
		return errorsx.InvalidParamI18n("error.e0254")
	}
	now := time.Now()
	return repositories.CompanyRepository.Updates(s.scopedDB(sqls.DB()), id, map[string]any{
		"status":           status,
		"update_user_id":   operator.UserID,
		"update_user_name": operator.Username,
		"updated_at":       now,
	})
}
