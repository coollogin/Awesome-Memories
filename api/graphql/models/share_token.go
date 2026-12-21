package models

import (
	"time"
)

type ShareAccess struct {
	Token        *ShareToken
	Owner        *User
	ScopeAlbumID int
}

type ShareToken struct {
	Model
	Value       string `gorm:"not null"`
	OwnerID     int    `gorm:"not null;index"`
	Owner       User   `gorm:"constraint:OnDelete:CASCADE;"`
	Label       *string
	Expire      *time.Time `gorm:"index"`
	Password    *string
	AlbumID     *int         `gorm:"index"`
	Album       *Album       `gorm:"constraint:OnDelete:CASCADE;"`
	MediaID     *int         `gorm:"index"`
	Media       *Media       `gorm:"constraint:OnDelete:CASCADE;"`
	ShareAccess *ShareAccess `gorm:"-"`
}

func (share *ShareToken) Token() string {
	return share.Value
}
