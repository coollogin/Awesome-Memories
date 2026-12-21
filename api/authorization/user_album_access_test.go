package authorization_test

import (
	"testing"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
)

func TestListUserAlbumAccessIncludesGroupAdminAndLegacyAccess(t *testing.T) {
	db := openACLActionsTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	admin := testUser(t, db, "admin", true)
	alice := testUser(t, db, "alice", false)
	bob := testUser(t, db, "bob", false)

	root := testAlbum(t, db, "root", "/lib/user-access/root", nil)
	child := testAlbum(t, db, "child", "/lib/user-access/root/child", &root)
	directAlbum := testAlbum(t, db, "direct", "/lib/user-access/direct", nil)
	legacyRoot := testAlbum(t, db, "legacy", "/lib/user-access/legacy", nil)
	legacyChild := testAlbum(t, db, "legacy-child", "/lib/user-access/legacy/child", &legacyRoot)

	group, err := actions.CreateGroup(db, admin, "family", nil)
	require.NoError(t, err)
	_, err = actions.AddUserToGroup(db, admin, group.ID, alice.ID)
	require.NoError(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, admin, directAlbum.ID, alice.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.UserAlbums{UserID: bob.ID, AlbumID: legacyRoot.ID}).Error)

	aliceAccess, err := actions.ListUserAlbumAccess(db, admin, alice.ID)
	require.NoError(t, err)
	aliceByAlbum := make(map[int]authorization.AlbumAccessDecision, len(aliceAccess))
	for _, item := range aliceAccess {
		aliceByAlbum[item.AlbumID] = item
	}
	require.Len(t, aliceByAlbum, 3)
	require.NotContains(t, aliceByAlbum, legacyRoot.ID)

	rootAccess := aliceByAlbum[root.ID]
	require.True(t, rootAccess.Decision.Allowed)
	require.Equal(t, authorization.SourceGroup, rootAccess.Decision.Source)
	require.NotNil(t, rootAccess.Decision.GroupID)
	require.Equal(t, group.ID, *rootAccess.Decision.GroupID)
	require.Equal(t, "family", rootAccess.Decision.GroupName)
	require.NotNil(t, rootAccess.Decision.RuleAlbumID)
	require.Equal(t, root.ID, *rootAccess.Decision.RuleAlbumID)
	require.False(t, rootAccess.Decision.Inherited)

	childAccess := aliceByAlbum[child.ID]
	require.True(t, childAccess.Decision.Allowed)
	require.Equal(t, authorization.SourceGroup, childAccess.Decision.Source)
	require.Equal(t, "family", childAccess.Decision.GroupName)
	require.NotNil(t, childAccess.Decision.RuleAlbumID)
	require.Equal(t, root.ID, *childAccess.Decision.RuleAlbumID)
	require.True(t, childAccess.Decision.Inherited)

	directAccess := aliceByAlbum[directAlbum.ID]
	require.True(t, directAccess.Decision.Allowed)
	require.Equal(t, authorization.SourceDirect, directAccess.Decision.Source)
	require.NotNil(t, directAccess.Decision.RuleAlbumID)
	require.Equal(t, directAlbum.ID, *directAccess.Decision.RuleAlbumID)
	require.False(t, directAccess.Decision.Inherited)

	bobAccess, err := actions.ListUserAlbumAccess(db, admin, bob.ID)
	require.NoError(t, err)
	bobByAlbum := make(map[int]authorization.AlbumAccessDecision, len(bobAccess))
	for _, item := range bobAccess {
		bobByAlbum[item.AlbumID] = item
	}
	require.Len(t, bobByAlbum, 2)
	require.Equal(t, authorization.SourceLegacyOwner, bobByAlbum[legacyRoot.ID].Decision.Source)
	require.False(t, bobByAlbum[legacyRoot.ID].Decision.Inherited)
	require.Equal(t, authorization.SourceLegacyOwner, bobByAlbum[legacyChild.ID].Decision.Source)
	require.True(t, bobByAlbum[legacyChild.ID].Decision.Inherited)
	require.NotNil(t, bobByAlbum[legacyChild.ID].Decision.RuleAlbumID)
	require.Equal(t, legacyRoot.ID, *bobByAlbum[legacyChild.ID].Decision.RuleAlbumID)

	adminAccess, err := actions.ListUserAlbumAccess(db, admin, admin.ID)
	require.NoError(t, err)
	require.Len(t, adminAccess, 5)
	for _, item := range adminAccess {
		require.True(t, item.Decision.Allowed)
		require.Equal(t, authorization.SourceSystemAdmin, item.Decision.Source)
		require.False(t, item.Decision.Inherited)
	}

	_, err = actions.ListUserAlbumAccess(db, alice, alice.ID)
	require.Error(t, err)
	_, err = actions.ListUserAlbumAccess(db, nil, alice.ID)
	require.Error(t, err)
	_, err = actions.ListUserAlbumAccess(db, admin, 999999)
	require.Error(t, err)
}
