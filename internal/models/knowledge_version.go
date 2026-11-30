package models

import (
	"time"

	"reply/internal/pkg/enums"
)

// KnowledgeVersion stores a frozen copy of the retrieval configuration and publication metadata.
// Snapshots use the negative version ID as their index and content namespace.
type KnowledgeVersion struct {
	ID              int64                        `gorm:"primaryKey;autoIncrement"`
	KnowledgeBaseID int64                        `gorm:"not null;uniqueIndex:uk_knowledge_version"`
	Version         int                          `gorm:"not null;uniqueIndex:uk_knowledge_version"`
	Status          enums.KnowledgeVersionStatus `gorm:"type:varchar(16);not null;index:idx_knowledge_build"`
	Note            string                       `gorm:"type:varchar(500);not null"`
	Settings        string                       `gorm:"type:text;not null"`
	DocumentCount   int                          `gorm:"not null"`
	FAQCount        int                          `gorm:"not null"`
	LeaseToken      string                       `gorm:"type:varchar(64);not null;default:''"`
	LeaseUntil      *time.Time                   `gorm:"index:idx_knowledge_build"`
	ActivatedAt     *time.Time
	ActivatedBy     string `gorm:"type:varchar(255);not null;default:''"`
	AuditFields
}
