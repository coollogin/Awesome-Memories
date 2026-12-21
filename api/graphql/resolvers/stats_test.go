package resolvers

import (
	"context"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestLibraryStatsGraphQL(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	_, adminCtx := aclGroupUser(t, f, "stats_admin", true)
	_, aliceCtx := aclGroupUser(t, f, "stats_alice", false)

	empty, err := f.query.LibraryStats(adminCtx)
	require.NoError(t, err)
	require.Equal(t, &models.LibraryStats{Photos: 0, Videos: 0, Albums: 0, Users: 2}, empty)

	root := models.Album{Title: "root", Path: "/lib/stats/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/lib/stats/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	for _, media := range []models.Media{
		{Title: "one", Path: "/lib/stats/root/one.jpg", AlbumID: root.ID, DateShot: time.Now(), Type: models.MediaTypePhoto},
		{Title: "two", Path: "/lib/stats/root/two.jpg", AlbumID: root.ID, DateShot: time.Now(), Type: models.MediaTypePhoto},
		{Title: "three", Path: "/lib/stats/root/child/three.mp4", AlbumID: child.ID, DateShot: time.Now(), Type: models.MediaTypeVideo},
	} {
		require.NoError(t, db.Create(&media).Error)
	}

	stats, err := f.query.LibraryStats(adminCtx)
	require.NoError(t, err)
	require.Equal(t, &models.LibraryStats{Photos: 2, Videos: 1, Albums: 2, Users: 2}, stats)

	_, err = f.query.LibraryStats(aliceCtx)
	require.Error(t, err)
	_, err = f.query.LibraryStats(context.Background())
	require.Error(t, err)
}
