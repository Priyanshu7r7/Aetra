package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// User represents a platform user with a specific role in the hierarchy.
// Roles: super_admin, firm_owner, individual, manager, employee, buyer
type User struct {
	ID              uint           `gorm:"primaryKey" json:"id"`
	Role            string         `gorm:"not null" json:"role"`
	Name            string         `gorm:"not null" json:"name"`
	Email           string         `gorm:"unique;not null" json:"email"`
	PasswordHash    string         `gorm:"not null" json:"-"`
	CompanyName     string         `json:"company_name,omitempty"`
	Country         string         `json:"country,omitempty"`
	FirmID          *uint          `json:"firm_id,omitempty"`
	CreatedByID     *uint          `json:"created_by_id,omitempty"`
	ManagerID       *uint          `gorm:"index" json:"manager_id,omitempty"`
	Desk            string         `gorm:"type:varchar(24);not null;default:'general'" json:"desk"`
	PermissionsJSON datatypes.JSON `gorm:"column:permissions_json;type:jsonb;not null;default:'{}'" json:"permissions_json,omitempty"`
	DelegateUserID  *uint          `gorm:"column:delegate_user_id" json:"delegate_user_id,omitempty"`
	OOOUntil        *time.Time     `gorm:"column:ooo_until" json:"ooo_until,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
	Leads           []Lead         `json:"leads,omitempty"`
}
