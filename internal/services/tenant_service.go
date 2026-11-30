package services

import (
	"errors"
	"regexp"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var tenantCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

type TenantAccess struct {
	Organization models.Organization
	Role         string
}

func (access TenantAccess) BusinessReady() bool {
	return access.Organization.Code == constants.DefaultTenantCode
}

func (access TenantAccess) DataOrganizationID() int64 {
	if access.BusinessReady() {
		return 0
	}
	return access.Organization.ID
}

func (access TenantAccess) PermissionCodes() []string {
	if access.BusinessReady() {
		return constants.TenantPermissionCodes(access.Role)
	}
	return constants.TenantScopedPermissionCodes(access.Role)
}

func (access TenantAccess) CanManageMembers() bool {
	return access.Role == constants.RoleCodeAdmin || access.Role == constants.RoleCodeSuperAdmin
}

func IsPlatformAdmin(operator *dto.AuthPrincipal) bool {
	return operator != nil && operator.UserType == enums.UserTypeEmployee && constants.RoleLevel(operator.Roles) == constants.RoleLevelSuperAdmin
}

func tenantRole(db *gorm.DB, operator *dto.AuthPrincipal, organizationID int64) string {
	if IsPlatformAdmin(operator) {
		return constants.RoleCodeSuperAdmin
	}
	if operator == nil || operator.UserType != enums.UserTypeEmployee || operator.UserID <= 0 {
		return ""
	}
	member := repositories.OrganizationMemberRepository.GetByOrgAndUser(db, organizationID, operator.UserID)
	if member == nil || member.Status != enums.StatusOk || !constants.IsTenantRole(member.Role) {
		return ""
	}
	return member.Role
}

func resolveTenant(db *gorm.DB, operator *dto.AuthPrincipal, organizationID int64) (TenantAccess, error) {
	var organization *models.Organization
	if organizationID == 0 {
		organization = repositories.OrganizationRepository.GetByCode(db, constants.DefaultTenantCode)
	} else {
		organization = repositories.OrganizationRepository.Get(db, organizationID)
	}
	if organization == nil {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.organization.unavailable")
	}
	return tenantAccessForOrganization(db, operator, *organization)
}

func tenantAccessForOrganization(db *gorm.DB, operator *dto.AuthPrincipal, organization models.Organization) (TenantAccess, error) {
	if !organization.ManagedTenant || organization.Status != enums.StatusOk || organization.DeletionPending {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.organization.unavailable")
	}
	role := tenantRole(db, operator, organization.ID)
	if role == "" {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.organization.unavailable")
	}
	return TenantAccess{Organization: organization, Role: role}, nil
}

func (s *organizationService) ResolveTenant(operator *dto.AuthPrincipal, organizationID int64) (TenantAccess, error) {
	return resolveTenant(sqls.DB(), operator, organizationID)
}

func (s *organizationService) ListTenants(operator *dto.AuthPrincipal) ([]TenantAccess, int64, error) {
	if operator == nil || operator.UserType != enums.UserTypeEmployee {
		return nil, 0, errorsx.ForbiddenI18n("error.e0225")
	}
	db := sqls.DB()
	user := repositories.UserRepository.Get(db, operator.UserID)
	if user == nil {
		return nil, 0, errorsx.ForbiddenI18n("error.e0225")
	}
	result := accessibleTenants(db, operator)
	var currentID int64
	for _, access := range result {
		if access.Organization.ID == user.ActiveOrgID {
			return result, user.ActiveOrgID, nil
		}
		if access.BusinessReady() {
			currentID = access.Organization.ID
		}
	}
	if currentID == 0 && len(result) != 0 {
		currentID = result[0].Organization.ID
	}
	return result, currentID, nil
}

func accessibleTenants(db *gorm.DB, operator *dto.AuthPrincipal) []TenantAccess {
	result := make([]TenantAccess, 0)
	if operator.UserType != enums.UserTypeEmployee {
		return result
	}
	cnd := sqls.NewCnd().Eq("managed_tenant", true).Eq("status", enums.StatusOk).Eq("deletion_pending", false).Asc("id")
	if IsPlatformAdmin(operator) {
		for _, organization := range repositories.OrganizationRepository.Find(db, cnd) {
			result = append(result, TenantAccess{Organization: organization, Role: constants.RoleCodeSuperAdmin})
		}
	} else {
		members := repositories.OrganizationMemberRepository.Find(db, sqls.NewCnd().Eq("user_id", operator.UserID).Eq("status", enums.StatusOk))
		roles := make(map[int64]string, len(members))
		ids := make([]int64, 0, len(members))
		for _, member := range members {
			if constants.IsTenantRole(member.Role) {
				ids = append(ids, member.OrganizationID)
				roles[member.OrganizationID] = member.Role
			}
		}
		if len(ids) != 0 {
			for _, organization := range repositories.OrganizationRepository.Find(db, cnd.In("id", ids)) {
				result = append(result, TenantAccess{Organization: organization, Role: roles[organization.ID]})
			}
		}
	}
	return result
}

func loginTenantID(db *gorm.DB, operator *dto.AuthPrincipal, selection string) (int64, error) {
	var nameMatch, codeMatch int64
	for _, access := range accessibleTenants(db, operator) {
		org := access.Organization
		if strings.EqualFold(org.Code, selection) {
			codeMatch = org.ID
		}
		if strings.EqualFold(org.Name, selection) {
			if nameMatch != 0 {
				nameMatch = -1
			} else {
				nameMatch = org.ID
			}
		}
	}
	if codeMatch > 0 {
		return codeMatch, nil
	}
	if nameMatch > 0 {
		return nameMatch, nil
	}
	if nameMatch < 0 {
		return 0, errorsx.InvalidParamI18n("error.organization.ambiguousName")
	}
	return 0, errorsx.ForbiddenI18n("error.organization.unavailable")
}

func (s *organizationService) ListManagedTenants(operator *dto.AuthPrincipal, cnd *sqls.Cnd) ([]models.Organization, *sqls.Paging, error) {
	if !IsPlatformAdmin(operator) {
		return nil, nil, errorsx.ForbiddenI18n("error.e0225")
	}
	items, page := repositories.OrganizationRepository.FindPageByCnd(sqls.DB(), cnd.Eq("managed_tenant", true).Asc("id"))
	return items, page, nil
}

func (s *organizationService) RememberTenant(operator *dto.AuthPrincipal, organizationID int64) (TenantAccess, error) {
	if organizationID <= 0 {
		return TenantAccess{}, errorsx.InvalidParamI18n("error.organization.invalidSelection")
	}
	var access TenantAccess
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		var err error
		access, err = lockTenantAccess(ctx.Tx, operator, organizationID)
		if err != nil {
			return err
		}
		if err := repositories.UserRepository.UpdateColumn(ctx.Tx, operator.UserID, "active_org_id", organizationID); err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		return nil
	})
	return access, err
}

