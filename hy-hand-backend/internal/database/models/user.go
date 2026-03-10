package models

import (
	"time"
)

// 用户角色常量
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// 用户状态常量
const (
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
)

// User 用户模型
type User struct {
	ID           string     `gorm:"type:varchar(100);primaryKey" json:"id"`
	Username     string     `gorm:"type:varchar(100);uniqueIndex;not null" json:"username"`
	Email        string     `gorm:"type:varchar(255);uniqueIndex" json:"email"`
	PasswordHash string     `gorm:"type:varchar(255);not null" json:"-"`
	Role         string     `gorm:"type:varchar(50);default:'user';not null;index:idx_user_role" json:"role"`
	Avatar       string     `gorm:"type:varchar(500)" json:"avatar"`
	Status       string     `gorm:"type:varchar(50);default:'active';not null;index:idx_user_status" json:"status"`
	LastLoginAt  *time.Time `gorm:"type:timestamp" json:"last_login_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

// IsAdmin 判断是否为管理员
func (u *User) IsAdmin() bool {
	return u.Role == RoleAdmin
}

// IsActive 判断账户是否激活
func (u *User) IsActive() bool {
	return u.Status == UserStatusActive
}
