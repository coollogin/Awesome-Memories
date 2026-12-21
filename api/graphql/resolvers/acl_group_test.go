package resolvers

import (
	"context"
	"testing"

	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
)

type aclGroupFixtures struct {
	resolver *Resolver
	query    *queryResolver
	mutation *mutationResolver
	entry    *albumACLEntryResolver
	group    *groupResolver
}

func setupACLGroupResolvers(t *testing.T) aclGroupFixtures {
	t.Helper()
	db := test_utils.DatabaseTest(t)
	resolver := &Resolver{database: db}
	return aclGroupFixtures{
		resolver: resolver,
		query:    &queryResolver{Resolver: resolver},
		mutation: &mutationResolver{Resolver: resolver},
		entry:    &albumACLEntryResolver{Resolver: resolver},
		group:    &groupResolver{Resolver: resolver},
	}
}

func aclGroupUser(t *testing.T, f aclGroupFixtures, username string, admin bool) (*models.User, context.Context) {
	t.Helper()
	user, err := models.RegisterUser(f.resolver.database, username, nil, admin)
	require.NoError(t, err)
	return user, auth.AddUserToContext(context.Background(), user)
}

func effectiveByPermission(t *testing.T, items []*models.EffectiveAlbumPermission) map[models.AlbumPermission]*models.EffectiveAlbumPermission {
	t.Helper()
	result := make(map[models.AlbumPermission]*models.EffectiveAlbumPermission, len(items))
	for _, item := range items {
		result[item.Permission] = item
	}
	return result
}

func TestGroupGraphQLAdminCRUDAndMembership(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	_, adminCtx := aclGroupUser(t, f, "grp_admin", true)
	alice, aliceCtx := aclGroupUser(t, f, "grp_alice", false)
	anonCtx := context.Background()

	name := " family "
	desc := " relatives "
	group, err := f.mutation.CreateGroup(adminCtx, name, &desc)
	require.NoError(t, err)
	require.NotNil(t, group)
	require.Equal(t, "family", group.Name)
	require.NotNil(t, group.Description)
	require.Equal(t, "relatives", *group.Description)

	_, err = f.mutation.CreateGroup(adminCtx, "family", nil)
	require.Error(t, err)

	groups, err := f.query.Groups(adminCtx)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, group.ID, groups[0].ID)

	loaded, err := f.query.Group(adminCtx, group.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded)
	require.Equal(t, group.ID, loaded.ID)
	_, err = f.query.Group(adminCtx, 999999)
	require.Error(t, err)

	members, err := f.group.Members(adminCtx, group)
	require.NoError(t, err)
	require.Empty(t, members)

	added, err := f.mutation.AddUserToGroup(adminCtx, group.ID, alice.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, added.ID)
	members, err = f.group.Members(adminCtx, group)
	require.NoError(t, err)
	require.Len(t, members, 1)
	require.Equal(t, alice.ID, members[0].ID)

	_, err = f.mutation.AddUserToGroup(adminCtx, group.ID, alice.ID)
	require.Error(t, err)

	newName := "relatives"
	newDesc := "close relatives"
	updated, err := f.mutation.UpdateGroup(adminCtx, group.ID, &newName, &newDesc)
	require.NoError(t, err)
	require.Equal(t, "relatives", updated.Name)
	require.NotNil(t, updated.Description)
	require.Equal(t, "close relatives", *updated.Description)

	empty := "   "
	updated, err = f.mutation.UpdateGroup(adminCtx, group.ID, nil, &empty)
	require.NoError(t, err)
	require.Nil(t, updated.Description)

	_, err = f.mutation.UpdateGroup(adminCtx, group.ID, nil, nil)
	require.Error(t, err)

	removed, err := f.mutation.RemoveUserFromGroup(adminCtx, group.ID, alice.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, removed.ID)
	members, err = f.group.Members(adminCtx, group)
	require.NoError(t, err)
	require.Empty(t, members)

	_, err = f.mutation.RemoveUserFromGroup(adminCtx, group.ID, alice.ID)
	require.Error(t, err)

	for _, call := range []func() error{
		func() error { _, err := f.query.Groups(aliceCtx); return err },
		func() error { _, err := f.query.Group(aliceCtx, group.ID); return err },
		func() error { _, err := f.group.Members(aliceCtx, group); return err },
		func() error { _, err := f.mutation.CreateGroup(aliceCtx, "nope", nil); return err },
		func() error { _, err := f.mutation.UpdateGroup(aliceCtx, group.ID, &newName, nil); return err },
		func() error { _, err := f.mutation.DeleteGroup(aliceCtx, group.ID); return err },
		func() error { _, err := f.mutation.AddUserToGroup(aliceCtx, group.ID, alice.ID); return err },
		func() error { _, err := f.mutation.RemoveUserFromGroup(aliceCtx, group.ID, alice.ID); return err },
		func() error { _, err := f.query.Groups(anonCtx); return err },
		func() error { _, err := f.mutation.CreateGroup(anonCtx, "nope", nil); return err },
	} {
		require.Error(t, call())
	}

	_, err = f.mutation.AddUserToGroup(adminCtx, group.ID, alice.ID)
	require.NoError(t, err)
	deleted, err := f.mutation.DeleteGroup(adminCtx, group.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, deleted.ID)

	deletedMembers, err := f.group.Members(adminCtx, deleted)
	require.NoError(t, err)
	require.Len(t, deletedMembers, 1)
	require.Equal(t, alice.ID, deletedMembers[0].ID)

	_, err = f.query.Group(adminCtx, group.ID)
	require.Error(t, err)

	var remainingMembers int64
	require.NoError(t, db.Model(&models.GroupMember{}).Where("group_id = ?", group.ID).Count(&remainingMembers).Error)
	require.Zero(t, remainingMembers)
}

