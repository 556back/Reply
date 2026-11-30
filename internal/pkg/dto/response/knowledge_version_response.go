package response

import (
	"time"

	"reply/internal/pkg/enums"
)

type KnowledgeVersionResponse struct {
	ID          int64                        `json:"id"`
	Version     int                          `json:"version"`
	Status      enums.KnowledgeVersionStatus `json:"status"`
	Note        string                       `json:"note"`
	Documents   int                          `json:"documentCount"`
	FAQs        int                          `json:"faqCount"`
	CreatedAt   time.Time                    `json:"createdAt"`
	CreatedBy   string                       `json:"createdBy"`
	ActivatedAt *time.Time                   `json:"activatedAt"`
	ActivatedBy string                       `json:"activatedBy"`
}
