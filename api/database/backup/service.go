package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/photoview/photoview/api/database/drivers"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
	"gorm.io/gorm"
)

var (
	ErrBusy           = errors.New("database backup operation already in progress")
	ErrScannerActive  = errors.New("scanner jobs are still running")
	ErrInvalidArchive = errors.New("invalid database backup archive")
	ErrUploadTooLarge = errors.New("backup upload exceeds size limit")
	ErrSafetyBackup   = errors.New("failed to create safety backup")
	ErrRestoreFailed  = errors.New("database restore failed")
)

const (
	auditActionExport  = "database.backup.export"
	auditActionRestore = "database.backup.restore"
	auditTargetType    = "database"
)

var operationMu sync.Mutex

type ExportResult struct {
	Path      string
	SizeBytes int64
	Tables    int
	Rows      int64
	CreatedAt time.Time
}

type serviceHooks struct {
	exportBeforeTable func(table string) error
	safetyBackup      func(ctx context.Context, destPath string) (string, error)
	beforeCommit      func(tx *gorm.DB) error
}

type Service struct {
	db        *gorm.DB
	backupDir string
	now       func() time.Time
	hooks     serviceHooks
}

func NewService(db *gorm.DB, backupDir string) *Service {
	return &Service{
		db:        db,
		backupDir: backupDir,
		now:       time.Now,
	}
}

func tryLockOperation() bool {
	return operationMu.TryLock()
}

func unlockOperation() {
	operationMu.Unlock()
}

func databaseDriverName(db *gorm.DB) string {
	if db == nil || db.Dialector == nil {
		return databaseDriverSQLite
	}
	return string(drivers.GetDatabaseDriverType(db))
}

func (s *Service) recordAudit(ctx context.Context, actor *models.User, action, result string, details map[string]any, includeActorID bool) {
	if s.db == nil {
		return
	}
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	encoded, err := json.Marshal(details)
	if err != nil {
		log.Warn(auditCtx, "failed to encode database backup audit details", "error", err)
		return
	}

	event := models.AuditEvent{
		Action:     action,
		TargetType: auditTargetType,
		Result:     result,
		Details:    string(encoded),
	}
	if actor != nil {
		event.ActorUsername = actor.Username
		if includeActorID {
			id := actor.ID
			event.ActorUserID = &id
		}
	}

	if err := s.db.WithContext(auditCtx).Create(&event).Error; err != nil {
		log.Warn(auditCtx, "failed to record database backup audit event", "action", action, "error", err)
	}
}

func errorCategory(err error) string {
	switch {
	case errors.Is(err, ErrBusy):
		return "busy"
	case errors.Is(err, ErrScannerActive):
		return "scanner_active"
	case errors.Is(err, ErrInvalidArchive):
		return "invalid_archive"
	case errors.Is(err, ErrUploadTooLarge):
		return "too_large"
	case errors.Is(err, ErrSafetyBackup):
		return "safety_backup_failed"
	case errors.Is(err, ErrRestoreFailed):
		return "restore_failed"
	default:
		return "internal_error"
	}
}

func safeErrorCategory(err error, fallback string) string {
	if err == nil {
		return ""
	}
	if category := errorCategory(err); category != "internal_error" {
		return category
	}
	if fallback != "" {
		return fallback
	}
	return "internal_error"
}

func formatErrorCategory(err error) string {
	return fmt.Sprintf("%v", errorCategory(err))
}
