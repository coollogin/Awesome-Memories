package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/mux"
	"github.com/photoview/photoview/api/database"
	dbbackup "github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type fakeBackupCoordinator struct {
	mu                   sync.Mutex
	calls                []string
	enterMaintenanceFunc func(context.Context) error
	pauseScannerFunc     func() bool
	refreshErr           error
}

func (f *fakeBackupCoordinator) record(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeBackupCoordinator) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeBackupCoordinator) EnterMaintenance(ctx context.Context) error {
	f.record("enter")
	if f.enterMaintenanceFunc != nil {
		return f.enterMaintenanceFunc(ctx)
	}
	return nil
}

func (f *fakeBackupCoordinator) LeaveMaintenance() { f.record("leave") }

func (f *fakeBackupCoordinator) PauseScanner() bool {
	f.record("pause")
	if f.pauseScannerFunc != nil {
		return f.pauseScannerFunc()
	}
	return true
}

func (f *fakeBackupCoordinator) DiscardQueuedJobs() { f.record("discard") }
func (f *fakeBackupCoordinator) ResumeScanner()     { f.record("resume") }

func (f *fakeBackupCoordinator) RefreshRuntime(*gorm.DB) error {
	f.record("refresh")
	return f.refreshErr
}

func openBackupRouteTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	addr, err := database.GetSqliteAddress(filepath.Join(t.TempDir(), "routes-backup-test.db"))
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(addr.String()), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.MigrateDatabase(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	return db
}

func newBackupRouteTest(t *testing.T) (*gorm.DB, *dbbackup.Service, *fakeBackupCoordinator, *mux.Router, *models.User, string) {
	t.Helper()
	db := openBackupRouteTestDB(t)
	admin := routeTestUser(t, db, "admin", true)
	dir := t.TempDir()
	svc := dbbackup.NewService(db, dir)
	coord := &fakeBackupCoordinator{}
	router := mux.NewRouter()
	NewDatabaseBackupHandler(svc, coord).Register(router)
	return db, svc, coord, router, admin, dir
}

func backupRequest(method, target string, user *models.User, csrf bool) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	if user != nil {
		req = req.WithContext(auth.AddUserToContext(req.Context(), user))
	}
	if csrf {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	return req
}

func multipartBackupRequest(t *testing.T, target string, user *models.User, csrf bool, archive []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "backup.ambackup")
	require.NoError(t, err)
	_, err = part.Write(archive)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, target, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if user != nil {
		req = req.WithContext(auth.AddUserToContext(req.Context(), user))
	}
	if csrf {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	return req
}

