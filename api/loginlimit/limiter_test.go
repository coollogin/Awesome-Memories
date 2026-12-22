package loginlimit

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPairLimitBlocksForOneHour(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limiter := NewLimiter(func() time.Time { return now })

	for i := 0; i < 4; i++ {
		require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
	}
	require.Zero(t, limiter.RetryAfter("192.0.2.1", "alice"))

	require.Equal(t, time.Hour, limiter.Fail("192.0.2.1", "alice"))
	require.Equal(t, time.Hour, limiter.RetryAfter("192.0.2.1", "alice"))
	require.Equal(t, time.Hour, limiter.RetryAfter("192.0.2.1", "alice"))

	require.Zero(t, limiter.RetryAfter("192.0.2.2", "alice"))
	require.Zero(t, limiter.RetryAfter("192.0.2.1", "bob"))

	now = now.Add(30 * time.Minute)
	require.Equal(t, 30*time.Minute, limiter.RetryAfter("192.0.2.1", "alice"))

	now = now.Add(30 * time.Minute)
	require.Zero(t, limiter.RetryAfter("192.0.2.1", "alice"))
	require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
}

func TestIPLimitBlocksForTwentyFourHours(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limiter := NewLimiter(func() time.Time { return now })

	for i := 0; i < 14; i++ {
		require.Zero(t, limiter.Fail("192.0.2.1", fmt.Sprintf("user-%d", i)))
	}
	require.Equal(t, 24*time.Hour, limiter.Fail("192.0.2.1", "user-14"))
	require.Equal(t, 24*time.Hour, limiter.RetryAfter("192.0.2.1", "anyone"))
	require.Zero(t, limiter.RetryAfter("192.0.2.2", "anyone"))

	now = now.Add(23 * time.Hour)
	require.Equal(t, time.Hour, limiter.RetryAfter("192.0.2.1", "anyone"))

	now = now.Add(time.Hour)
	require.Zero(t, limiter.RetryAfter("192.0.2.1", "anyone"))
}

func TestFailuresOutsideWindowDoNotCount(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limiter := NewLimiter(func() time.Time { return now })

	for i := 0; i < 4; i++ {
		require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
	}
	now = now.Add(15*time.Minute + time.Second)
	require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
	require.Zero(t, limiter.RetryAfter("192.0.2.1", "alice"))
}

func TestSuccessResetsPairFailuresOnly(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limiter := NewLimiter(func() time.Time { return now })

	for i := 0; i < 4; i++ {
		require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
	}
	limiter.Succeed("192.0.2.1", "alice")
	for i := 0; i < 4; i++ {
		require.Zero(t, limiter.Fail("192.0.2.1", "alice"))
	}
	require.Equal(t, time.Hour, limiter.Fail("192.0.2.1", "alice"))

	other := NewLimiter(func() time.Time { return now })
	for i := 0; i < 14; i++ {
		require.Zero(t, other.Fail("192.0.2.1", fmt.Sprintf("user-%d", i)))
	}
	other.Succeed("192.0.2.1", "alice")
	require.Equal(t, 24*time.Hour, other.Fail("192.0.2.1", "user-14"))
}

func TestBlockedAttemptDoesNotExtendBlock(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limiter := NewLimiter(func() time.Time { return now })

	for i := 0; i < 5; i++ {
		limiter.Fail("192.0.2.1", "alice")
	}
	now = now.Add(30 * time.Minute)
	require.Equal(t, 30*time.Minute, limiter.RetryAfter("192.0.2.1", "alice"))
	require.Equal(t, 30*time.Minute, limiter.RetryAfter("192.0.2.1", "alice"))
}

func TestClientIPMiddlewareUsesRemoteAddress(t *testing.T) {
	var got string
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = ClientIPFromContext(r.Context())
	}))

	req := httptest.NewRequest(http.MethodPost, "/graphql", nil)
	req.RemoteAddr = "203.0.113.7:4321"
	req.Header.Set("X-Forwarded-For", "198.51.100.99")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	require.Equal(t, "203.0.113.7", got)
}

func TestWithClientIPStoresAddress(t *testing.T) {
	ctx := WithClientIP(context.Background(), "203.0.113.5")
	require.Equal(t, "203.0.113.5", ClientIPFromContext(ctx))
}
