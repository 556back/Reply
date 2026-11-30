package rag

type RetrieveRequest struct {
	OrganizationID   int64
	Draft            bool
	KnowledgeBaseIDs []int64
	Query            string
	TopK             int
	ScoreThreshold   float64
	RerankLimit      int
}

type RetrieveResult struct {
	KnowledgeVersionID int64   `json:"knowledgeVersionId,omitempty"`
	KnowledgeBaseID    int64   `json:"knowledgeBaseId"`
	ChunkID            int64   `json:"chunkId"`
	DocumentID         int64   `json:"documentId"`
	DocumentTitle      string  `json:"documentTitle"`
	FaqID              int64   `json:"faqId"`
	FaqQuestion        string  `json:"faqQuestion"`
	ChunkNo            int     `json:"chunkNo"`
	Title              string  `json:"title"`
	SectionPath        string  `json:"sectionPath"`
	Content            string  `json:"content"`
	Score              float32 `json:"score"`
	ChunkType          string  `json:"chunkType"`
}

type RerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n"`
}

type RerankResponse struct {
	Results []rerankAPIResult `json:"results"`
	Output  struct {
		Results []rerankAPIResult `json:"results"`
	} `json:"output"`
}

type rerankAPIResult struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}

type RerankResult struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevanceScore"`
}
