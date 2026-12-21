package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/photoview/photoview/api/maintenance"
	"github.com/stretchr/testify/require"
)

func TestMaintenanceMiddlewareProtectsAPIAndDSPhotoButNotSPAOrRestore(t *testing.T) {
	gate := maintenance.NewGate()
	called := 0
	h := MaintenanceMiddleware(gate, "/api")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusOK)
	}))
	require.NoError(t, gate.Begin(context.Background()))

	cases := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/api/graphql", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/admin/database/backup", http.StatusServiceUnavailable},
		{http.MethodPost, "/api/admin/database/restore", http.StatusOK},
		{http.MethodGet, "/api/admin/database/restore", http.StatusServiceUnavailable},
		{http.MethodGet, "/photo/webapi/query.php", http.StatusServiceUnavailable},
		{http.MethodGet, "/", http.StatusOK},
		{http.MethodGet, "/apiary", http.StatusOK},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, tc.want, rec.Code, tc.method+" "+tc.path)
	}
	require.Equal(t, 3, called)
	gate.End()
}

func TestMaintenanceMiddlewareNormalizesTrailingSlash(t *testing.T) {
	gate := maintenance.NewGate()
	h := MaintenanceMiddleware(gate, "/api/")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	require.NoError(t, gate.Begin(context.Background()))
	defer gate.End()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graphql", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/database/restore", nil))
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestMaintenanceMiddlewareDoesNotDrainWebSocketUpgradeRequests(t *testing.T) {
	gate := maintenance.NewGate()
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	h := MaintenanceMiddleware(gate, "/api")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		close(done)
	}))

	upgradeRequest := func() *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/graphql", nil)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		return req
	}
	go h.ServeHTTP(httptest.NewRecorder(), upgradeRequest())
	<-entered

	beginDone := make(chan error, 1)
	go func() { beginDone <- gate.Begin(context.Background()) }()
	select {
	case err := <-beginDone:
		require.NoError(t, err)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Begin blocked on an open WebSocket upgrade request")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, upgradeRequest())
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	gate.End()
	close(release)
	<-done
}