func serveBackupRequest(router *mux.Router, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func readRouteArchive(t *testing.T, svc *dbbackup.Service, admin *models.User) ([]byte, string) {
	t.Helper()
	result, err := svc.Export(context.Background(), admin)
	require.NoError(t, err)
	t.Cleanup(func() { os.Remove(result.Path) })
	data, err := os.ReadFile(result.Path)
	require.NoError(t, err)
	return data, result.Path
}

func TestDatabaseBackupRoutesAuthAndCSRF(t *testing.T) {
	db, _, _, router, admin, _ := newBackupRouteTest(t)
	regular := routeTestUser(t, db, "regular", false)

	rec := serveBackupRequest(router, backupRequest(http.MethodGet, "/admin/database/backup", nil, true))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"unauthorized"`)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	rec = serveBackupRequest(router, backupRequest(http.MethodGet, "/admin/database/backup", regular, true))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"forbidden"`)

	rec = serveBackupRequest(router, backupRequest(http.MethodGet, "/admin/database/backup", admin, false))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"forbidden"`)

	rec = serveBackupRequest(router, backupRequest(http.MethodGet, "/admin/database/backup", admin, true))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/octet-stream", rec.Header().Get("Content-Type"))
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Regexp(t, `^attachment; filename="awesome-memories-backup-\d{8}-\d{6}\.ambackup"$`, rec.Header().Get("Content-Disposition"))
	require.True(t, bytes.HasPrefix(rec.Body.Bytes(), []byte{0x1f, 0x8b}))
}

func TestDatabaseBackupRestoreRouteSuccessInvalidTooLargeAndScannerBusy(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, svc, coord, router, admin, dir := newBackupRouteTest(t)
		alice := routeTestUser(t, db, "alice", false)
		archive, archivePath := readRouteArchive(t, svc, admin)
		require.NoError(t, os.Remove(archivePath))

		require.NoError(t, db.Model(&models.User{}).Where("id = ?", alice.ID).Update("username", "changed").Error)

		rec := serveBackupRequest(router, multipartBackupRequest(t, "/admin/database/restore", admin, true, archive))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		require.Contains(t, rec.Header().Get("Content-Type"), "application/json")

		var summary dbbackup.RestoreSummary
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&summary))
		require.Equal(t, 25, summary.Tables)
		require.Regexp(t, `^pre-restore-\d{8}-\d{6}\.ambackup$`, summary.SafetyBackup)
		require.Empty(t, summary.Warnings)

		var restored models.User
		require.NoError(t, db.Where("id = ?", alice.ID).First(&restored).Error)
		require.Equal(t, "alice", restored.Username)

		_, err := os.Stat(filepath.Join(dir, summary.SafetyBackup))
		require.NoError(t, err)
		require.Equal(t, []string{"enter", "pause", "discard", "refresh", "resume", "leave"}, coord.Calls())
	})

	t.Run("invalid archive", func(t *testing.T) {
		db, _, _, router, admin, dir := newBackupRouteTest(t)
		alice := routeTestUser(t, db, "alice", false)

		req := backupRequest(http.MethodPost, "/admin/database/restore", admin, true)
		req.Body = io.NopCloser(strings.NewReader("bad"))
		req.ContentLength = 3
		rec := serveBackupRequest(router, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Contains(t, rec.Body.String(), `"code":"invalid_archive"`)

		var current models.User
		require.NoError(t, db.Where("id = ?", alice.ID).First(&current).Error)
		require.Equal(t, "alice", current.Username)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("too large", func(t *testing.T) {
		_, svc, coord, _, admin, dir := newBackupRouteTest(t)
		archive, archivePath := readRouteArchive(t, svc, admin)
		require.NoError(t, os.Remove(archivePath))

		handler := NewDatabaseBackupHandler(svc, coord)
		handler.MaxUploadBytes = 16
		router := mux.NewRouter()
		handler.Register(router)

		rec := serveBackupRequest(router, multipartBackupRequest(t, "/admin/database/restore", admin, true, archive))
		require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		require.Contains(t, rec.Body.String(), `"code":"file_too_large"`)

		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("scanner active", func(t *testing.T) {
		db, svc, coord, _, admin, dir := newBackupRouteTest(t)
		alice := routeTestUser(t, db, "alice", false)
		archive, archivePath := readRouteArchive(t, svc, admin)
		require.NoError(t, os.Remove(archivePath))
		require.NoError(t, db.Model(&models.User{}).Where("id = ?", alice.ID).Update("username", "changed").Error)

		coord.pauseScannerFunc = func() bool { return false }
		handler := NewDatabaseBackupHandler(svc, coord)
		router := mux.NewRouter()
		handler.Register(router)

		rec := serveBackupRequest(router, multipartBackupRequest(t, "/admin/database/restore", admin, true, archive))
		require.Equal(t, http.StatusConflict, rec.Code)
		require.Contains(t, rec.Body.String(), `"code":"scanner_active"`)

		var current models.User
		require.NoError(t, db.Where("id = ?", alice.ID).First(&current).Error)
		require.Equal(t, "changed", current.Username)
		require.Equal(t, []string{"enter", "pause", "leave"}, coord.Calls())
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("busy", func(t *testing.T) {
		_, svc, coord, router, admin, dir := newBackupRouteTest(t)
		archive, archivePath := readRouteArchive(t, svc, admin)
		require.NoError(t, os.Remove(archivePath))

		entered := make(chan struct{})
		release := make(chan struct{})
		coord.enterMaintenanceFunc = func(context.Context) error {
			close(entered)
			<-release
			return nil
		}

		firstDone := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			firstDone <- serveBackupRequest(router, multipartBackupRequest(t, "/admin/database/restore", admin, true, archive))
		}()
		<-entered

		rec := serveBackupRequest(router, multipartBackupRequest(t, "/admin/database/restore", admin, true, archive))
		require.Equal(t, http.StatusConflict, rec.Code)
		require.Contains(t, rec.Body.String(), `"code":"busy"`)

		close(release)
		require.Equal(t, http.StatusOK, (<-firstDone).Code)
		require.NotEmpty(t, dir)
	})
}
