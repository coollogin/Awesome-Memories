package scanner_queue

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type realQueueRestoreCoordinator struct {
	gate  *maintenance.Gate
	calls []string
}

func (c *realQueueRestoreCoordinator) EnterMaintenance(ctx context.Context) error {
	c.calls = append(c.calls, "enter")
	return c.gate.Begin(ctx)
}

func (c *realQueueRestoreCoordinator) LeaveMaintenance() {
	c.calls = append(c.calls, "leave")
	c.gate.End()
}

func (c *realQueueRestoreCoordinator) PauseScanner() bool {
	c.calls = append(c.calls, "pause")
	return PauseScannerQueue()
}

func (c *realQueueRestoreCoordinator) DiscardQueuedJobs() {
	c.calls = append(c.calls, "discard")
	ClearScannerQueueUpNext()
}

func (c *realQueueRestoreCoordinator) ResumeScanner() {
	c.calls = append(c.calls, "resume")
	ResumeScannerQueue()
}

func (c *realQueueRestoreCoordinator) RefreshRuntime(*gorm.DB) error {
	c.calls = append(c.calls, "refresh")
	return nil
}

func openQueueRestoreTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	addr, err := database.GetSqliteAddress(filepath.Join(t.TempDir(), "queue-restore-test.db"))
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(addr.String()), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.MigrateDatabase(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func setupQueueRestoreTest(t *testing.T) (*gorm.DB, *models.User, *backup.Service, string) {
	t.Helper()
	resetGlobalScannerQueue(t)
	db := openQueueRestoreTestDB(t)
	password := "$2a$04$synthetichashvalue"
	admin := &models.User{Username: "admin", Password: &password, Admin: true}
	require.NoError(t, db.Create(admin).Error)
	require.NoError(t, db.Create(&models.SiteInfo{InitialSetup: true, PeriodicScanInterval: 3600, ConcurrentWorkers: 1}).Error)

	svc := backup.NewService(db, t.TempDir())
	result, err := svc.Export(context.Background(), admin)
	require.NoError(t, err)

	global_scanner_queue = ScannerQueue{
		mutex:     sync.Mutex{},
		idle_chan: make(chan bool, 1),
		settings:  ScannerQueueSettings{max_concurrent_tasks: 1},
		db:        db,
	}
	return db, admin, svc, result.Path
}

func TestRestoreRefusesActiveScannerWithoutChangingQueueState(t *testing.T) {
	_, admin, svc, archive := setupQueueRestoreTest(t)
	global_scanner_queue.in_progress = []ScannerJob{newFaceRecognitionJob(7)}
	global_scanner_queue.up_next = []ScannerJob{newFaceRecognitionJob(8)}
	coord := &realQueueRestoreCoordinator{gate: maintenance.NewGate()}

	_, err := svc.Restore(context.Background(), archive, admin, coord)
	require.ErrorIs(t, err, backup.ErrScannerActive)
	require.False(t, global_scanner_queue.paused)
	require.Len(t, global_scanner_queue.in_progress, 1)
	require.Len(t, global_scanner_queue.up_next, 1)
	require.False(t, coord.gate.Active())
	require.Contains(t, coord.calls, "enter")
	require.Contains(t, coord.calls, "pause")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")
	require.NotContains(t, coord.calls, "resume")
}

func TestRestoreFailurePreservesQueuedJobsAndResumesScanner(t *testing.T) {
	db, admin, svc, archive := setupQueueRestoreTest(t)
	global_scanner_queue.up_next = []ScannerJob{newFaceRecognitionJob(42)}
	require.NoError(t, db.Exec("CREATE TRIGGER fail_restore_users BEFORE INSERT ON users BEGIN SELECT RAISE(ABORT, 'forced failure'); END").Error)
	coord := &realQueueRestoreCoordinator{gate: maintenance.NewGate()}

	_, err := svc.Restore(context.Background(), archive, admin, coord)
	require.ErrorIs(t, err, backup.ErrRestoreFailed)
	require.False(t, global_scanner_queue.paused)
	require.Len(t, global_scanner_queue.up_next, 1)
	require.Equal(t, 42, global_scanner_queue.up_next[0].albumID())
	require.False(t, coord.gate.Active())
	require.Contains(t, coord.calls, "pause")
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
	require.NotContains(t, coord.calls, "discard")
}

func TestRestoreSuccessClearsQueuedJobsAndResumesScanner(t *testing.T) {
	_, admin, svc, archive := setupQueueRestoreTest(t)
	global_scanner_queue.up_next = []ScannerJob{newFaceRecognitionJob(42)}
	coord := &realQueueRestoreCoordinator{gate: maintenance.NewGate()}

	summary, err := svc.Restore(context.Background(), archive, admin, coord)
	require.NoError(t, err)
	require.Positive(t, summary.Rows)
	require.False(t, global_scanner_queue.paused)
	require.Empty(t, global_scanner_queue.up_next)
	require.False(t, coord.gate.Active())
	require.Contains(t, coord.calls, "pause")
	require.Contains(t, coord.calls, "discard")
	require.Contains(t, coord.calls, "resume")
	require.Contains(t, coord.calls, "leave")
}
