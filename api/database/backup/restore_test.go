package backup

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeRestoreCoordinator struct {
	enterMaintenance func(context.Context) error
	pauseScanner     func() bool
	refreshErr       error
	calls            []string
}

func (f *fakeRestoreCoordinator) EnterMaintenance(ctx context.Context) error {
	f.calls = append(f.calls, "enter")
	if f.enterMaintenance != nil {
		return f.enterMaintenance(ctx)
	}
	return nil
}

func (f *fakeRestoreCoordinator) LeaveMaintenance() {
	f.calls = append(f.calls, "leave")
}

func (f *fakeRestoreCoordinator) PauseScanner() bool {
	f.calls = append(f.calls, "pause")
	if f.pauseScanner != nil {
		return f.pauseScanner()
	}
	return true
}

func (f *fakeRestoreCoordinator) DiscardQueuedJobs() {
	f.calls = append(f.calls, "discard")
}

func (f *fakeRestoreCoordinator) ResumeScanner() {
	f.calls = append(f.calls, "resume")
}

func (f *fakeRestoreCoordinator) RefreshRuntime(*gorm.DB) error {
	f.calls = append(f.calls, "refresh")
	return f.refreshErr
}

func readArchiveTables(t *testing.T, path string) map[string][]byte {
	t.Helper()
	tables := make(map[string][]byte)
	for _, entry := range readArchiveEntries(t, path) {
		if !strings.HasPrefix(entry.name, "tables/") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(entry.name, "tables/"), ".jsonl")
		tables[name] = entry.data
	}
	return tables
}

func withoutAuditEvents(tables map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(tables))
	for name, data := range tables {
		if name == "audit_events" {
			continue
		}
		out[name] = data
	}
	return out
}

func rewriteArchiveTable(t *testing.T, archive, table string, mutate func([]any) []any) string {
	t.Helper()
	entries := readArchiveEntries(t, archive)
	require.NotEmpty(t, entries)

	var manifest Manifest
	require.NoError(t, json.Unmarshal(entries[len(entries)-1].data, &manifest))
	var tableSchema *TableSchema
	for i := range manifest.Schema {
		if manifest.Schema[i].Name == table {
			tableSchema = &manifest.Schema[i]
			break
		}
	}
	require.NotNil(t, tableSchema, "table %s not found in manifest schema", table)

	entryName := "tables/" + table + ".jsonl"
	found := false
	for i := range entries {
		if entries[i].name != entryName {
			continue
		}
		var out strings.Builder
		content := strings.TrimSuffix(string(entries[i].data), "\n")
		if content != "" {
			for _, line := range strings.Split(content, "\n") {
				values, err := decodeRow(tableSchema.Columns, []byte(line))
				require.NoError(t, err)
				values = mutate(values)
				encoded, err := encodeRow(tableSchema.Columns, values)
				require.NoError(t, err)
				out.Write(encoded)
				out.WriteByte('\n')
			}
		}
		entries = replaceTableData(t, entries, table, []byte(out.String()))
		found = true
		break
	}
	require.True(t, found)
	return writeArchiveEntries(t, t.TempDir(), entries)
}

func mediaAlbumIDIndex(t *testing.T) int {
	t.Helper()
	db := openBackupTestDB(t)
	schema, err := CanonicalSchema(db)
	require.NoError(t, err)
	table, ok := schema.Table("media")
	require.True(t, ok)
	index := columnIndex(table.Columns, "album_id")
	require.GreaterOrEqual(t, index, 0)
	return index
}

func TestRestoreRoundTripReplacesDatabaseAndWritesSafetyBackup(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	originalTables := withoutAuditEvents(readArchiveTables(t, archive))

	require.NoError(t, db.Exec("UPDATE users SET username = 'changed' WHERE username = 'alice'").Error)
	require.NoError(t, db.Where("username = ?", "changed").Delete(&models.User{}).Error)
	require.NoError(t, db.Create(&models.User{Username: "extra", Admin: false}).Error)

	dir := t.TempDir()
	svc := NewService(db, dir)
	coord := &fakeRestoreCoordinator{}
	summary, err := svc.Restore(context.Background(), archive, admin, coord)
	require.NoError(t, err)
	require.Equal(t, 25, summary.Tables)
	require.Equal(t, originalTables, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Regexp(t, `^pre-restore-\d{8}-\d{6}\.ambackup$`, summary.SafetyBackup)
	_, err = os.Stat(filepath.Join(dir, summary.SafetyBackup))
	require.NoError(t, err)
	require.Equal(t, []string{"enter", "pause", "discard", "refresh", "resume", "leave"}, coord.calls)

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "success", audit.Result)
	require.Nil(t, audit.ActorUserID)
	require.Equal(t, admin.Username, audit.ActorUsername)
	require.NotContains(t, audit.Details, "password")
}

