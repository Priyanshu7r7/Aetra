package models

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductArchetype represents the hierarchical rule definitions for HS Codes (Chapters 01-99).
// It dictates what documents and UI schemas are required for any product globally.
type ProductArchetype struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	ParentID           *uint          `gorm:"index" json:"parent_id"`                                // Points to parent HS Chapter for inheritance
	HsCodePrefix       string         `gorm:"uniqueIndex:idx_hs_country" json:"hs_code_prefix"`      // e.g., "84" (Machinery), "8471" (Computers)
	DestinationCountry string         `gorm:"uniqueIndex:idx_hs_country" json:"destination_country"` // Empty for global rules, e.g., "US", "AU" for overrides
	CategoryName       string         `json:"category_name"`                                         // e.g., "Nuclear reactors, boilers, machinery"
	RequiredDocuments  datatypes.JSON `gorm:"type:jsonb" json:"required_documents"`                  // JSON Array of required doc types (e.g. ["MSDS", "Battery_Dec"])
	UISchema           datatypes.JSON `gorm:"type:jsonb" json:"ui_schema"`                           // JSON Schema defining the Angular UI inputs needed
	AdvisoryNotes      datatypes.JSON `gorm:"type:jsonb" json:"advisory_notes"`                      // JSON Array of strings
	SpecialWarning     string         `gorm:"type:text" json:"special_warning"`
	ReviewStatus       string         `gorm:"type:varchar(24);default:'approved';index" json:"review_status"`
	SourceAuthority    string         `gorm:"type:varchar(120)" json:"source_authority"`

	Parent   *ProductArchetype  `gorm:"foreignKey:ParentID" json:"parent,omitempty"`
	Children []ProductArchetype `gorm:"foreignKey:ParentID" json:"children,omitempty"`

	gorm.Model `json:"-"`
}
