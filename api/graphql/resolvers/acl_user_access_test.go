package resolvers

import (
	"context"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestUserAlbumAccessGraphQL(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	admin, adminCtx := aclGroupUser(t, f, "user_access_admin", true)
	alice, aliceCtx := aclGroupUser(t, f, "user_access_alice", false)

	root := models.Album{Title: "root", Path: "/lib/graphql-user-access/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/lib/graphql-user-access/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)

	group, err := f.mutation.CreateGroup(adminCtx, "family", nil)
	require.NoError(t, err)
	_, err = f.mutation.AddUserToGroup(adminCtx, group.ID, alice.ID)
	require.NoError(t, err)
	_, err = f.mutation.SetAlbumACL(
		adminCtx,
		root.ID,
		nil,
		&group.ID,
		[]models.AlbumPermission{models.AlbumPermissionRead},
		[]models.AlbumPermission{},
	)
	require.NoError(t, err)

	grants, err := f.query.UserAlbumAccess(adminCtx, alice.ID)
	require.NoError(t, err)
	require.Len(t, grants, 2)
	byAlbum := make(map[int]*models.AlbumAccessGrant, len(grants))
	for _, grant := range grants {
		byAlbum[grant.AlbumID] = grant
	}

	rootGrant := byAlbum[root.ID]
	require.NotNil(t, rootGrant)
	require.Equal(t, "group", rootGrant.Source)
	require.NotNil(t, rootGrant.GroupID)
	require.Equal(t, group.ID, *rootGrant.GroupID)
	require.NotNil(t, rootGrant.GroupName)
	require.Equal(t, "family", *rootGrant.GroupName)
	require.NotNil(t, rootGrant.RuleAlbumID)
	require.Equal(t, root.ID, *rootGrant.RuleAlbumID)
	require.False(t, rootGrant.Inherited)

	childGrant := byAlbum[child.ID]
	require.NotNil(t, childGrant)
	require.Equal(t, "group", childGrant.Source)
	require.NotNil(t, childGrant.RuleAlbumID)
	require.Equal(t, root.ID, *childGrant.RuleAlbumID)
	require.True(t, childGrant.Inherited)

	adminGrants, err := f.query.UserAlbumAccess(adminCtx, admin.ID)
	require.NoError(t, err)
	require.Len(t, adminGrants, 2)
	for _, grant := range adminGrants {
		require.Equal(t, "system_admin", grant.Source)
		require.False(t, grant.Inherited)
	}

	_, err = f.query.UserAlbumAccess(aliceCtx, alice.ID)
	require.Error(t, err)
	_, err = f.query.UserAlbumAccess(context.Background(), alice.ID)
	require.Error(t, err)
	_, err = f.query.UserAlbumAccess(adminCtx, 999999)
	require.Error(t, err)
}