func TestRestoreRollsBackOnFKErrorAndKeepsQueue(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	before := withoutAuditEvents(readArchiveTables(t, archive))

	albumIndex := mediaAlbumIDIndex(t)
	bad := rewriteArchiveTable(t, archive, "media", func(values []any) []any {
		values[albumIndex] = int64(999999)
		return values
	})
	dir := t.TempDir()
	svc := NewService(db, dir)
	coord := &fakeRestoreCoordinator{}
	_, err := svc.Restore(context.Background(), bad, admin, coord)
	require.ErrorIs(t, err, ErrRestoreFailed)
	require.Equal(t, before, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
	require.NotNil(t, audit.ActorUserID)
	require.Equal(t, admin.ID, *audit.ActorUserID)
}

func TestRestoreRejectsActiveScannerWithoutPausingOrClearingQueue(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	dir := t.TempDir()
	svc := NewService(db, dir)
	coord := &fakeRestoreCoordinator{pauseScanner: func() bool { return false }}
	_, err := svc.Restore(context.Background(), archive, admin, coord)
	require.ErrorIs(t, err, ErrScannerActive)
	require.Equal(t, []string{"enter", "pause", "leave"}, coord.calls)
	entries, _ := os.ReadDir(dir)
	require.Empty(t, entries)
}

func TestRestoreSafetyBackupFailureAbortsBeforeChanges(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	before := withoutAuditEvents(readArchiveTables(t, archive))
	dir := t.TempDir()
	svc := NewService(db, dir)
	svc.hooks.safetyBackup = func(context.Context, string) (string, error) { return "", ErrSafetyBackup }
	coord := &fakeRestoreCoordinator{}
	_, err := svc.Restore(context.Background(), archive, admin, coord)
	require.ErrorIs(t, err, ErrSafetyBackup)
	require.Equal(t, before, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
}

func TestRestoreRefreshErrorBecomesWarning(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	svc := NewService(db, t.TempDir())
	coord := &fakeRestoreCoordinator{refreshErr: errors.New("reload failed")}
	summary, err := svc.Restore(context.Background(), archive, admin, coord)
	require.NoError(t, err)
	require.Equal(t, []string{"runtime_refresh_failed"}, summary.Warnings)
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
}

func TestRestoreInvalidArchiveRecordsFailureAudit(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	bad := filepath.Join(t.TempDir(), "bad.ambackup")
	require.NoError(t, os.WriteFile(bad, []byte("bad"), 0600))
	svc := NewService(db, t.TempDir())
	_, err := svc.Restore(context.Background(), bad, admin, &fakeRestoreCoordinator{})
	require.ErrorIs(t, err, ErrInvalidArchive)
	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
	require.NotNil(t, audit.ActorUserID)
}

func TestStoreUploadEnforcesLimitAndPermissions(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(nil, dir)
	path, size, err := svc.StoreUpload(strings.NewReader("12345"), 5)
	require.NoError(t, err)
	require.Equal(t, int64(5), size)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	require.NoError(t, os.Remove(path))

	_, _, err = svc.StoreUpload(strings.NewReader("123456"), 5)
	require.ErrorIs(t, err, ErrUploadTooLarge)
	entries, _ := os.ReadDir(dir)
	require.Empty(t, entries)
}

func TestRestoreBusyWhenAnotherOperationHoldsLock(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	svc := NewService(db, t.TempDir())

	operationMu.Lock()
	defer operationMu.Unlock()
	_, err := svc.Restore(context.Background(), archive, admin, &fakeRestoreCoordinator{})
	require.ErrorIs(t, err, ErrBusy)

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
	require.Contains(t, audit.Details, "busy")
}

func TestRestoreBeforeCommitHookRollsBack(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	require.NoError(t, db.Exec("UPDATE users SET username = 'changed' WHERE username = 'alice'").Error)
	before := withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir())))

	svc := NewService(db, t.TempDir())
	svc.hooks.beforeCommit = func(*gorm.DB) error { return errors.New("abort commit") }
	coord := &fakeRestoreCoordinator{}
	_, err := svc.Restore(context.Background(), archive, admin, coord)
	require.ErrorIs(t, err, ErrRestoreFailed)
	require.Equal(t, before, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")
}

func TestRestoreRollsBackOnUniqueConstraintError(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	before := withoutAuditEvents(readArchiveTables(t, archive))

	schema, err := CanonicalSchema(db)
	require.NoError(t, err)
	usersTable, ok := schema.Table("users")
	require.True(t, ok)
	usernameIndex := columnIndex(usersTable.Columns, "username")
	require.GreaterOrEqual(t, usernameIndex, 0)
	bad := rewriteArchiveTable(t, archive, "users", func(values []any) []any {
		if values[usernameIndex] == "alice" {
			values[usernameIndex] = "admin"
		}
		return values
	})

	svc := NewService(db, t.TempDir())
	coord := &fakeRestoreCoordinator{}
	_, err = svc.Restore(context.Background(), bad, admin, coord)
	require.ErrorIs(t, err, ErrRestoreFailed)
	require.Equal(t, before, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
}

func TestRestoreCanceledContextRollsBackReleasesLockAndAuditsFailure(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)
	archive := exportTestArchive(t, db, t.TempDir())
	require.NoError(t, db.Exec("UPDATE users SET username = 'changed' WHERE username = 'alice'").Error)
	before := withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir())))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc := NewService(db, t.TempDir())
	svc.hooks.beforeCommit = func(*gorm.DB) error {
		cancel()
		return context.Canceled
	}
	coord := &fakeRestoreCoordinator{}
	_, err := svc.Restore(ctx, archive, admin, coord)
	require.ErrorIs(t, err, ErrRestoreFailed)
	require.Equal(t, before, withoutAuditEvents(readArchiveTables(t, exportTestArchive(t, db, t.TempDir()))))
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")
	require.True(t, operationMu.TryLock())
	operationMu.Unlock()

	var audit models.AuditEvent
	require.NoError(t, db.Where("action = ?", "database.backup.restore").Last(&audit).Error)
	require.Equal(t, "failure", audit.Result)
	require.NotNil(t, audit.ActorUserID)
	require.Equal(t, admin.ID, *audit.ActorUserID)
}

func TestExportSucceedsWhenAuditInsertFails(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	admin := fixtureAdmin(t, db)

	const callbackName = "test:fail_audit_create"
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.AuditEvent); ok {
			tx.AddError(errors.New("audit insert failed"))
		}
	}))
	t.Cleanup(func() { db.Callback().Create().Remove(callbackName) })

	svc := NewService(db, t.TempDir())
	result, err := svc.Export(context.Background(), admin)
	require.NoError(t, err)
	require.Greater(t, result.Rows, int64(0))
}
