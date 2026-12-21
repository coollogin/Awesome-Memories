package models

import "time"

type Group struct {
	ModelTimestamps
	ID          int     `gorm:"primarykey"`
	Name        string  `gorm:"not null;size:128;unique"`
	Description *string `gorm:"type:text"`
	Members     []*User `gorm:"-"`
}

func (Group) TableName() string {
	return "groups"
}

type GroupMember struct {
	GroupID   int       `gorm:"primaryKey;autoIncrement:false"`
	Group     Group     `gorm:"foreignKey:GroupID;constraint:OnDelete:CASCADE;"`
	UserID    int       `gorm:"primaryKey;autoIncrement:false;index"`
	User      User      `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;"`
	CreatedAt time.Time `gorm:"not null"`
}

func (GroupMember) TableName() string {
	return "group_members"
}
