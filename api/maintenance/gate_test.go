package maintenance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGateBlocksProtectedRequestsDuringMaintenance(t *testing.T) {
	gate := NewGate()
	nextCalled := false
	h := gate.Middleware(func(*http.Request) bool { return true })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	require.NoError(t, gate.Begin(context.Background()))
	require.True(t, gate.Active())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graphql", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "5", rec.Header().Get("Retry-After"))
	require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	require.Contains(t, rec.Body.String(), `"code":"maintenance"`)
	require.False(t, nextCalled)

	gate.End()
	require.False(t, gate.Active())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graphql", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, nextCalled)
}

func TestGateBypassesUnprotectedRequestsDuringMaintenance(t *testing.T) {
	gate := NewGate()
	nextCalled := false
	h := gate.Middleware(func(r *http.Request) bool { return r.URL.Path == "/api/graphql" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	require.NoError(t, gate.Begin(context.Background()))
	defer gate.End()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/database/restore", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, nextCalled)
}

func TestGateBeginWaitsForInFlightRequestsAndSupportsCancel(t *testing.T) {
	gate := NewGate()
	entered := make(chan struct{})
	release := make(chan struct{})
	h := gate.Middleware(func(*http.Request) bool { return true })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/graphql", nil))
	<-entered

	beginDone := make(chan error, 1)
	go func() { beginDone <- gate.Begin(context.Background()) }()
	select {
	case err := <-beginDone:
		t.Fatalf("Begin returned before in-flight request drained: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-beginDone)
	require.True(t, gate.Active())
	gate.End()

	cancelGate := NewGate()
	entered2 := make(chan struct{})
	release2 := make(chan struct{})
	h2 := cancelGate.Middleware(func(*http.Request) bool { return true })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered2)
		<-release2
	}))
	go h2.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/graphql", nil))
	<-entered2
	ctx, cancel := context.WithCancel(context.Background())
	cancelDone := make(chan error, 1)
	go func() { cancelDone <- cancelGate.Begin(ctx) }()
	<-time.After(25 * time.Millisecond)
	cancel()
	require.ErrorIs(t, <-cancelDone, context.Canceled)
	require.False(t, cancelGate.Active())
	close(release2)
}

func TestGateRejectsBeginWhenAlreadyActive(t *testing.T) {
	gate := NewGate()
	require.NoError(t, gate.Begin(context.Background()))
	defer gate.End()
	require.Error(t, gate.Begin(context.Background()))
	require.True(t, gate.Active())
}

func TestGateTracksOperationsAndRejectsWhileActive(t *testing.T) {
	gate := NewGate()
	require.True(t, gate.TryBeginOperation())

	beginDone := make(chan error, 1)
	go func() { beginDone <- gate.Begin(context.Background()) }()
	select {
	case err := <-beginDone:
		t.Fatalf("Begin returned before in-flight operation drained: %v", err)
	case <-time.After(25 * time.Millisecond):
	}

	require.False(t, gate.TryBeginOperation())
	gate.EndOperation()
	require.NoError(t, <-beginDone)
	require.False(t, gate.TryBeginOperation())

	gate.End()
	require.True(t, gate.TryBeginOperation())
	gate.EndOperation()
}

func TestGateBeginTimesOutDrainingLongLivedResponse(t *testing.T) {
	gate := NewGate()
	gate.SetDrainTimeout(20 * time.Millisecond)
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	h := gate.Middleware(func(*http.Request) bool { return true })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		close(done)
	}))
	go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/video/clip.mp4", nil))
	<-entered

	beginDone := make(chan error, 1)
	go func() { beginDone <- gate.Begin(context.Background()) }()
	var err error
	select {
	case err = <-beginDone:
	case <-time.After(time.Second):
		close(release)
		<-done
		t.Fatal("Begin did not time out while a streaming response was open")
	}
	require.ErrorIs(t, err, ErrDrainTimeout)
	require.False(t, gate.Active())

	close(release)
	<-done
	require.True(t, gate.TryBeginOperation())
	gate.EndOperation()
}
