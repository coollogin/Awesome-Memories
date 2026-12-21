package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
)

func TestExportWritesArchiveWithManifestLast(t *testing.T) {
	db := openBackupTestDB(t)
	wantRows := seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)

	dir := t.TempDir()
	svc := NewService(db, dir)
	result, err := svc.Export(context.Background(), admin)
	require.NoError(t, err)
	t.Cleanup(func() { os.Remove(result.Path) })

	require.Equal(t, wantRows, result.Rows)
	require.Equal(t, 25, result.Tables)
	require.Greater(t, result.SizeBytes, int64(0))
	require.Equal(t, dir, filepath.Dir(result.Path))

	f, err := os.Open(result.Path)
	require.NoError(t, err)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	require.NoError(t, err)
	tr := tar.NewReader(gz)

	var names []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		names = append(names, hdr.Name)
	}
	require.Len(t, names, 26)
	require.Equal(t, "tables/users.jsonl", names[0])
	require.Equal(t, "manifest.json", names[len(names)-1])

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.export").Last(&audit).Error)
	require.Equal(t, "success", audit.Result)
	require.Equal(t, "database", audit.TargetType)
	require.NotNil(t, audit.ActorUserID)
	require.Equal(t, admin.ID, *audit.ActorUserID)
}

func TestExportCleansTempFileOnFailureAndRecordsFailureAudit(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)

	dir := t.TempDir()
	svc := NewService(db, dir)
	svc.hooks.exportBeforeTable = func(table string) error { return filepath.ErrBadPattern }

	_, err := svc.Export(context.Background(), admin)
	require.Error(t, err)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	require.Empty(t, entries)
	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.export").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
}

func TestBackupDirFromEnvDefaultsToMediaCache(t *testing.T) {
	cache := t.TempDir()
	utils.ConfigureTestCache(cache)
	t.Cleanup(func() { utils.ConfigureTestCache("") })
	t.Setenv(string(utils.EnvDatabaseBackupPath), "")
	require.Equal(t, filepath.Join(cache, "database-backups"), BackupDirFromEnv())

	explicit := t.TempDir()
	t.Setenv(string(utils.EnvDatabaseBackupPath), explicit)
	require.Equal(t, explicit, BackupDirFromEnv())
}