func lockTenantAccess(db *gorm.DB, operator *dto.AuthPrincipal, organizationID int64) (TenantAccess, error) {
	if organizationID == 0 {
		defaultTenant := repositories.OrganizationRepository.GetByCode(db, constants.DefaultTenantCode)
		if defaultTenant == nil {
			return TenantAccess{}, errorsx.ForbiddenI18n("error.organization.unavailable")
		}
		organizationID = defaultTenant.ID
	}
	organization, err := repositories.OrganizationRepository.LockManagedTenant(db, organizationID)
	if err != nil {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.organization.unavailable")
	}
	return tenantAccessForOrganization(db.Clauses(clause.Locking{Strength: "UPDATE"}), operator, organization)
}

func (s *organizationService) CreateTenant(operator *dto.AuthPrincipal, req request.CreateTenantRequest) (TenantAccess, error) {
	if !IsPlatformAdmin(operator) {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.e0225")
	}
	code := strings.ToLower(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	if code == constants.DefaultTenantCode || !tenantCodePattern.MatchString(code) || !validTenantName(name) {
		return TenantAccess{}, errorsx.InvalidParamI18n("error.organization.invalidTenant")
	}
	organization := models.Organization{Code: code, Name: name, ManagedTenant: true, Status: enums.StatusOk, AuditFields: utils.BuildAuditFields(operator)}
	result := sqls.DB().Clauses(clause.OnConflict{DoNothing: true}).Create(&organization)
	if result.Error != nil {
		return TenantAccess{}, errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
	}
	if result.RowsAffected == 0 || organization.ID == 0 {
		return TenantAccess{}, errorsx.InvalidParamI18n("error.organization.codeInUse")
	}
	return TenantAccess{Organization: organization, Role: constants.RoleCodeSuperAdmin}, nil
}

func (s *organizationService) UpdateTenant(operator *dto.AuthPrincipal, req request.UpdateTenantRequest) error {
	if !IsPlatformAdmin(operator) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	name := strings.TrimSpace(req.Name)
	if !validTenantName(name) || req.Status == nil || (*req.Status != enums.StatusOk && *req.Status != enums.StatusDisabled) {
		return errorsx.InvalidParamI18n("error.organization.invalidTenant")
	}
	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		organization, err := repositories.OrganizationRepository.LockManagedTenant(ctx.Tx, req.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) || organization.DeletionPending {
			return errorsx.ForbiddenI18n("error.organization.unavailable")
		}
		if err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		if organization.Code == constants.DefaultTenantCode && *req.Status != enums.StatusOk {
			return errorsx.InvalidParamI18n("error.organization.defaultTenantRequired")
		}
		if err := repositories.OrganizationRepository.Updates(ctx.Tx, organization.ID, map[string]any{
			"name": name, "status": *req.Status, "updated_at": time.Now(), "update_user_id": operator.UserID, "update_user_name": operator.Username,
		}); err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		return nil
	})
}

