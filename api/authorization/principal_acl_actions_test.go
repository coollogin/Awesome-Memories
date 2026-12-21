package authorization_test

import (
	"testing"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
)

func TestListPrincipalAlbumACLScopesByPrincipalAndRequiresAdmin(t *testing.T) {
	db := openACLActionsTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	admin := testUser(t, db, "admin", true)
	alice := testUser(t, db, "alice", false)
	bob := testUser(t, db, "bob", false)
	carol := testUser(t, db, "carol", false)

	root := testAlbum(t, db, "root", "/lib/principal-acl/root", nil)
	child := testAlbum(t, db, "child", "/lib/principal-acl/root/child", &root)
	other := testAlbum(t, db, "other", "/lib/principal-acl/other", nil)

	group, err := actions.CreateGroup(db, admin, "family", nil)
	require.NoError(t, err)

	_, err = actions.SetAlbumACL(db, admin, root.ID, alice.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, admin, child.ID, alice.ID, authorization.PermissionRead|authorization.PermissionDownload, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, admin, other.ID, bob.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, admin, other.ID, nil, &group.ID, authorization.PermissionWrite, 0)
	require.NoError(t, err)

	aliceRules, err := actions.ListPrincipalAlbumACL(db, admin, &alice.ID, nil)
	require.NoError(t, err)
	require.Len(t, aliceRules, 2)
	require.Equal(t, root.ID, aliceRules[0].AlbumID)
	require.Equal(t, int(authorization.PermissionRead), aliceRules[0].AllowMask)
	require.Equal(t, child.ID, aliceRules[1].AlbumID)
	require.Equal(t, int(authorization.PermissionRead|authorization.PermissionDownload), aliceRules[1].AllowMask)
	require.NotNil(t, aliceRules[0].User)
	require.Equal(t, alice.ID, aliceRules[0].User.ID)

	groupRules, err := actions.ListPrincipalAlbumACL(db, admin, nil, &group.ID)
	require.NoError(t, err)
	require.Len(t, groupRules, 1)
	require.Equal(t, other.ID, groupRules[0].AlbumID)
	require.NotNil(t, groupRules[0].Group)
	require.Equal(t, group.ID, groupRules[0].Group.ID)

	emptyRules, err := actions.ListPrincipalAlbumACL(db, admin, &carol.ID, nil)
	require.NoError(t, err)
	require.NotNil(t, emptyRules)
	require.Empty(t, emptyRules)

	_, err = actions.ListPrincipalAlbumACL(db, nil, &alice.ID, nil)
	require.Error(t, err)
	_, err = actions.ListPrincipalAlbumACL(db, alice, &alice.ID, nil)
	require.Error(t, err)
	_, err = actions.ListPrincipalAlbumACL(db, admin, nil, nil)
	require.Error(t, err)
	_, err = actions.ListPrincipalAlbumACL(db, admin, &alice.ID, &group.ID)
	require.Error(t, err)
	_, err = actions.ListPrincipalAlbumACL(db, admin, &bob.ID, nil)
	require.NoError(t, err)
	missingUser := 999999
	_, err = actions.ListPrincipalAlbumACL(db, admin, &missingUser, nil)
	require.Error(t, err)
	missingGroup := 999999
	_, err = actions.ListPrincipalAlbumACL(db, admin, nil, &missingGroup)
	require.Error(t, err)
}
