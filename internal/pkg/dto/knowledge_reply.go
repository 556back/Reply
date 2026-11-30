package dto

// KnowledgeReplySource is the display metadata for evidence used in a visitor reply.
type KnowledgeReplySource struct {
	Title   string `json:"title"`
	Section string `json:"section,omitempty"`
}

type KnowledgeReplyPayload struct {
	KnowledgeSources []KnowledgeReplySource `json:"knowledgeSources"`
}