func validTenantName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 200
}

func requireTenantAdministrator(db *gorm.DB, operator *dto.AuthPrincipal, organizationID int64) (TenantAccess, error) {
	access, err := resolveTenant(db, operator, organizationID)
	if err != nil {
		return TenantAccess{}, err
	}
	if !access.CanManageMembers() {
		return TenantAccess{}, errorsx.ForbiddenI18n("error.e0225")
	}
	return access, nil
}

func (s *organizationService) ListTenantMembers(operator *dto.AuthPrincipal, organizationID int64, cnd *sqls.Cnd) ([]response.TenantMemberResponse, *sqls.Paging, error) {
	db := sqls.DB()
	access, err := requireTenantAdministrator(db, operator, organizationID)
	if err != nil {
		return nil, nil, err
	}
	members, paging := repositories.OrganizationMemberRepository.FindPageByCnd(db, cnd.
		Eq("organization_id", access.Organization.ID).Eq("status", enums.StatusOk).Asc("id"))
	return tenantMemberResponses(db, members, false), paging, nil
}

func (s *organizationService) TenantMemberOptions(operator *dto.AuthPrincipal) ([]response.TenantMemberResponse, error) {
	if operator == nil {
		return nil, errorsx.ForbiddenI18n("error.e0225")
	}
	db := sqls.DB()
	access, err := requireTenantAdministrator(db, operator, operator.OrganizationID)
	if err != nil {
		return nil, err
	}
	members := repositories.OrganizationMemberRepository.Find(db, sqls.NewCnd().
		Eq("organization_id", access.Organization.ID).Eq("status", enums.StatusOk).Asc("id"))
	return tenantMemberResponses(db, members, true), nil
}

func tenantMemberResponses(db *gorm.DB, members []models.OrganizationMember, enabledUsersOnly bool) []response.TenantMemberResponse {
	result := make([]response.TenantMemberResponse, 0, len(members))
	if len(members) == 0 {
		return result
	}
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.UserID)
	}
	users := repositories.UserRepository.Find(db, sqls.NewCnd().In("id", ids))
	profiles := make(map[int64]models.User, len(users))
	for _, user := range users {
		profiles[user.ID] = user
	}
	for _, member := range members {
		user := profiles[member.UserID]
		if enabledUsersOnly && (user.ID == 0 || user.Status != enums.StatusOk || user.DeletedAt != nil || user.UserType != enums.UserTypeEmployee) {
			continue
		}
		result = append(result, response.TenantMemberResponse{UserID: member.UserID, Username: user.Username, Nickname: user.Nickname, Role: member.Role})
	}
	return result
}

