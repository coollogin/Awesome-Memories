package backup

import (
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/database"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openBackupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	addr, err := database.GetSqliteAddress(filepath.Join(t.TempDir(), "backup-test.db"))
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(addr.String()), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.MigrateDatabase(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}
