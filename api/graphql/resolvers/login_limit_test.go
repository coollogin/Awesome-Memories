package resolvers

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/loginlimit"
	"github.com/stretchr/testify/require"
)

func TestAuthorizeUserBlocksPairForOneHour(t *testing.T) {
	f := setupACLGroupResolvers(t)
	password := "secret"
	_, err := models.RegisterUser(f.resolver.database, "alice", &password, false)
	require.NoError(t, err)

	now := time.Unix(1000, 0).UTC()
	f.resolver.loginLimiter = loginlimit.NewLimiter(func() time.Time { return now })
	ctx := loginlimit.WithClientIP(context.Background(), "203.0.113.10")

	for i := 0; i < 4; i++ {
		result, err := f.mutation.AuthorizeUser(ctx, "alice", "wrong")
		require.NoError(t, err)
		require.False(t, result.Success)
		require.Equal(t, "invalid credentials", result.Status)
		require.Zero(t, result.RetryAfterSeconds)
	}

	result, err := f.mutation.AuthorizeUser(ctx, "alice", "wrong")
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Equal(t, "too many login attempts", result.Status)
	require.Equal(t, 3600, result.RetryAfterSeconds)

	result, err = f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Equal(t, 3600, result.RetryAfterSeconds)
	require.Nil(t, result.Token)

	otherIP := loginlimit.WithClientIP(context.Background(), "203.0.113.11")
	result, err = f.mutation.AuthorizeUser(otherIP, "alice", "secret")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Token)
	require.Zero(t, result.RetryAfterSeconds)

	now = now.Add(30 * time.Minute)
	result, err = f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Equal(t, 1800, result.RetryAfterSeconds)

	now = now.Add(30 * time.Minute)
	result, err = f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Token)
	require.Zero(t, result.RetryAfterSeconds)
}

func TestAuthorizeUserBlocksIPForTwentyFourHours(t *testing.T) {
	f := setupACLGroupResolvers(t)
	password := "secret"
	_, err := models.RegisterUser(f.resolver.database, "alice", &password, false)
	require.NoError(t, err)

	now := time.Unix(1000, 0).UTC()
	f.resolver.loginLimiter = loginlimit.NewLimiter(func() time.Time { return now })
	ctx := loginlimit.WithClientIP(context.Background(), "203.0.113.20")

	for i := 0; i < 15; i++ {
		result, err := f.mutation.AuthorizeUser(ctx, fmt.Sprintf("missing-%d", i), "wrong")
		require.NoError(t, err)
		require.False(t, result.Success)
		if i < 14 {
			require.Zero(t, result.RetryAfterSeconds)
		} else {
			require.Equal(t, "too many login attempts", result.Status)
			require.Equal(t, 86400, result.RetryAfterSeconds)
		}
	}

	result, err := f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Equal(t, 86400, result.RetryAfterSeconds)
	require.Nil(t, result.Token)

	otherIP := loginlimit.WithClientIP(context.Background(), "203.0.113.21")
	result, err = f.mutation.AuthorizeUser(otherIP, "alice", "secret")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Token)

	now = now.Add(23 * time.Hour)
	result, err = f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Equal(t, 3600, result.RetryAfterSeconds)

	now = now.Add(time.Hour)
	result, err = f.mutation.AuthorizeUser(ctx, "alice", "secret")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Token)
	require.Zero(t, result.RetryAfterSeconds)
}
