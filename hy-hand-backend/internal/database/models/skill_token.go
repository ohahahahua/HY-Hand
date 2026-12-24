package models

import "time"

type SkillToken struct {
	ID        string     `gorm:"primaryKey;size:36" json:"id"`
	UserID    string     `gorm:"not null;index" json:"-"`
	Name      string     `gorm:"size:80;not null" json:"name"`
	Digest    string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}
