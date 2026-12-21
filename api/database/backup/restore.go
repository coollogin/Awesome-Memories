package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
	"gorm.io/gorm"
)

type RestoreCoordinator interface {
	EnterMaintenance(ctx context.Context) error
	LeaveMaintenance()
	PauseScanner() bool
	DiscardQueuedJobs()
	ResumeScanner()
	RefreshRuntime(db *gorm.DB) error
}

type RestoreSummary struct {
	Tables       int      `json:"tables"`
	Rows         int64    `json:"rows"`
	SafetyBackup string   `json:"safetyBackup"`
	Warnings     []string `json:"warnings,omitempty"`
}

const maxInsertBatchSize = 400

func (s *Service) StoreUpload(r io.Reader, limit int64) (string, int64, error) {
	if err := ensureBackupDir(s.backupDir); err != nil {
		return "", 0, err
	}

	tmp, err := os.CreateTemp(s.backupDir, ".upload-*.ambackup")
	if err != nil {
		return "", 0, fmt.Errorf("create upload temp file: %w", err)
	}
	path := tmp.Name()
	remove := true
	defer func() {
		if remove {
			tmp.Close()
			os.Remove(path)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return "", 0, err
	}

	reader := r
	if limit >= 0 {
		reader = io.LimitReader(r, limit+1)
	}
	size, err := io.Copy(tmp, reader)
	if err != nil {
		return "", 0, fmt.Errorf("store upload: %w", err)
	}
	if limit >= 0 && size > limit {
		return "", 0, ErrUploadTooLarge
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, err
	}
	if err := tmp.Close(); err != nil {
		return "", 0, err
	}
	remove = false
	return path, size, nil
}

func (s *Service) Restore(ctx context.Context, archivePath string, actor *models.User, coordinator RestoreCoordinator) (*RestoreSummary, error) {
	if coordinator == nil {
		return nil, fmt.Errorf("%w: restore coordinator is not configured", ErrRestoreFailed)
	}
	if s.db == nil {
		return nil, fmt.Errorf("%w: database is not configured", ErrRestoreFailed)
	}

	schema, err := CanonicalSchema(s.db)
	if err != nil {
		s.recordAudit(ctx, actor, auditActionRestore, "failure", map[string]any{
			"formatVersion": ArchiveFormatVersion,
			"errorCategory": "internal_error",
		}, true)
		return nil, err
	}
	driver := databaseDriverName(s.db)

	fail := func(cause error, recorded bool) (*RestoreSummary, error) {
		if !recorded {
			s.recordAudit(ctx, actor, auditActionRestore, "failure", map[string]any{
				"formatVersion": ArchiveFormatVersion,
				"errorCategory": safeErrorCategory(cause, "restore_failed"),
			}, true)
		}
		return nil, cause
	}

	info, err := ValidateArchive(ctx, archivePath, driver, schema)
	if err != nil {
		return fail(err, false)
	}

	if !tryLockOperation() {
		return fail(ErrBusy, false)
	}
	defer unlockOperation()

	maintenanceEntered := false
	scannerPaused := false
	defer func() {
		if scannerPaused {
			coordinator.ResumeScanner()
		}
		if maintenanceEntered {
			coordinator.LeaveMaintenance()
		}
	}()

	if err := coordinator.EnterMaintenance(ctx); err != nil {
		return fail(fmt.Errorf("enter maintenance: %w", err), false)
	}
	maintenanceEntered = true

	if !coordinator.PauseScanner() {
		return fail(ErrScannerActive, false)
	}
	scannerPaused = true

	if err := ensureBackupDir(s.backupDir); err != nil {
		return fail(fmt.Errorf("%w: %v", ErrSafetyBackup, err), false)
	}
	safetyName := "pre-restore-" + s.now().UTC().Format("20060102-150405") + ".ambackup"
	safetyPath := filepath.Join(s.backupDir, safetyName)
	if err := s.createSafetyBackup(ctx, safetyPath); err != nil {
		os.Remove(safetyPath)
		return fail(fmt.Errorf("%w: %v", ErrSafetyBackup, err), false)
	}

	if err := s.replaceDatabase(ctx, archivePath, driver, schema); err != nil {
		return fail(err, false)
	}

	coordinator.DiscardQueuedJobs()

	var warnings []string
	if err := coordinator.RefreshRuntime(s.db); err != nil {
		log.Warn(ctx, "failed to refresh runtime state after database restore", "error", err)
		warnings = append(warnings, "runtime_refresh_failed")
	}

	s.recordAudit(ctx, actor, auditActionRestore, "success", map[string]any{
		"formatVersion": ArchiveFormatVersion,
		"tables":        len(schema.Tables),
		"rows":          info.TotalRows,
		"sizeBytes":     info.ArchiveSize,
	}, false)

	return &RestoreSummary{
		Tables:       len(schema.Tables),
		Rows:         info.TotalRows,
		SafetyBackup: filepath.Base(safetyPath),
		Warnings:     warnings,
	}, nil
}

func (s *Service) createSafetyBackup(ctx context.Context, safetyPath string) error {
	if s.hooks.safetyBackup != nil {
		_, err := s.hooks.safetyBackup(ctx, safetyPath)
		return err
	}
	_, err := s.exportToFile(ctx, safetyPath, true)
	return err
}

func (s *Service) replaceDatabase(ctx context.Context, archivePath, driver string, schema Schema) error {
	deleteStatements, err := deleteAllSQL(driver, schema)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRestoreFailed, err)
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, statement := range deleteStatements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("%w: delete rows: %v", ErrRestoreFailed, err)
			}
		}

		var currentTable *TableSchema
		var pendingRows [][]any

		flush := func() error {
			if currentTable == nil || len(pendingRows) == 0 {
				return nil
			}
			statement, err := insertBatchSQL(driver, *currentTable, len(pendingRows))
			if err != nil {
				return fmt.Errorf("%w: %v", ErrRestoreFailed, err)
			}
			args := make([]any, 0, len(pendingRows)*len(currentTable.Columns))
			for _, row := range pendingRows {
				args = append(args, row...)
			}
			if err := tx.Exec(statement, args...).Error; err != nil {
				return fmt.Errorf("%w: insert rows into %s: %v", ErrRestoreFailed, currentTable.Name, err)
			}
			pendingRows = pendingRows[:0]
			return nil
		}

		_, walkErr := walkArchive(ctx, archivePath, driver, schema, func(table TableSchema, _ int64, values []any) error {
			if currentTable == nil || currentTable.Name != table.Name {
				if err := flush(); err != nil {
					return err
				}
				tableCopy := table
				currentTable = &tableCopy
			}
			pendingRows = append(pendingRows, values)
			batchSize := maxInsertBatchSize / len(table.Columns)
			if batchSize < 1 {
				batchSize = 1
			}
			if len(pendingRows) >= batchSize {
				return flush()
			}
			return nil
		})
		if walkErr != nil {
			if errors.Is(walkErr, ErrRestoreFailed) {
				return walkErr
			}
			return fmt.Errorf("%w: %v", ErrRestoreFailed, walkErr)
		}
		if err := flush(); err != nil {
			return err
		}

		if driver == databaseDriverPostgres {
			for _, table := range schema.Tables {
				resetSQL, err := sequenceResetSQL(driver, table)
				if err != nil {
					return fmt.Errorf("%w: %v", ErrRestoreFailed, err)
				}
				if resetSQL == "" {
					continue
				}
				if err := tx.Exec(resetSQL).Error; err != nil {
					return fmt.Errorf("%w: reset sequence for %s: %v", ErrRestoreFailed, table.Name, err)
				}
			}
		}

		if s.hooks.beforeCommit != nil {
			if err := s.hooks.beforeCommit(tx); err != nil {
				return fmt.Errorf("%w: %v", ErrRestoreFailed, err)
			}
		}
		return nil
	})
	if txErr != nil {
		if errors.Is(txErr, ErrRestoreFailed) {
			return txErr
		}
		return fmt.Errorf("%w: %v", ErrRestoreFailed, txErr)
	}
	return nil
}
