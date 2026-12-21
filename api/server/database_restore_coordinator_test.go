package server

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openCoordinatorTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	addr, err := database.GetSqliteAddress(filepath.Join(t.TempDir(), "coordinator-test.db"))
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(addr.String()), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.MigrateDatabase(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func TestRestoreCoordinatorRefreshRuntimeReadsRestoredSiteInfo(t *testing.T) {
	db := openCoordinatorTestDB(t)
	require.NoError(t, db.Create(&models.SiteInfo{InitialSetup: true, PeriodicScanInterval: 120, ConcurrentWorkers: 4}).Error)

	var gotWorkers int
	var gotInterval time.Duration
	reloadCalled := false
	gate := maintenance.NewGate()
	coord := &RestoreCoordinator{
		gate:           gate,
		changeWorkers:  func(n int) { gotWorkers = n },
		changeInterval: func(d time.Duration) { gotInterval = d },
		reloadFaces:    func(*gorm.DB) error { reloadCalled = true; return nil },
	}
	require.NoError(t, coord.RefreshRuntime(db))
	require.Equal(t, 4, gotWorkers)
	require.Equal(t, 120*time.Second, gotInterval)
	require.True(t, reloadCalled)

	coord.reloadFaces = func(*gorm.DB) error { return errors.New("reload failed") }
	require.Error(t, coord.RefreshRuntime(db))
}

func TestNewRestoreCoordinatorControlsGateAndHandlesMissingFaceDetector(t *testing.T) {
	db := openCoordinatorTestDB(t)
	require.NoError(t, db.Create(&models.SiteInfo{InitialSetup: true, PeriodicScanInterval: 0, ConcurrentWorkers: 1}).Error)

	gate := maintenance.NewGate()
	coord := NewRestoreCoordinator(gate)
	require.NoError(t, coord.EnterMaintenance(context.Background()))
	require.True(t, gate.Active())
	coord.LeaveMaintenance()
	require.False(t, gate.Active())

	require.True(t, coord.PauseScanner())
	coord.DiscardQueuedJobs()
	coord.ResumeScanner()
	require.NoError(t, coord.RefreshRuntime(db))
}

func TestRestoreCoordinatorMapsDrainTimeoutToBusy(t *testing.T) {
	gate := maintenance.NewGate()
	gate.SetDrainTimeout(20 * time.Millisecond)
	require.True(t, gate.TryBeginOperation())
	defer gate.EndOperation()
	coord := NewRestoreCoordinator(gate)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := coord.EnterMaintenance(ctx)
	require.ErrorIs(t, err, backup.ErrBusy)
	require.ErrorIs(t, err, maintenance.ErrDrainTimeout)
	require.False(t, gate.Active())
}
