package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"time"
	"unicode"

	"reply/internal/models"
	"reply/internal/pkg/config"
	"reply/internal/pkg/dto"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/knowledgefile"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

func KnowledgeDocumentUploadLimit() int64 {
	return min(5<<20, config.Current().Storage.MaxUploadSizeBytes())
}

func (s *knowledgeDocumentService) UploadKnowledgeDocument(ctx context.Context, req request.UploadKnowledgeDocumentRequest, operator *dto.AuthPrincipal) (*models.KnowledgeDocument, bool, error) {
	if operator == nil {
		return nil, false, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	if KnowledgeBaseService.Get(req.KnowledgeBaseID) == nil {
		return nil, false, errorsx.InvalidParamI18n("error.e0283")
	}
	if _, err := KnowledgeDirectoryService.RequireUsableDirectory(req.KnowledgeBaseID, req.DirectoryID); err != nil {
		return nil, false, err
	}
	filename := strings.TrimSpace(path.Base(strings.ReplaceAll(req.Filename, "\\", "/")))
	rawExtension := path.Ext(filename)
	extension := strings.ToLower(rawExtension)
	title := strings.TrimSpace(strings.TrimSuffix(filename, rawExtension))
	if title == "" || len([]rune(filename)) > 255 || strings.IndexFunc(filename, unicode.IsControl) >= 0 || req.Reader == nil {
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.file")
	}
	if !knowledgefile.Supports(extension) {
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.format")
	}
	limit := KnowledgeDocumentUploadLimit()
	data, err := io.ReadAll(io.LimitReader(req.Reader, limit+1))
	if err != nil {
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.file")
	}
	if int64(len(data)) > limit {
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.size", limit>>20)
	}
	// Deduplicate identical files of the same format within a knowledge base, including concurrent requests.
	fileHash := sha256.Sum256(data)
	keyHash := sha256.Sum256(fmt.Appendf(nil, "%d:%s:%x", req.KnowledgeBaseID, extension, fileHash))
	key := hex.EncodeToString(keyHash[:])
	findExisting := func() *models.KnowledgeDocument {
		return s.FindOne(sqls.NewCnd().Eq("import_key", key))
	}
	if existing := findExisting(); existing != nil {
		return existing, true, nil
	}

	parseCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	content, err := knowledgefile.Parse(parseCtx, extension, data)
	cancel()
	switch {
	case errors.Is(err, knowledgefile.ErrContentTooLarge):
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.contentSize")
	case errors.Is(err, knowledgefile.ErrEmpty) && extension == ".pdf":
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.pdfEmpty")
	case errors.Is(err, knowledgefile.ErrEmpty):
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.empty")
	case err != nil:
		return nil, false, errorsx.InvalidParamI18n("error.knowledgeUpload.parse")
	}
	item, err := s.prepareNewDocument(request.CreateKnowledgeDocumentRequest{
		KnowledgeBaseID: req.KnowledgeBaseID,
		DirectoryID:     req.DirectoryID,
		Title:           title,
		ContentType:     enums.KnowledgeDocumentContentTypeHTML,
		Content:         content,
	}, operator)
	if err != nil {
		return nil, false, err
	}
	item.SourceName = filename
	item.ImportKey = &key
	if err := repositories.KnowledgeDocumentRepository.CreateImported(sqls.DB(), item); err != nil {
		if existing := findExisting(); existing != nil {
			return existing, true, nil
		}
		slog.Error("failed to save uploaded knowledge document", "knowledge_base_id", req.KnowledgeBaseID, "error", err)
		return nil, false, errorsx.BusinessErrorI18n(2001, "error.knowledgeUpload.save")
	}

	indexCtx, cancelIndex := context.WithTimeout(ctx, 90*time.Second)
	defer cancelIndex()
	return s.indexCreatedDocument(indexCtx, item), false, nil
}
