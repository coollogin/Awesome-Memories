package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDSPhotoRouterBypassesGraphQLAuthMiddleware(t *testing.T) {
	t.Setenv("AWESOME_MEMORIES_UI_ENDPOINTS", "http://localhost:1234")
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:server_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))

	router := newAPIRouter(db, false, &url.URL{Path: "/api"})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	do := func(path string, withStaleAuth bool) *http.Response {
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		require.NoError(t, err)
		if withStaleAuth {
			req.AddCookie(&http.Cookie{Name: "auth-token", Value: "stale-token"})
		}
		resp, err := srv.Client().Do(req)
		require.NoError(t, err)
		return resp
	}

	resp := do("/photo/webapi/query.php?api=SYNO.API.Info&method=query&version=1", true)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "application/json")
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Contains(t, string(body), `"success":true`)

	resp = do("/api/", true)
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	resp = do("/api/", false)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp = do("/photo/webapi/query.php?api=SYNO.API.Info&method=query&version=1", false)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)
	require.Contains(t, string(body), `"success":true`)
}
