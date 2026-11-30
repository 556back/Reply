package repositories

import (
	"log/slog"
	"strings"

	"reply/internal/models"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"

	"reply/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var CustomerRepository = newCustomerRepository()

func newCustomerRepository() *customerRepository {
	return &customerRepository{}
}

type customerRepository struct {
}

type CompanyCustomerCount struct {
	CompanyID int64 `gorm:"column:company_id"`
	Count     int64 `gorm:"column:cnt"`
}

func (r *customerRepository) CountByCompanyIDs(db *gorm.DB, companyIDs []int64, excludeStatus int) map[int64]int64 {
	ret := make(map[int64]int64)
	if len(companyIDs) == 0 {
		return ret
	}

	rows := make([]CompanyCustomerCount, 0, len(companyIDs))
	db.Model(&models.Customer{}).
		Select("company_id, count(1) as cnt").
		Where("company_id in ?", companyIDs).
		Where("status <> ?", excludeStatus).
		Group("company_id").
		Scan(&rows)

	for _, row := range rows {
		ret[row.CompanyID] = row.Count
	}
	return ret
}

func (r *customerRepository) Get(db *gorm.DB, id int64) *models.Customer {
	ret := &models.Customer{}
	if err := db.First(ret, "id = ?", id).Error; err != nil {
		return nil
	}
	return ret
}

func (r *customerRepository) Take(db *gorm.DB, where ...interface{}) *models.Customer {
	ret := &models.Customer{}
	if err := db.Take(ret, where...).Error; err != nil {
		return nil
	}
	return ret
}

func (r *customerRepository) Find(db *gorm.DB, cnd *sqls.Cnd) (list []models.Customer) {
	cnd.Find(db, &list)
	return
}

func (r *customerRepository) FindOne(db *gorm.DB, cnd *sqls.Cnd) *models.Customer {
	ret := &models.Customer{}
	if err := cnd.FindOne(db, &ret); err != nil {
		return nil
	}
	return ret
}

func (r *customerRepository) FindPageByParams(db *gorm.DB, params *params.QueryParams) (list []models.Customer, paging *sqls.Paging) {
	return r.FindPageByCnd(db, &params.Cnd)
}

func (r *customerRepository) FindPageByCnd(db *gorm.DB, cnd *sqls.Cnd) (list []models.Customer, paging *sqls.Paging) {
	cnd.Find(db, &list)
	count := cnd.Count(db, &models.Customer{})

	paging = &sqls.Paging{
		Page:  cnd.Paging.Page,
		Limit: cnd.Paging.Limit,
		Total: count,
	}
	return
}

func (r *customerRepository) FindBySql(db *gorm.DB, sqlStr string, paramArr ...interface{}) (list []models.Customer) {
	db.Raw(sqlStr, paramArr...).Scan(&list)
	return
}

func (r *customerRepository) CountBySql(db *gorm.DB, sqlStr string, paramArr ...interface{}) (count int64) {
	db.Raw(sqlStr, paramArr...).Count(&count)
	return
}

func (r *customerRepository) Count(db *gorm.DB, cnd *sqls.Cnd) int64 {
	return cnd.Count(db, &models.Customer{})
}

func (r *customerRepository) Create(db *gorm.DB, t *models.Customer) (err error) {
	err = db.Create(t).Error
	return
}

func (r *customerRepository) Update(db *gorm.DB, t *models.Customer) (err error) {
	err = db.Save(t).Error
	return
}

func (r *customerRepository) Updates(db *gorm.DB, id int64, columns map[string]interface{}) (err error) {
	err = db.Model(&models.Customer{}).Where("id = ?", id).Updates(columns).Error
	return
}

func (r *customerRepository) UpdateColumn(db *gorm.DB, id int64, name string, value interface{}) (err error) {
	err = db.Model(&models.Customer{}).Where("id = ?", id).UpdateColumn(name, value).Error
	return
}

func (r *customerRepository) Delete(db *gorm.DB, id int64) {
	db.Delete(&models.Customer{}, "id = ?", id)
}

func (r *customerRepository) ListCustomers(db *gorm.DB, organizationID int64, req request.CustomerListRequest) (list []models.Customer, paging *sqls.Paging) {
	query := r.customerListQuery(db, organizationID, req)
	if err := query.Session(&gorm.Session{}).Distinct("c.*").Offset(req.Offset()).Order("c.id DESC").Limit(req.GetLimit()).Scan(&list).Error; err != nil {
		slog.Error("customer list scan failed", slog.Any("error", err))
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Distinct("c.id").Count(&total).Error; err != nil {
		slog.Error("customer list count failed", slog.Any("error", err))
	}
	return list, &sqls.Paging{Page: req.GetPage(), Limit: req.GetLimit(), Total: total}
}

func (r *customerRepository) customerListQuery(db *gorm.DB, organizationID int64, req request.CustomerListRequest) *gorm.DB {
	customerTable := db.NamingStrategy.TableName("Customer")
	contactTable := db.NamingStrategy.TableName("CustomerContact")
	companyTable := db.NamingStrategy.TableName("Company")
	query := db.Table(customerTable+" AS c").
		Joins("LEFT JOIN "+contactTable+" AS cc ON cc.customer_id = c.id AND cc.status <> ?", enums.StatusDeleted).
		Joins("LEFT JOIN "+companyTable+" AS co ON co.id = c.company_id AND co.organization_id = c.organization_id").
		Where("c.organization_id = ? AND c.status <> ?", organizationID, enums.StatusDeleted)

	if req.Status != nil {
		query = query.Where("c.status = ?", *req.Status)
	}
	if req.Gender != nil {
		query = query.Where("c.gender = ?", *req.Gender)
	}
	if req.CompanyID != nil && *req.CompanyID > 0 {
		query = query.Where("c.company_id = ?", *req.CompanyID)
	}
	if keyword := strings.TrimSpace(req.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where("(c.name LIKE ? OR c.primary_mobile LIKE ? OR c.primary_email LIKE ? OR cc.contact_value LIKE ? OR co.name LIKE ?)",
			pattern, pattern, pattern, pattern, pattern)
	}
	return query
}
