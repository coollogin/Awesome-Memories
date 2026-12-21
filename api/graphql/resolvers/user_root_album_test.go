package resolvers

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestUserRemoveRootAlbumRemovesRootRelationWithoutChildRelations(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	admin, adminCtx := aclGroupUser(t, f, "root_remove_admin", true)
	dima, _ := aclGroupUser(t, f, "root_remove_dima", false)

	root := models.Album{Title: "root", Path: "/lib/root-remove/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{
		Title:         "child",
		Path:          "/lib/root-remove/root/child",
		ParentAlbumID: &root.ID,
	}
	require.NoError(t, db.Create(&child).Error)

	require.NoError(t, db.Create(&models.UserAlbums{UserID: admin.ID, AlbumID: root.ID}).Error)
	require.NoError(t, db.Create(&models.UserAlbums{UserID: dima.ID, AlbumID: root.ID}).Error)

	_, err := f.mutation.UserRemoveRootAlbum(adminCtx, dima.ID, root.ID)
	require.NoError(t, err)

	var relationCount int64
	require.NoError(t, db.Model(&models.UserAlbums{}).
		Where("user_id = ? AND album_id = ?", dima.ID, root.ID).
		Count(&relationCount).Error)
	require.Zero(t, relationCount)

	var albumCount int64
	require.NoError(t, db.Model(&models.Album{}).
		Where("id IN ?", []int{root.ID, child.ID}).
		Count(&albumCount).Error)
	require.Equal(t, int64(2), albumCount)
}
