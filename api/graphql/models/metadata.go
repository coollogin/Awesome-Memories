package models

import "time"

type MetadataSyncStatus string

const (
	MetadataSyncNotImported    MetadataSyncStatus = "not_imported"
	MetadataSyncInSync         MetadataSyncStatus = "in_sync"
	MetadataSyncDBAhead        MetadataSyncStatus = "db_ahead"
	MetadataSyncExternalChange MetadataSyncStatus = "external_change"
	MetadataSyncConflict       MetadataSyncStatus = "conflict"
	MetadataSyncWriteFailed    MetadataSyncStatus = "write_failed"
)

type MetadataSourceKind string

const (
	MetadataSourceEmbeddedXMP  MetadataSourceKind = "embedded_xmp"
	MetadataSourceEmbeddedIPTC MetadataSourceKind = "embedded_iptc"
	MetadataSourceEmbeddedEXIF MetadataSourceKind = "embedded_exif"
	MetadataSourceSidecarXMP   MetadataSourceKind = "sidecar_xmp"
)

type MediaMetadata struct {
	Model
	MediaID                 int                `gorm:"not null;uniqueIndex"`
	Media                   Media              `gorm:"constraint:OnDelete:CASCADE;"`
	Revision                int                `gorm:"not null;default:1"`
	SyncStatus              MetadataSyncStatus `gorm:"not null;size:32;default:'not_imported'"`
	TagsInitialized         bool               `gorm:"not null;default:false"`
	DescriptionsInitialized bool               `gorm:"not null;default:false"`
	MediaFingerprint        string             `gorm:"not null;size:64;default:''"`
	SidecarFingerprint      string             `gorm:"not null;size:64;default:''"`
	LastImportedAt          *time.Time
	LastCheckedAt           *time.Time
	LastWrittenAt           *time.Time
}

func (MediaMetadata) TableName() string {
	return "media_metadata"
}

type MediaMetadataTag struct {
	Model
	MediaID          int    `gorm:"not null;index;uniqueIndex:idx_md_tag_pos,priority:1"`
	Media            Media  `gorm:"constraint:OnDelete:CASCADE;"`
	Value            string `gorm:"not null;type:text"`
	Position         int    `gorm:"not null;uniqueIndex:idx_md_tag_pos,priority:2"`
	Origin           string `gorm:"not null;size:128"`
	SourceModifiedAt *time.Time
	ObservedAt       time.Time `gorm:"not null"`
	UpdatedByUserID  *int      `gorm:"index"`
}

func (MediaMetadataTag) TableName() string {
	return "media_metadata_tags"
}

type MediaMetadataDescription struct {
	Model
	MediaID          int    `gorm:"not null;index;uniqueIndex:idx_md_desc_lang,priority:1"`
	Media            Media  `gorm:"constraint:OnDelete:CASCADE;"`
	Lang             string `gorm:"not null;size:64;uniqueIndex:idx_md_desc_lang,priority:2"`
	Text             string `gorm:"not null;type:text"`
	Position         int    `gorm:"not null"`
	Origin           string `gorm:"not null;size:128"`
	SourceModifiedAt *time.Time
	ObservedAt       time.Time `gorm:"not null"`
	UpdatedByUserID  *int      `gorm:"index"`
}

func (MediaMetadataDescription) TableName() string {
	return "media_metadata_descriptions"
}

type MediaMetadataSource struct {
	Model
	MediaID      int                `gorm:"not null;index;uniqueIndex:idx_md_source_kind,priority:1"`
	Media        Media              `gorm:"constraint:OnDelete:CASCADE;"`
	Source       MetadataSourceKind `gorm:"not null;size:32;uniqueIndex:idx_md_source_kind,priority:2"`
	Present      bool               `gorm:"not null;default:false"`
	Fingerprint  string             `gorm:"not null;size:64"`
	Snapshot     string             `gorm:"not null;type:text"`
	MetadataDate *time.Time
	ObservedAt   time.Time `gorm:"not null"`
}

func (MediaMetadataSource) TableName() string {
	return "media_metadata_sources"
}

type MediaMetadataConflict struct {
	Model
	MediaID          int    `gorm:"not null;index"`
	Media            Media  `gorm:"constraint:OnDelete:CASCADE;"`
	Field            string `gorm:"not null;size:32"`
	Lang             string `gorm:"not null;size:64;default:''"`
	Reason           string `gorm:"not null;size:64"`
	ResolutionRule   string `gorm:"not null;size:64;default:''"`
	Candidates       string `gorm:"not null;type:text"`
	Resolved         bool   `gorm:"not null;default:false"`
	ResolvedByUserID *int   `gorm:"index"`
	ResolvedAt       *time.Time
}

func (MediaMetadataConflict) TableName() string {
	return "media_metadata_conflicts"
}

type MediaMetadataWriteback struct {
	Model
	MediaID           int    `gorm:"not null;index"`
	UserID            *int   `gorm:"index"`
	Status            string `gorm:"not null;size:32"`
	Revision          int    `gorm:"not null"`
	Fingerprint       string `gorm:"not null;size:64"`
	OverwriteExternal bool   `gorm:"not null;default:false"`
	Targets           string `gorm:"type:text"`
	BackupDir         string `gorm:"type:text"`
	ManifestPath      string `gorm:"type:text"`
	Error             string `gorm:"type:text"`
	RollbackError     string `gorm:"type:text"`
	StartedAt         time.Time
	FinishedAt        *time.Time
}

func (MediaMetadataWriteback) TableName() string {
	return "media_metadata_writebacks"
}
