package resolvers

import (
	"context"
	"testing"

	api "github.com/photoview/photoview/api/graphql"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestPrincipalAlbumACLGraphQL(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	_, adminCtx := aclGroupUser(t, f, "principal_admin", true)
	alice, aliceCtx := aclGroupUser(t, f, "principal_alice", false)
	bob, _ := aclGroupUser(t, f, "principal_bob", false)
	carol, _ := aclGroupUser(t, f, "principal_carol", false)

	root := models.Album{Title: "root", Path: "/lib/graphql-principal/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/lib/graphql-principal/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	require.NotNil(t, child.ParentAlbumID)
	require.Equal(t, root.ID, *child.ParentAlbumID)

	aliceRule, err := f.mutation.SetAlbumACL(adminCtx, root.ID, &alice.ID, nil, []models.AlbumPermission{models.AlbumPermissionRead}, []models.AlbumPermission{})
	require.NoError(t, err)
	require.NotNil(t, aliceRule)
	_, err = f.mutation.SetAlbumACL(adminCtx, root.ID, &bob.ID, nil, []models.AlbumPermission{models.AlbumPermissionRead}, []models.AlbumPermission{})
	require.NoError(t, err)

	group, err := f.mutation.CreateGroup(adminCtx, "family", nil)
	require.NoError(t, err)
	groupAllow := []models.AlbumPermission{models.AlbumPermissionRead, models.AlbumPermissionDownload}
	_, err = f.mutation.SetAlbumACL(adminCtx, child.ID, nil, &group.ID, groupAllow, []models.AlbumPermission{})
	require.NoError(t, err)

	rules, err := f.query.PrincipalAlbumACL(adminCtx, &alice.ID, nil)
	require.NoError(t, err)
	require.Len(t, rules, 1)
	require.Equal(t, root.ID, rules[0].AlbumID)
	require.NotNil(t, rules[0].UserID)
	require.Equal(t, alice.ID, *rules[0].UserID)

	groupRules, err := f.query.PrincipalAlbumACL(adminCtx, nil, &group.ID)
	require.NoError(t, err)
	require.Len(t, groupRules, 1)
	require.Equal(t, child.ID, groupRules[0].AlbumID)
	require.NotNil(t, groupRules[0].GroupID)
	require.Equal(t, group.ID, *groupRules[0].GroupID)

	deleted, err := f.mutation.DeleteAlbumACL(adminCtx, root.ID, &bob.ID, nil)
	require.NoError(t, err)
	require.True(t, deleted)
	bobRules, err := f.query.PrincipalAlbumACL(adminCtx, &bob.ID, nil)
	require.NoError(t, err)
	require.NotNil(t, bobRules)
	require.Empty(t, bobRules)

	emptyRules, err := f.query.PrincipalAlbumACL(adminCtx, &carol.ID, nil)
	require.NoError(t, err)
	require.NotNil(t, emptyRules)
	require.Empty(t, emptyRules)

	_, err = f.query.PrincipalAlbumACL(aliceCtx, &alice.ID, nil)
	require.Error(t, err)
	_, err = f.query.PrincipalAlbumACL(context.Background(), &alice.ID, nil)
	require.Error(t, err)
	_, err = f.query.PrincipalAlbumACL(adminCtx, nil, nil)
	require.Error(t, err)
	_, err = f.query.PrincipalAlbumACL(adminCtx, &alice.ID, &group.ID)
	require.Error(t, err)
	missing := 999999
	_, err = f.query.PrincipalAlbumACL(adminCtx, &missing, nil)
	require.Error(t, err)
}

func TestPrincipalAlbumACLRequiresAdminDirective(t *testing.T) {
	f := setupACLGroupResolvers(t)
	_, adminCtx := aclGroupUser(t, f, "principal_directive_admin", true)
	_, aliceCtx := aclGroupUser(t, f, "principal_directive_alice", false)

	_, err := api.IsAdmin(adminCtx, nil, func(ctx context.Context) (interface{}, error) { return "ok", nil })
	require.NoError(t, err)
	_, err = api.IsAdmin(aliceCtx, nil, func(ctx context.Context) (interface{}, error) { return "ok", nil })
	require.Error(t, err)
}
