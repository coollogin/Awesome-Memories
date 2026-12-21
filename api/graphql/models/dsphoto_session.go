package models

import "time"

type DSPhotoSession struct {
	Model
	UserID     int       `gorm:"not null;index"`
	User       User      `gorm:"constraint:OnDelete:CASCADE"`
	TokenHash  string    `gorm:"size:64;not null;unique"`
	ExpiresAt  time.Time `gorm:"not null;index"`
	RememberMe bool      `gorm:"not null;default:false"`
	LastUsedAt *time.Time
}

func (DSPhotoSession) TableName() string {
	return "dsphoto_sessions"
}
