package backup

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/photoview/photoview/api/utils"
)

func BackupDirFromEnv() string {
	if path := utils.EnvDatabaseBackupPath.GetValue(); path != "" {
		return path
	}
	return filepath.Join(utils.MediaCachePath(), "database-backups")
}

func ensureBackupDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("set backup directory permissions: %w", err)
	}
	return nil
}
