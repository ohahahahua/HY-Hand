package models

import "time"

// KnowledgeRevision is an immutable, bounded collection of source passages.
type KnowledgeRevision struct {
	Revision  string    `gorm:"primaryKey;size:64" json:"revision"`
	Workflow  string    `gorm:"size:48;not null;index" json:"workflow"`
	Sections  JSONRaw   `gorm:"type:jsonb;not null" json:"sections"`
	CreatedAt time.Time `json:"created_at"`
}
