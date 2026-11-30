package enums

type KnowledgeVersionStatus string

const (
	KnowledgeVersionStatusBuilding KnowledgeVersionStatus = "building"
	KnowledgeVersionStatusReady    KnowledgeVersionStatus = "ready"
	KnowledgeVersionStatusFailed   KnowledgeVersionStatus = "failed"
)

var knowledgeVersionStatusLabelMap = map[KnowledgeVersionStatus]string{
	KnowledgeVersionStatusBuilding: "构建中",
	KnowledgeVersionStatusReady:    "已发布",
	KnowledgeVersionStatusFailed:   "构建失败",
}
