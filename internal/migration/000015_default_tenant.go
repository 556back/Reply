package migration

import (
	"errors"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func init() {
	register(15, "create a default tenant for existing support staff", func() error {
		return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
			return backfillDefaultTenant(ctx.Tx)
		})
	})
}

func backfillDefaultTenant(db *gorm.DB) error {
	organization := repositories.OrganizationRepository.GetByCode(db, constants.DefaultTenantCode)
	if organization == nil {
		organization = &models.Organization{
			Code:          constants.DefaultTenantCode,
			Name:          "Reply",
			Status:        enums.StatusOk,
			ManagedTenant: true,
			AuditFields:   utils.BuildAuditFields(nil),
		}
		if err := repositories.OrganizationRepository.Create(db, organization); err != nil {
			return err
		}
	} else if !organization.ManagedTenant {
		return errors.New("default business tenant code is already used by an external organization")
	}

	var grants []struct {
		UserID int64
		Code   string
	}
	if err := db.Table("t_user_role AS ur").Select("ur.user_id, r.code").
		Joins("JOIN t_role AS r ON r.id = ur.role_id").
		Joins("JOIN t_user AS u ON u.id = ur.user_id").
		Where("r.status = ? AND r.is_system = ? AND u.user_type = ? AND u.deleted_at IS NULL", enums.StatusOk, true, enums.UserTypeEmployee).
		Where("r.code IN ?", []string{constants.RoleCodeAdmin, constants.RoleCodeCsTeamLeader, constants.RoleCodeCsUser}).
		Scan(&grants).Error; err != nil {
		return err
	}
	rolesByUser := make(map[int64][]string)
	for _, grant := range grants {
		rolesByUser[grant.UserID] = append(rolesByUser[grant.UserID], grant.Code)
	}
	rolesByLevel := map[int]string{
		constants.RoleLevelAdmin:    constants.RoleCodeAdmin,
		constants.RoleLevelTeamLead: constants.RoleCodeCsTeamLeader,
		constants.RoleLevelStaff:    constants.RoleCodeCsUser,
	}
	for userID, roles := range rolesByUser {
		member := models.OrganizationMember{
			OrganizationID: organization.ID,
			UserID:         userID,
			Role:           rolesByLevel[constants.RoleLevel(roles)],
			Status:         enums.StatusOk,
			AuditFields:    utils.BuildAuditFields(nil),
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
			return err
		}
	}
	return nil
}
