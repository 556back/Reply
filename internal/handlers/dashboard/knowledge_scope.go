package dashboard

import (
	"reply/internal/models"
	"reply/internal/pkg/httpx"
	"reply/internal/repositories"
	"reply/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func dashboardOrganizationID(ctx *gin.Context) int64 {
	return services.AuthService.GetAuthPrincipal(ctx).DataOrganizationID()
}

func knowledgeBaseDB(ctx *gin.Context) *gorm.DB {
	return repositories.ForOrganization(sqls.DB(), dashboardOrganizationID(ctx))
}

func knowledgeBaseIDs(ctx *gin.Context) *gorm.DB {
	return knowledgeBaseDB(ctx).Model(&models.KnowledgeBase{}).Select("id")
}

func requireKnowledgeBase(ctx *gin.Context, ids ...int64) bool {
	return requireKnowledgeRecords(ctx, knowledgeBaseDB(ctx), &models.KnowledgeBase{}, ids, "error.e0283")
}

func requireKnowledgeContent(ctx *gin.Context, model any, ids ...int64) bool {
	db := sqls.DB().Where("knowledge_base_id IN (?)", knowledgeBaseIDs(ctx))
	return requireKnowledgeRecords(ctx, db, model, ids, "error.e0025")
}

func requireKnowledgeRecords(ctx *gin.Context, db *gorm.DB, model any, ids []int64, missingMessage string) bool {
	unique := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		unique[id] = struct{}{}
	}
	if len(unique) == 0 {
		return true
	}
	var count int64
	if err := db.Model(model).Where("id IN ?", ids).Count(&count).Error; err != nil {
		httpx.WriteJSON(ctx, err)
		return false
	}
	if count != int64(len(unique)) {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, missingMessage))
		return false
	}
	return true
}
