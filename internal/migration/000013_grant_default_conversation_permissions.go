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
	register(13, "grant default conversation permissions", func() error {
		return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
			spec := constants.PermissionConversationClaim
			claim := models.Permission{
				Name: spec.Name, Code: spec.Code, Type: spec.Type, GroupName: spec.GroupName,
				Method: spec.Method, APIPath: spec.APIPath, SortNo: spec.SortNo,
				Status: enums.StatusOk, IsBuiltin: true, AuditFields: utils.BuildAuditFields(nil),
			}
			if err := ctx.Tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
				return err
			}
			grants := map[string][]constants.Permission{
				constants.RoleCodeCsUser:       {spec, constants.PermissionConversationSend, constants.PermissionConversationClose, constants.PermissionConversationTransfer},
				constants.RoleCodeAdmin:        {spec},
				constants.RoleCodeSuperAdmin:   {spec},
				constants.RoleCodeCsTeamLeader: {spec},
			}
			for code, specs := range grants {
				role := repositories.RoleRepository.FindOne(ctx.Tx, sqls.NewCnd().Eq("code", code).Eq("is_system", true))
				if role == nil {
					continue
				}
				for _, spec := range specs {
					permission := repositories.PermissionRepository.FindOne(ctx.Tx, sqls.NewCnd().Eq("code", spec.Code))
					if permission == nil {
						continue
					}
					grant := models.RolePermission{RoleID: role.ID, PermissionID: permission.ID, AuditFields: utils.BuildAuditFields(nil)}
					if err := ctx.Tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&grant).Error; err != nil {
						return err
					}
				}
			}
			return nil
		})
	})
}