func (s *organizationService) SaveTenantMember(operator *dto.AuthPrincipal, organizationID int64, req request.SaveTenantMemberRequest) error {
	username := strings.TrimSpace(req.Username)
	if username == "" || !constants.IsTenantRole(req.Role) {
		return errorsx.InvalidParamI18n("error.organization.invalidMember")
	}
	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		access, err := lockTenantAccess(ctx.Tx, operator, organizationID)
		if err != nil {
			return err
		}
		if !access.CanManageMembers() {
			return errorsx.ForbiddenI18n("error.e0225")
		}
		user := repositories.UserRepository.GetByUsername(ctx.Tx, username)
		if user == nil || user.UserType != enums.UserTypeEmployee || user.Status != enums.StatusOk || user.DeletedAt != nil {
			return errorsx.InvalidParamI18n("error.organization.employeeUnavailable")
		}
		previous := repositories.OrganizationMemberRepository.GetByOrgAndUser(ctx.Tx, access.Organization.ID, user.ID)
		member := models.OrganizationMember{
			OrganizationID: access.Organization.ID, UserID: user.ID, Role: req.Role, Status: enums.StatusOk,
			AuditFields: utils.BuildAuditFields(operator),
		}
		if err := repositories.OrganizationMemberRepository.UpsertTenantMember(ctx.Tx, &member); err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		if previous != nil && previous.Status == enums.StatusDisabled {
			if err := repositories.RestoreTenantMemberSupportAccess(ctx.Tx, access.DataOrganizationID(), user.ID); err != nil {
				return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
			}
		}
		return nil
	})
}

func (s *organizationService) RemoveTenantMember(operator *dto.AuthPrincipal, organizationID, userID int64) error {
	if userID <= 0 {
		return errorsx.InvalidParamI18n("error.organization.invalidMember")
	}
	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		access, err := lockTenantAccess(ctx.Tx, operator, organizationID)
		if err != nil {
			return err
		}
		if !access.CanManageMembers() {
			return errorsx.ForbiddenI18n("error.e0225")
		}
		member := repositories.OrganizationMemberRepository.GetByOrgAndUser(ctx.Tx, access.Organization.ID, userID)
		if member == nil || member.Status != enums.StatusOk {
			return nil
		}
		if err := repositories.OrganizationMemberRepository.Updates(ctx.Tx, member.ID, map[string]any{
			"status": enums.StatusDisabled, "updated_at": time.Now(),
			"update_user_id": operator.UserID, "update_user_name": operator.Username,
		}); err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		if err := repositories.DisableTenantMemberSupportAccess(ctx.Tx, access.DataOrganizationID(), userID); err != nil {
			return errorsx.BusinessErrorI18n(0, "error.organization.saveFailed")
		}
		return nil
	})
}

func requireTenantStaff(organizationID, userID int64) error {
	return requireTenantStaffWithDB(sqls.DB(), organizationID, userID)
}

func requireTenantStaffWithDB(db *gorm.DB, organizationID, userID int64) error {
	if organizationID == 0 || userID == 0 {
		return nil
	}
	member := repositories.OrganizationMemberRepository.GetByOrgAndUser(db, organizationID, userID)
	user := repositories.UserRepository.Get(db, userID)
	if member == nil || member.Status != enums.StatusOk || !constants.IsTenantRole(member.Role) ||
		user == nil || user.Status != enums.StatusOk || user.UserType != enums.UserTypeEmployee || user.DeletedAt != nil {
		return errorsx.InvalidParamI18n("error.organization.employeeUnavailable")
	}
	return nil
}
