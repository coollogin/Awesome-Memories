package authorization_test

import (
	"strings"
	"testing"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
)

func TestGroupActionsAdminCRUDAndAudit(t *testing.T) {
	db := openACLActionsTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	admin := testUser(t, db, "admin", true)
	alice := testUser(t, db, "alice", false)

	group, err := actions.CreateGroup(db, admin, "  family  ", strPtr(" relatives "))
	require.NoError(t, err)
	require.NotNil(t, group)
	require.Equal(t, "family", group.Name)
	require.NotNil(t, group.Description)
	require.Equal(t, "relatives", *group.Description)

	var auditCount int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "group.create").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	_, err = actions.CreateGroup(db, admin, "family", nil)
	require.Error(t, err)
	_, err = actions.CreateGroup(db, admin, "   ", nil)
	require.Error(t, err)
	_, err = actions.CreateGroup(db, admin, strings.Repeat("x", 129), nil)
	require.Error(t, err)
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "group.create").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	groups, err := actions.ListGroups(db, admin)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	loaded, err := actions.GetGroup(db, admin, group.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, loaded.ID)

	newName := "relatives"
	updated, err := actions.UpdateGroup(db, admin, group.ID, &newName, nil)
	require.NoError(t, err)
	require.Equal(t, "relatives", updated.Name)
	require.NotNil(t, updated.Description)
	require.Equal(t, "relatives", *updated.Description)

	empty := "  "
	updated, err = actions.UpdateGroup(db, admin, group.ID, nil, &empty)
	require.NoError(t, err)
	require.Nil(t, updated.Description)

	_, err = actions.UpdateGroup(db, admin, group.ID, nil, nil)
	require.Error(t, err)
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "group.update").Count(&auditCount).Error)
	require.Equal(t, int64(2), auditCount)

	members, err := actions.ListGroupMembers(db, admin, group.ID)
	require.NoError(t, err)
	require.Empty(t, members)

	withMember, err := actions.AddUserToGroup(db, admin, group.ID, alice.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, withMember.ID)
	members, err = actions.ListGroupMembers(db, admin, group.ID)
	require.NoError(t, err)
	require.Len(t, members, 1)
	require.Equal(t, alice.ID, members[0].ID)

	_, err = actions.AddUserToGroup(db, admin, group.ID, alice.ID)
	require.Error(t, err)
	_, err = actions.AddUserToGroup(db, admin, group.ID, 999999)
	require.Error(t, err)
	_, err = actions.AddUserToGroup(db, admin, 999999, alice.ID)
	require.Error(t, err)

	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "group.member.add").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	_, err = actions.RemoveUserFromGroup(db, admin, group.ID, alice.ID)
	require.NoError(t, err)
	_, err = actions.RemoveUserFromGroup(db, admin, group.ID, alice.ID)
	require.Error(t, err)
	members, err = actions.ListGroupMembers(db, admin, group.ID)
	require.NoError(t, err)
	require.Empty(t, members)

	for _, call := range []func() error{
		func() error { _, err := actions.ListGroups(db, alice); return err },
		func() error { _, err := actions.GetGroup(db, alice, group.ID); return err },
		func() error { _, err := actions.ListGroupMembers(db, alice, group.ID); return err },
		func() error { _, err := actions.CreateGroup(db, alice, "nope", nil); return err },
		func() error { _, err := actions.UpdateGroup(db, alice, group.ID, &newName, nil); return err },
		func() error { _, err := actions.DeleteGroup(db, alice, group.ID); return err },
		func() error { _, err := actions.AddUserToGroup(db, alice, group.ID, alice.ID); return err },
		func() error { _, err := actions.RemoveUserFromGroup(db, alice, group.ID, alice.ID); return err },
		func() error { _, err := actions.ListGroups(db, nil); return err },
	} {
		require.Error(t, call())
	}

	deleted, err := actions.DeleteGroup(db, admin, group.ID)
	require.NoError(t, err)
	require.Equal(t, group.ID, deleted.ID)
	_, err = actions.GetGroup(db, admin, group.ID)
	require.Error(t, err)
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "group.delete").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	var details models.AuditEvent
	require.NoError(t, db.Where("action = ?", "group.delete").First(&details).Error)
	require.Contains(t, details.Details, "member_count")
	require.Contains(t, details.Details, "rule_count")
}

