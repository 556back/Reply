package services

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"reply/internal/ai/rag"
	"reply/internal/models"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/utils"
	"reply/internal/repositories"

	"github.com/google/uuid"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var KnowledgeVersionService knowledgeVersionService

type knowledgeVersionService struct {
	building atomic.Bool
}

func (s *knowledgeVersionService) List(baseID int64, paging *sqls.Paging) ([]models.KnowledgeVersion, error) {
	if KnowledgeBaseService.Get(baseID) == nil {
		return nil, errorsx.InvalidParamI18n("error.e0283")
	}
	versions, total, err := repositories.KnowledgeVersionRepository.List(sqls.DB(), baseID, paging.Page, paging.Limit)
	paging.Total = total
	return versions, err
}

func (s *knowledgeVersionService) Publish(req request.PublishKnowledgeVersionRequest, operator *dto.AuthPrincipal) (*models.KnowledgeVersion, error) {
	if operator == nil {
		return nil, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	note := strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(note) > 500 {
		return nil, errorsx.InvalidParamI18n("knowledgeVersion.noteTooLong")
	}

	var version models.KnowledgeVersion
	err := sqls.WithTransaction(func(tx *sqls.TxContext) error {
		base, err := lockKnowledgeBaseForVersion(tx.Tx, req.ID, req.PublishedVersionID)
		if err != nil {
			return err
		}
		directories, documents, faqs, err := repositories.KnowledgeVersionRepository.ReadContent(tx.Tx, base.ID)
		if err != nil {
			return err
		}
		settings, err := json.Marshal(base)
		if err != nil {
			return err
		}
		number, err := repositories.KnowledgeVersionRepository.NextNumber(tx.Tx, base.ID)
		if err != nil {
			return err
		}
		version = models.KnowledgeVersion{
			KnowledgeBaseID: base.ID, Version: number, Status: enums.KnowledgeVersionStatusBuilding,
			Note: note, Settings: string(settings), DocumentCount: len(documents), FAQCount: len(faqs),
			AuditFields: utils.BuildAuditFields(operator),
		}
		if err := repositories.KnowledgeVersionRepository.Create(tx.Tx, &version); err != nil {
			return err
		}
		if err := copyKnowledgeVersionContent(tx.Tx, -version.ID, directories, documents, faqs); err != nil {
			return err
		}
		return repositories.KnowledgeVersionRepository.SetPending(tx.Tx, base.ID, version.ID)
	})
	return &version, err
}

func copyKnowledgeVersionContent(db *gorm.DB, namespace int64, directories []models.KnowledgeDirectory, documents []models.KnowledgeDocument, faqs []models.KnowledgeFAQ) error {
	directoryIDs := make(map[int64]int64, len(directories))
	for i := range directories {
		item := &directories[i]
		sourceID, parentID := item.ID, item.ParentID
		item.ID, item.ParentID, item.KnowledgeBaseID = 0, 0, namespace
		if err := repositories.KnowledgeDirectoryRepository.Create(db, item); err != nil {
			return err
		}
		directoryIDs[sourceID] = item.ID
		item.ParentID = parentID
	}
	for _, item := range directories {
		if parentID := directoryIDs[item.ParentID]; parentID > 0 {
			if err := repositories.KnowledgeDirectoryRepository.UpdateColumn(db, item.ID, "parent_id", parentID); err != nil {
				return err
			}
		}
	}
	for i := range documents {
		item := &documents[i]
		item.ID, item.KnowledgeBaseID, item.DirectoryID = 0, namespace, directoryIDs[item.DirectoryID]
		item.ImportKey = nil
		item.IndexStatus, item.IndexedAt, item.IndexError = enums.KnowledgeDocumentIndexStatusPending, nil, ""
	}
	for i := range faqs {
		item := &faqs[i]
		item.ID, item.KnowledgeBaseID, item.DirectoryID = 0, namespace, directoryIDs[item.DirectoryID]
		item.IndexStatus, item.IndexedAt, item.IndexError = enums.KnowledgeDocumentIndexStatusPending, nil, ""
	}
	return repositories.KnowledgeVersionRepository.CreateContent(db, documents, faqs)
}

func (s *knowledgeVersionService) Rollback(req request.RollbackKnowledgeVersionRequest, operator *dto.AuthPrincipal) error {
	if operator == nil {
		return errorsx.UnauthorizedI18n("error.auth.expired")
	}
	return sqls.WithTransaction(func(tx *sqls.TxContext) error {
		base, err := lockKnowledgeBaseForVersion(tx.Tx, req.ID, req.PublishedVersionID)
		if err != nil {
			return err
		}
		version, err := repositories.KnowledgeVersionRepository.Get(tx.Tx, base.ID, req.VersionID)
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && version.Status != enums.KnowledgeVersionStatusReady) {
			return errorsx.InvalidParamI18n("knowledgeVersion.unavailable")
		}
		if err != nil {
			return err
		}
		if base.PublishedVersionID == version.ID {
			return nil
		}
		return repositories.KnowledgeVersionRepository.Activate(tx.Tx, base.ID, version, operator.Username, time.Now())
	})
}

func lockKnowledgeBaseForVersion(db *gorm.DB, id, expectedVersionID int64) (*models.KnowledgeBase, error) {
	base, err := repositories.KnowledgeVersionRepository.LockBase(db, id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && base.Status != enums.StatusOk) {
		return nil, errorsx.InvalidParamI18n("error.e0283")
	}
	if err != nil {
		return nil, err
	}
	if base.PendingVersionID != 0 {
		return nil, errorsx.InvalidParamI18n("knowledgeVersion.busy")
	}
	if base.PublishedVersionID != expectedVersionID {
		return nil, errorsx.InvalidParamI18n("knowledgeVersion.changed")
	}
	return base, nil
}

func (s *knowledgeVersionService) DispatchBuild() {
	if !s.building.CompareAndSwap(false, true) {
		return
	}
	defer s.building.Store(false)

	if err := s.runBuild(rag.Index.BuildKnowledgeVersionIndex); err != nil {
		slog.Error("Knowledge version worker failed", "error", err)
	}
}

func (s *knowledgeVersionService) runBuild(build func(context.Context, int64) error) error {
	repo := repositories.KnowledgeVersionRepository
	now := time.Now()
	version, err := repo.NextBuild(sqls.DB(), now)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	token := uuid.NewString()
	claimed, err := repo.Claim(sqls.DB(), version.ID, token, now, now.Add(10*time.Minute))
	if err != nil || !claimed {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	buildErr := build(ctx, version.ID)
	if buildErr == nil {
		buildErr = ctx.Err()
	}
	status := enums.KnowledgeVersionStatusReady
	if buildErr != nil {
		status = enums.KnowledgeVersionStatusFailed
		slog.Error("Knowledge version index build failed", "knowledge_version_id", version.ID, "error", buildErr)
	}

	return sqls.WithTransaction(func(tx *sqls.TxContext) error {
		base, err := repo.LockBase(tx.Tx, version.KnowledgeBaseID)
		if err != nil {
			return err
		}
		if base.PendingVersionID != version.ID {
			return nil
		}
		finished, err := repo.Finish(tx.Tx, version.ID, token, status)
		if err != nil || !finished {
			return err
		}
		if status == enums.KnowledgeVersionStatusFailed {
			return repo.SetPending(tx.Tx, base.ID, 0)
		}
		return repo.Activate(tx.Tx, base.ID, &version, version.CreateUserName, time.Now())
	})
}
