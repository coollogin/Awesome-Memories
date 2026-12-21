package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/database"
	dbbackup "github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/photoview/photoview/api/server"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openServerBackupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	addr, err := database.GetSqliteAddress(filepath.Join(t.TempDir(), "server-backup-test.db"))
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(addr.String()), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	return db
}

func TestDatabaseBackupServerMaintenanceGateAndCookieAuth(t *testing.T) {
	t.Setenv("AWESOME_MEMORIES_UI_ENDPOINTS", "http://localhost:1234")
	db := openServerBackupTestDB(t)
	admin := &models.User{Username: "admin", Admin: true}
	regular := &models.User{Username: "regular", Admin: false}
	require.NoError(t, db.Create(admin).Error)
	require.NoError(t, db.Create(regular).Error)
	adminToken, err := admin.GenerateAccessToken(db)
	require.NoError(t, err)
	regularToken, err := regular.GenerateAccessToken(db)
	require.NoError(t, err)

	gate := maintenance.NewGate()
	svc := dbbackup.NewService(db, t.TempDir())
	coord := server.NewRestoreCoordinator(gate)
	router := newAPIRouterWithBackup(db, false, &url.URL{Path: "/api"}, gate, svc, coord)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	do := func(method, path string, token string, csrf bool, body io.Reader) *http.Response {
		req, err := http.NewRequest(method, srv.URL+path, body)
		require.NoError(t, err)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "auth-token", Value: token})
		}
		if csrf {
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
		}
		resp, err := srv.Client().Do(req)
		require.NoError(t, err)
		return resp
	}

	require.NoError(t, gate.Begin(context.Background()))

	resp := do(http.MethodGet, "/api/", "", false, nil)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.Equal(t, "5", resp.Header.Get("Retry-After"))
	require.Contains(t, string(body), `"code":"maintenance"`)

	resp = do(http.MethodGet, "/api/graphql", "", false, nil)
	resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	resp = do(http.MethodPost, "/api/admin/database/restore", adminToken.Value, true, strings.NewReader("bad"))
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.NotEqual(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.Contains(t, string(body), `"code":"invalid_archive"`)

	gate.End()

	resp = do(http.MethodGet, "/api/", "", false, nil)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp = do(http.MethodGet, "/api/admin/database/backup", adminToken.Value, true, nil)
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.True(t, bytes.HasPrefix(body, []byte{0x1f, 0x8b}))
	require.Contains(t, resp.Header.Get("Content-Disposition"), "attachment; filename=\"awesome-memories-backup-")

	resp = do(http.MethodGet, "/api/admin/database/backup", regularToken.Value, true, nil)
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Contains(t, string(body), `"code":"forbidden"`)

	resp = do(http.MethodGet, "/api/admin/database/backup", "", true, nil)
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	require.Contains(t, string(body), `"code":"unauthorized"`)
}
