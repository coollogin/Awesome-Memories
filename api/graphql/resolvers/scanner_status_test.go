package resolvers

import (
	"context"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestScannerStatusGraphQL(t *testing.T) {
	f := setupACLGroupResolvers(t)
	_, adminCtx := aclGroupUser(t, f, "scanner_status_admin", true)
	_, aliceCtx := aclGroupUser(t, f, "scanner_status_alice", false)

	status, err := f.query.ScannerStatus(adminCtx)
	require.NoError(t, err)
	require.Equal(t, &models.ScannerStatus{}, status)

	_, err = f.query.ScannerStatus(aliceCtx)
	require.Error(t, err)
	_, err = f.query.ScannerStatus(context.Background())
	require.Error(t, err)
}
