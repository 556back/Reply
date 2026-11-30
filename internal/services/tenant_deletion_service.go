package services

import (
	"context"
	"errors"
	"log/slog"
	"reply/internal/ai/rag"
	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/repositories"
	"time"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func (s *organizationService) DeleteTenant(operator *dto.AuthPrincipal, id int64) error {
	if !IsPlatformAdmin(operator) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	if id <= 0 {
		return errorsx.InvalidParamI18n("error.organization.invalidSelection")
	}
	err := s.deleteTenant(id)
	if err != nil {
		var appError *errorsx.I18nError
		if errors.As(err, &appError) {
			return appError
		}
		slog.Error("Delete tenant failed", "organization_id", id, "error", err)
		return errorsx.BusinessErrorI18n(0, "error.organization.deleteFailed")
	}
	return nil
}

func (s *organizationService) deleteTenant(id int64) error {
	// Freeze access before touching external indexes. If cleanup fails, the
	// catalog entry stays disabled and retains the information needed to retry.
	if err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		tenant, err := repositories.OrganizationRepository.LockManagedTenant(ctx.Tx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errorsx.ForbiddenI18n("error.organization.unavailable")
		}
		if err != nil {
			return err
		}
		if tenant.Code == constants.DefaultTenantCode {
			return errorsx.InvalidParamI18n("error.organization.defaultTenantDelete")
		}
		if _, err := tenantKnowledgeForDeletion(ctx.Tx, id); err != nil {
			return err
		}
		return repositories.OrganizationRepository.Updates(ctx.Tx, id, map[string]any{
			"status": enums.StatusDisabled, "deletion_pending": true,
		})
	}); err != nil {
		return err
	}
	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		_, err := repositories.OrganizationRepository.LockManagedTenant(ctx.Tx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		bases, err := tenantKnowledgeForDeletion(ctx.Tx, id)
		if err != nil {
			return err
		}
		versions, err := repositories.OrganizationRepository.DeleteTenantData(ctx.Tx, id, bases)
		if err != nil {
			return err
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return rag.Index.RemoveTenantIndexes(cleanupCtx, id, versions)
	})
}

func tenantKnowledgeForDeletion(db *gorm.DB, id int64) ([]models.KnowledgeBase, error) {
	bases, err := repositories.OrganizationRepository.LockTenantKnowledgeBases(db, id)
	if err != nil {
		return nil, err
	}
	for _, base := range bases {
		if base.PendingVersionID != 0 {
			return nil, errorsx.InvalidParamI18n("knowledgeVersion.busy")
		}
	}
	return bases, nil
}
