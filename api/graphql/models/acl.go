package models

import "time"

type AlbumACLEntry struct {
	ModelTimestamps
	ID              int    `gorm:"primarykey"`
	AlbumID         int    `gorm:"not null;index;uniqueIndex:idx_album_acl_album_user,priority:1;uniqueIndex:idx_album_acl_album_group,priority:1"`
	Album           Album  `gorm:"constraint:OnDelete:CASCADE;"`
	UserID          *int   `gorm:"index;uniqueIndex:idx_album_acl_album_user,priority:2"`
	User            *User  `gorm:"constraint:OnDelete:CASCADE;"`
	AllowMask       int    `gorm:"not null;default:0"`
	DenyMask        int    `gorm:"not null;default:0"`
	CreatedByUserID *int   `gorm:"index"`
	CreatedByUser   *User  `gorm:"foreignKey:CreatedByUserID;constraint:OnDelete:SET NULL;"`
	UpdatedByUserID *int   `gorm:"index"`
	UpdatedByUser   *User  `gorm:"foreignKey:UpdatedByUserID;constraint:OnDelete:SET NULL;"`
	GroupID         *int   `gorm:"index;uniqueIndex:idx_album_acl_album_group,priority:2"`
	Group           *Group `gorm:"constraint:OnDelete:CASCADE;"`
}

func (AlbumACLEntry) TableName() string {
	return "album_acl_entries"
}

type AuditEvent struct {
	ID            int       `gorm:"primarykey"`
	CreatedAt     time.Time `gorm:"index"`
	ActorUserID   *int      `gorm:"index"`
	ActorUser     *User     `gorm:"foreignKey:ActorUserID;constraint:OnDelete:SET NULL;"`
	ActorUsername string    `gorm:"not null;default:''"`
	Action        string    `gorm:"not null;index"`
	TargetType    string    `gorm:"not null"`
	TargetID      *int      `gorm:"index"`
	Result        string    `gorm:"not null;default:'success'"`
	Details       string    `gorm:"type:text"`
}

func (AuditEvent) TableName() string {
	return "audit_events"
}
