package request

type PublishKnowledgeVersionRequest struct {
	ID                 int64  `json:"id"`
	PublishedVersionID int64  `json:"publishedVersionId"`
	Note               string `json:"note"`
}

type RollbackKnowledgeVersionRequest struct {
	ID                 int64 `json:"id"`
	PublishedVersionID int64 `json:"publishedVersionId"`
	VersionID          int64 `json:"versionId"`
}