func TestGroupGraphQLRulesAndEffectiveExplanation(t *testing.T) {
	f := setupACLGroupResolvers(t)
	db := f.resolver.database
	_, adminCtx := aclGroupUser(t, f, "acl_grp_admin", true)
	manager, managerCtx := aclGroupUser(t, f, "acl_grp_manager", false)
	alice, aliceCtx := aclGroupUser(t, f, "acl_grp_alice", false)
	owner, ownerCtx := aclGroupUser(t, f, "acl_grp_owner", false)

	root := models.Album{Title: "root", Path: "/acl/groups/root"}
	require.NoError(t, db.Create(&root).Error)
	child := models.Album{Title: "child", Path: "/acl/groups/root/child", ParentAlbumID: &root.ID}
	require.NoError(t, db.Create(&child).Error)
	owned := models.Album{Title: "owned", Path: "/acl/groups/owned"}
	require.NoError(t, db.Create(&owned).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&owned))

	manage := []models.AlbumPermission{models.AlbumPermissionManage}
	grant, err := f.mutation.SetAlbumACL(adminCtx, root.ID, &manager.ID, nil, manage, nil)
	require.NoError(t, err)
	require.NotNil(t, grant)

	desc := "relatives"
	group, err := f.mutation.CreateGroup(adminCtx, "family", &desc)
	require.NoError(t, err)
	_, err = f.mutation.AddUserToGroup(adminCtx, group.ID, alice.ID)
	require.NoError(t, err)

	allow := []models.AlbumPermission{models.AlbumPermissionRead, models.AlbumPermissionDownload}
	_, err = f.mutation.SetAlbumACL(managerCtx, root.ID, nil, &group.ID, allow, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	entry, err := f.mutation.SetAlbumACL(adminCtx, root.ID, nil, &group.ID, allow, nil)
	require.NoError(t, err)
	require.NotNil(t, entry)
	require.Nil(t, entry.UserID)
	require.NotNil(t, entry.GroupID)
	require.Equal(t, group.ID, *entry.GroupID)

	entryUser, err := f.entry.User(adminCtx, entry)
	require.NoError(t, err)
	require.Nil(t, entryUser)
	entryGroup, err := f.entry.Group(adminCtx, entry)
	require.NoError(t, err)
	require.NotNil(t, entryGroup)
	require.Equal(t, "family", entryGroup.Name)

	_, err = f.query.AlbumACL(managerCtx, root.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	entries, err := f.query.AlbumACL(adminCtx, root.ID)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	var groupEntry *models.AlbumACLEntry
	for _, item := range entries {
		if item.GroupID != nil {
			groupEntry = item
		}
	}
	require.NotNil(t, groupEntry)
	require.NotNil(t, groupEntry.Group)
	require.Equal(t, group.ID, groupEntry.Group.ID)
	require.Nil(t, groupEntry.User)

	_, err = f.mutation.SetAlbumACL(adminCtx, root.ID, &alice.ID, &group.ID, allow, nil)
	require.Error(t, err)
	_, err = f.mutation.SetAlbumACL(adminCtx, root.ID, nil, nil, allow, nil)
	require.Error(t, err)
	_, err = f.mutation.SetAlbumACL(adminCtx, root.ID, &alice.ID, nil, []models.AlbumPermission{models.AlbumPermissionRead}, []models.AlbumPermission{models.AlbumPermissionRead})
	require.ErrorIs(t, err, actions.ErrInvalidACLMask)
	_, err = f.mutation.SetAlbumACL(aliceCtx, root.ID, nil, &group.ID, allow, nil)
	require.Error(t, err)

	effective, err := f.query.EffectiveAlbumPermissions(adminCtx, alice.ID, child.ID)
	require.NoError(t, err)
	require.Len(t, effective, 5)
	byPerm := effectiveByPermission(t, effective)

	for _, perm := range []models.AlbumPermission{models.AlbumPermissionRead, models.AlbumPermissionDownload} {
		decision := byPerm[perm]
		require.NotNil(t, decision)
		require.True(t, decision.Allowed)
		require.Equal(t, "group", decision.Source)
		require.NotNil(t, decision.RuleID)
		require.Equal(t, entry.ID, *decision.RuleID)
		require.NotNil(t, decision.GroupID)
		require.Equal(t, group.ID, *decision.GroupID)
		require.NotNil(t, decision.GroupName)
		require.Equal(t, "family", *decision.GroupName)
		require.NotNil(t, decision.RuleAlbumID)
		require.Equal(t, root.ID, *decision.RuleAlbumID)
		require.True(t, decision.Inherited)
	}

	writeDecision := byPerm[models.AlbumPermissionWrite]
	require.NotNil(t, writeDecision)
	require.False(t, writeDecision.Allowed)
	require.Equal(t, "default_deny", writeDecision.Source)
	require.Nil(t, writeDecision.RuleID)
	require.Nil(t, writeDecision.GroupID)
	require.Nil(t, writeDecision.GroupName)
	require.Nil(t, writeDecision.RuleAlbumID)
	require.False(t, writeDecision.Inherited)

	direct, err := f.mutation.SetAlbumACL(adminCtx, child.ID, &alice.ID, nil, nil, []models.AlbumPermission{models.AlbumPermissionRead})
	require.NoError(t, err)
	require.NotNil(t, direct)

	effective, err = f.query.EffectiveAlbumPermissions(adminCtx, alice.ID, child.ID)
	require.NoError(t, err)
	byPerm = effectiveByPermission(t, effective)

	readDecision := byPerm[models.AlbumPermissionRead]
	require.NotNil(t, readDecision)
	require.False(t, readDecision.Allowed)
	require.Equal(t, "direct", readDecision.Source)
	require.NotNil(t, readDecision.RuleID)
	require.Equal(t, direct.ID, *readDecision.RuleID)
	require.Nil(t, readDecision.GroupID)
	require.Nil(t, readDecision.GroupName)
	require.NotNil(t, readDecision.RuleAlbumID)
	require.Equal(t, child.ID, *readDecision.RuleAlbumID)
	require.False(t, readDecision.Inherited)

	downloadDecision := byPerm[models.AlbumPermissionDownload]
	require.NotNil(t, downloadDecision)
	require.True(t, downloadDecision.Allowed)
	require.Equal(t, "group", downloadDecision.Source)
	require.True(t, downloadDecision.Inherited)
	require.NotNil(t, downloadDecision.RuleAlbumID)
	require.Equal(t, root.ID, *downloadDecision.RuleAlbumID)

	mine, err := f.query.MyAlbumPermissions(aliceCtx, child.ID)
	require.NoError(t, err)
	require.Len(t, mine, 5)
	mineByPerm := effectiveByPermission(t, mine)
	require.False(t, mineByPerm[models.AlbumPermissionRead].Allowed)
	require.Equal(t, "direct", mineByPerm[models.AlbumPermissionRead].Source)
	require.True(t, mineByPerm[models.AlbumPermissionDownload].Allowed)
	require.Equal(t, "group", mineByPerm[models.AlbumPermissionDownload].Source)

	ownerEffective, err := f.query.MyAlbumPermissions(ownerCtx, owned.ID)
	require.NoError(t, err)
	require.Len(t, ownerEffective, 5)
	for _, decision := range ownerEffective {
		require.True(t, decision.Allowed)
		require.Equal(t, "legacy_owner", decision.Source)
		require.Nil(t, decision.RuleID)
		require.Nil(t, decision.GroupID)
		require.Nil(t, decision.GroupName)
		require.NotNil(t, decision.RuleAlbumID)
		require.Equal(t, owned.ID, *decision.RuleAlbumID)
		require.False(t, decision.Inherited)
	}

	adminEffective, err := f.query.MyAlbumPermissions(adminCtx, child.ID)
	require.NoError(t, err)
	require.Len(t, adminEffective, 5)
	for _, decision := range adminEffective {
		require.True(t, decision.Allowed)
		require.Equal(t, "system_admin", decision.Source)
		require.Nil(t, decision.RuleID)
		require.Nil(t, decision.GroupID)
		require.Nil(t, decision.GroupName)
		require.Nil(t, decision.RuleAlbumID)
		require.False(t, decision.Inherited)
	}

	ok, err := f.mutation.DeleteAlbumACL(adminCtx, child.ID, &alice.ID, nil)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = f.mutation.DeleteAlbumACL(adminCtx, child.ID, &alice.ID, nil)
	require.NoError(t, err)
	require.False(t, ok)

	deleted, err := f.mutation.DeleteGroup(adminCtx, group.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, deleted.ID)

	var remainingRules int64
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("group_id = ?", group.ID).Count(&remainingRules).Error)
	require.Zero(t, remainingRules)
}
