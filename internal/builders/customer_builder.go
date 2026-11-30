package builders

import (
	"reply/internal/models"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/utils"
	"time"
)

func BuildCustomer(item *models.Customer, company *models.Company) *response.CustomerResponse {
	if item == nil {
		return nil
	}
	var companyID int64
	if company != nil {
		companyID = company.ID
	}
	return &response.CustomerResponse{
		ID:            item.ID,
		Name:          item.Name,
		Gender:        item.Gender,
		CompanyID:     companyID,
		Company:       BuildCompany(company),
		LastActiveAt:  utils.FormatTimePtr(item.LastActiveAt),
		PrimaryMobile: item.PrimaryMobile,
		PrimaryEmail:  item.PrimaryEmail,
		Status:        item.Status,
		Remark:        item.Remark,
		CreatedAt:     item.CreatedAt.Format(time.DateTime),
		UpdatedAt:     item.UpdatedAt.Format(time.DateTime),
	}
}

func BuildCustomerList(list []models.Customer, companies map[int64]*models.Company) []response.CustomerResponse {
	results := make([]response.CustomerResponse, 0, len(list))
	for _, item := range list {
		if customer := BuildCustomer(&item, companies[item.CompanyID]); customer != nil {
			results = append(results, *customer)
		}
	}
	return results
}
