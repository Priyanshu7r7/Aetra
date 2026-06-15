package models

import "time"

// ArchiveItem represents an item in the soft-deleted archive bin.
type ArchiveItem struct {
	ID          uint       `json:"id"`
	Type        string     `json:"type"` // "Lead" or "Deal"
	Name        string     `json:"name"`
	ParentID    *uint      `json:"parent_id,omitempty"` // For deals, points to LeadID
	DeletedAt   time.Time  `json:"deleted_at"`
}
