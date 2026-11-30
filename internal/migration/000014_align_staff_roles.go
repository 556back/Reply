package migration

import (
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm/clause"
)

func init() {
	register(14, "align staff roles and permissions", func() error {
		return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
			for _, spec := range constants.Roles {
				role := repositories.RoleRepository.GetByCode(ctx.Tx, spec.Code)
				if role == nil || !role.IsSystem {
					continue
				}
				columns := map[string]any{"sort_no": spec.SortNo}
				if spec.Code == constants.RoleCodeSuperAdmin {
					columns["status"] = enums.StatusOk
				}
				if err := repositories.RoleRepository.Updates(ctx.Tx, role.ID, columns); err != nil {
					return err
				}

				level := constants.RoleLevel([]string{spec.Code})
				var excluded []string
				for _, permission := range constants.Permissions {
					if !constants.PermissionAllowedAtLevel(level, permission.Code) {
						excluded = append(excluded, permission.Code)
					}
				}
				if len(excluded) > 0 {
					permissions := ctx.Tx.Model(&models.Permission{}).Select("id").Where("code IN ?", excluded)
					if err := ctx.Tx.Where("role_id = ? AND permission_id IN (?)", role.ID, permissions).
						Delete(&models.RolePermission{}).Error; err != nil {
						return err
					}
				}

				for _, permission := range constants.RolePermissions[spec.Code] {
					added := spec.Code == constants.RoleCodeCsTeamLeader &&
						(permission.Code == constants.PermissionConversationAssign.Code || permission.Code == constants.PermissionConversationTransfer.Code)
					added = added || (spec.Code == constants.RoleCodeAdmin &&
						(permission.GroupName == "knowledgeBase" || permission.GroupName == "knowledgeDocument" || permission.GroupName == "knowledgeFAQ"))
					if !added {
						continue
					}
					item := repositories.PermissionRepository.FindOne(ctx.Tx, sqls.NewCnd().Eq("code", permission.Code))
					if item == nil {
						continue
					}
					grant := models.RolePermission{RoleID: role.ID, PermissionID: item.ID, AuditFields: utils.BuildAuditFields(nil)}
					if err := ctx.Tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&grant).Error; err != nil {
						return err
					}
				}
			}
			return ctx.Tx.Model(&models.Role{}).Where("is_system = ? AND sort_no <= ?", false, len(constants.Roles)).
				Update("sort_no", len(constants.Roles)+1).Error
		})
	})
}
