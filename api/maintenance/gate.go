package maintenance

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

const (
	unavailableBody     = `{"error":"service temporarily unavailable during database restore","code":"maintenance"}`
	defaultDrainTimeout = 30 * time.Second
)

var (
	errAlreadyActive = errors.New("maintenance mode is already active")
	ErrDrainTimeout  = errors.New("timed out waiting for in-flight requests to complete")
)

type Gate struct {
	mu           sync.Mutex
	active       bool
	inflight     int
	drain        chan struct{}
	drainTimeout time.Duration
}

func NewGate() *Gate {
	return &Gate{drainTimeout: defaultDrainTimeout}
}

func (g *Gate) SetDrainTimeout(timeout time.Duration) {
	g.mu.Lock()
	g.drainTimeout = timeout
	g.mu.Unlock()
}

func (g *Gate) Begin(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	g.mu.Lock()
	if g.active {
		g.mu.Unlock()
		return errAlreadyActive
	}
	g.active = true
	if g.inflight == 0 {
		g.mu.Unlock()
		return nil
	}
	drain := make(chan struct{})
	g.drain = drain
	timeout := g.drainTimeout
	g.mu.Unlock()

	waitCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	select {
	case <-drain:
		return nil
	case <-waitCtx.Done():
		g.mu.Lock()
		if g.drain == drain {
			g.drain = nil
		}
		g.active = false
		g.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return ErrDrainTimeout
		}
		return waitCtx.Err()
	}
}

func (g *Gate) End() {
	g.mu.Lock()
	g.active = false
	g.drain = nil
	g.mu.Unlock()
}

func (g *Gate) Active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.active
}

func (g *Gate) TryBeginOperation() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active {
		return false
	}
	g.inflight++
	return true
}

func (g *Gate) EndOperation() {
	g.mu.Lock()
	g.finishInFlightLocked()
	g.mu.Unlock()
}

func (g *Gate) finishInFlightLocked() {
	if g.inflight == 0 {
		return
	}
	g.inflight--
	if g.active && g.inflight == 0 && g.drain != nil {
		close(g.drain)
		g.drain = nil
	}
}

func (g *Gate) Middleware(protect func(*http.Request) bool) mux.MiddlewareFunc {
	return g.middleware(protect, nil)
}

func (g *Gate) MiddlewareWithLongLived(protect, longLived func(*http.Request) bool) mux.MiddlewareFunc {
	return g.middleware(protect, longLived)
}

func (g *Gate) middleware(protect, longLived func(*http.Request) bool) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !protect(r) {
				next.ServeHTTP(w, r)
				return
			}

			g.mu.Lock()
			if g.active {
				g.mu.Unlock()
				writeUnavailable(w)
				return
			}
			if longLived != nil && longLived(r) {
				g.mu.Unlock()
				next.ServeHTTP(w, r)
				return
			}
			g.inflight++
			g.mu.Unlock()

			defer func() {
				g.mu.Lock()
				g.finishInFlightLocked()
				g.mu.Unlock()
			}()

			next.ServeHTTP(w, r)
		})
	}
}

func writeUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After", "5")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(unavailableBody))
}
