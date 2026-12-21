package database_test

import (
	"testing"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	test_utils.UnitTestRun(m)
}

func TestMigrateDatabaseAddsShareTokenLabel(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.Exec(`
		CREATE TABLE share_tokens (
			id integer PRIMARY KEY,
			value text NOT NULL,
			owner_id integer NOT NULL
		)
	`).Error)
	require.False(t, db.Migrator().HasColumn(&models.ShareToken{}, "label"))

	require.NoError(t, database.MigrateDatabase(db))
	require.True(t, db.Migrator().HasColumn(&models.ShareToken{}, "label"))
	require.False(t, db.Migrator().HasIndex(&models.ShareToken{}, "Label"))
}

func TestMigrateDatabaseAddsMetadataTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:metadata_migration_test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.Exec(`
		CREATE TABLE media (
			id integer PRIMARY KEY,
			title text NOT NULL,
			path text NOT NULL,
			path_hash text NOT NULL,
			album_id integer NOT NULL,
			date_shot datetime NOT NULL,
			type text NOT NULL
		)
	`).Error)

	require.NoError(t, database.MigrateDatabase(db))

	for _, table := range []any{
		&models.MediaMetadata{},
		&models.MediaMetadataTag{},
		&models.MediaMetadataDescription{},
		&models.MediaMetadataSource{},
		&models.MediaMetadataConflict{},
	} {
		require.Truef(t, db.Migrator().HasTable(table), "missing table for %T", table)
	}
	require.True(t, db.Migrator().HasColumn(&models.MediaMetadata{}, "sync_status"))
	require.True(t, db.Migrator().HasColumn(&models.MediaMetadataSource{}, "fingerprint"))
	require.True(t, db.Migrator().HasColumn(&models.MediaMetadataConflict{}, "candidates"))
}

func TestMigrateDatabaseAddsMetadataWritebackTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:metadata_writeback_migration_test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.Exec(`
		CREATE TABLE media (
			id integer PRIMARY KEY,
			title text NOT NULL,
			path text NOT NULL,
			path_hash text NOT NULL,
			album_id integer NOT NULL,
			date_shot datetime NOT NULL,
			type text NOT NULL
		)
	`).Error)

	require.NoError(t, database.MigrateDatabase(db))

	require.True(t, db.Migrator().HasTable(&models.MediaMetadataWriteback{}))
	for _, column := range []string{"status", "fingerprint", "manifest_path", "rollback_error"} {
		require.Truef(t, db.Migrator().HasColumn(&models.MediaMetadataWriteback{}, column), "missing column %s", column)
	}
}