func TestGroupACLRulesPermissionsAndCascades(t *testing.T) {
	db := openACLActionsTestDB(t)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	admin := testUser(t, db, "admin", true)
	manager := testUser(t, db, "manager", false)
	alice := testUser(t, db, "alice", false)
	carol := testUser(t, db, "carol", false)
	root := testAlbum(t, db, "root", "/lib/group-acl/root", nil)
	child := testAlbum(t, db, "child", "/lib/group-acl/root/child", &root)

	_, err := actions.SetAlbumACL(db, admin, root.ID, manager.ID, authorization.PermissionManage, 0)
	require.NoError(t, err)
	group, err := actions.CreateGroup(db, admin, "family", nil)
	require.NoError(t, err)
	_, err = actions.AddUserToGroup(db, admin, group.ID, alice.ID)
	require.NoError(t, err)

	entry, err := actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	require.NotNil(t, entry)
	require.Nil(t, entry.UserID)
	require.NotNil(t, entry.GroupID)
	require.Equal(t, group.ID, *entry.GroupID)
	require.NotNil(t, entry.Group)
	require.Equal(t, "family", entry.Group.Name)

	effective, err := actions.EffectiveAlbumPermissions(db, admin, alice.ID, child.ID)
	require.NoError(t, err)
	byPerm := map[authorization.Permission]authorization.Decision{}
	for _, decision := range effective {
		byPerm[decision.Permission] = decision
	}
	readDecision := byPerm[authorization.PermissionRead]
	require.True(t, readDecision.Allowed)
	require.Equal(t, authorization.SourceGroup, readDecision.Source)
	require.NotNil(t, readDecision.GroupID)
	require.Equal(t, group.ID, *readDecision.GroupID)
	require.NotNil(t, readDecision.RuleAlbumID)
	require.Equal(t, root.ID, *readDecision.RuleAlbumID)
	require.True(t, readDecision.Inherited)

	_, err = actions.ListAlbumACL(db, manager, root.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	entries, err := actions.ListAlbumACL(db, admin, root.ID)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	var groupEntry *models.AlbumACLEntry
	var userEntry *models.AlbumACLEntry
	for _, item := range entries {
		if item.GroupID != nil {
			groupEntry = item
		}
		if item.UserID != nil {
			userEntry = item
		}
	}
	require.NotNil(t, groupEntry)
	require.NotNil(t, groupEntry.Group)
	require.Equal(t, group.ID, groupEntry.Group.ID)
	require.NotNil(t, userEntry)
	require.Equal(t, manager.ID, *userEntry.UserID)

	_, err = actions.ListAlbumACL(db, alice, root.ID)
	require.Error(t, err)

	_, err = actions.SetAlbumACLPrincipal(db, manager, root.ID, nil, &group.ID, authorization.PermissionWrite, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	updated, err := actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, authorization.PermissionWrite, 0)
	require.NoError(t, err)
	require.Equal(t, entry.ID, updated.ID)
	require.Equal(t, int(authorization.PermissionWrite), updated.AllowMask)

	allowed, err := actions.MyAlbumPermissions(db, alice, child.ID)
	require.NoError(t, err)
	for _, decision := range allowed {
		if decision.Permission == authorization.PermissionRead {
			require.False(t, decision.Allowed)
		}
		if decision.Permission == authorization.PermissionWrite {
			require.True(t, decision.Allowed)
			require.Equal(t, authorization.SourceGroup, decision.Source)
		}
	}

	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, &manager.ID, &group.ID, authorization.PermissionRead, 0)
	require.Error(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, nil, authorization.PermissionRead, 0)
	require.Error(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, authorization.PermissionRead, authorization.PermissionRead)
	require.ErrorIs(t, err, actions.ErrInvalidACLMask)
	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, intPtr(999999), authorization.PermissionRead, 0)
	require.Error(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, alice, root.ID, nil, &group.ID, authorization.PermissionRead, 0)
	require.Error(t, err)

	var setAudit models.AuditEvent
	require.NoError(t, db.Where("action = ? AND details LIKE ?", "acl.set", `%"principal_type":"group"%`).Order("id DESC").First(&setAudit).Error)
	require.Contains(t, setAudit.Details, `"group_id"`)
	var bypassCount int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "admin.bypass").Count(&bypassCount).Error)
	require.Equal(t, int64(3), bypassCount)

	cleared, err := actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, 0, 0)
	require.NoError(t, err)
	require.Nil(t, cleared)
	deleted, err := actions.DeleteAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID)
	require.NoError(t, err)
	require.False(t, deleted)

	recreated, err := actions.SetAlbumACLPrincipal(db, admin, root.ID, nil, &group.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	require.NotNil(t, recreated)
	secondGroup, err := actions.CreateGroup(db, admin, "friends", nil)
	require.NoError(t, err)
	_, err = actions.AddUserToGroup(db, admin, secondGroup.ID, alice.ID)
	require.NoError(t, err)
	_, err = actions.AddUserToGroup(db, admin, secondGroup.ID, carol.ID)
	require.NoError(t, err)
	_, err = actions.SetAlbumACLPrincipal(db, admin, root.ID, &alice.ID, nil, authorization.PermissionDownload, 0)
	require.NoError(t, err)

	_, err = actions.DeleteGroup(db, admin, group.ID)
	require.NoError(t, err)
	var remainingGroupRules int64
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("group_id = ?", group.ID).Count(&remainingGroupRules).Error)
	require.Zero(t, remainingGroupRules)
	var remainingMembers int64
	require.NoError(t, db.Model(&models.GroupMember{}).Where("group_id = ?", group.ID).Count(&remainingMembers).Error)
	require.Zero(t, remainingMembers)

	_, err = actions.DeleteGroup(db, admin, secondGroup.ID)
	require.NoError(t, err)
	_, err = actions.DeleteUser(db, alice.ID)
	require.NoError(t, err)
	require.NoError(t, db.Model(&models.GroupMember{}).Where("user_id = ?", alice.ID).Count(&remainingMembers).Error)
	require.Zero(t, remainingMembers)
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("user_id = ?", alice.ID).Count(&remainingGroupRules).Error)
	require.Zero(t, remainingGroupRules)
}

func strPtr(value string) *string {
	return &value
}

func intPtr(value int) *int {
	return &value
}
