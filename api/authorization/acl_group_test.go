package authorization

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createGroup(t *testing.T, db *gorm.DB, name string) models.Group {
	t.Helper()
	group := models.Group{Name: name}
	require.NoError(t, db.Create(&group).Error)
	return group
}

func addGroupMember(t *testing.T, db *gorm.DB, groupID, userID int) {
	t.Helper()
	require.NoError(t, db.Create(&models.GroupMember{GroupID: groupID, UserID: userID}).Error)
}

func createGroupEntry(t *testing.T, db *gorm.DB, albumID, groupID int, allow, deny Permission) models.AlbumACLEntry {
	t.Helper()
	entry := models.AlbumACLEntry{
		AlbumID:   albumID,
		GroupID:   &groupID,
		AllowMask: int(allow),
		DenyMask:  int(deny),
	}
	require.NoError(t, db.Create(&entry).Error)
	return entry
}

func decisionByPermission(t *testing.T, decisions []Decision) map[Permission]Decision {
	t.Helper()
	result := make(map[Permission]Decision, len(decisions))
	for _, decision := range decisions {
		result[decision.Permission] = decision
	}
	return result
}

func TestACLGroupDenyBeatsAllowAndMembershipChangesApply(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-conflict", nil)
	family := createGroup(t, db, "family")
	friends := createGroup(t, db, "friends")
	addGroupMember(t, db, family.ID, alice.ID)
	addGroupMember(t, db, friends.ID, alice.ID)

	allowEntry := createGroupEntry(t, db, root.ID, family.ID, PermissionRead, 0)
	denyEntry := createGroupEntry(t, db, root.ID, friends.ID, 0, PermissionRead)

	decision, err := svc.Decide(alice, root.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceGroup, decision.Source)
	require.NotNil(t, decision.RuleID)
	require.Equal(t, denyEntry.ID, *decision.RuleID)
	require.NotNil(t, decision.GroupID)
	require.Equal(t, friends.ID, *decision.GroupID)
	require.Equal(t, "friends", decision.GroupName)
	require.NotNil(t, decision.RuleAlbumID)
	require.Equal(t, root.ID, *decision.RuleAlbumID)
	require.False(t, decision.Inherited)

	require.NoError(t, db.Where("group_id = ? AND user_id = ?", friends.ID, alice.ID).Delete(&models.GroupMember{}).Error)
	decision, err = svc.Decide(alice, root.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceGroup, decision.Source)
	require.Equal(t, allowEntry.ID, *decision.RuleID)
	require.Equal(t, family.ID, *decision.GroupID)

	require.NoError(t, db.Where("group_id = ? AND user_id = ?", family.ID, alice.ID).Delete(&models.GroupMember{}).Error)
	decision, err = svc.Decide(alice, root.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDefaultDeny, decision.Source)
}

func TestACLGroupRulesInheritanceAndDirectOverride(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-tree/root", nil)
	child := createAlbum(t, db, "child", "/lib/group-tree/root/child", &root)
	grandchild := createAlbum(t, db, "grandchild", "/lib/group-tree/root/child/grandchild", &child)
	family := createGroup(t, db, "family")
	addGroupMember(t, db, family.ID, alice.ID)

	rootAllow := createGroupEntry(t, db, root.ID, family.ID, PermissionRead, 0)
	require.NotZero(t, rootAllow.ID)
	childDeny := createGroupEntry(t, db, child.ID, family.ID, 0, PermissionRead)
	grandchildAllow := createGroupEntry(t, db, grandchild.ID, family.ID, PermissionRead, 0)

	decision, err := svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceGroup, decision.Source)
	require.Equal(t, childDeny.ID, *decision.RuleID)
	require.False(t, decision.Inherited)

	decision, err = svc.Decide(alice, grandchild.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceGroup, decision.Source)
	require.Equal(t, grandchildAllow.ID, *decision.RuleID)
	require.False(t, decision.Inherited)

	directAllow := createEntry(t, db, child.ID, alice.ID, PermissionRead, 0)
	decision, err = svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)
	require.Equal(t, directAllow.ID, *decision.RuleID)
	require.Nil(t, decision.GroupID)

	directDeny := createEntry(t, db, grandchild.ID, alice.ID, 0, PermissionRead)
	decision, err = svc.Decide(alice, grandchild.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)
	require.Equal(t, directDeny.ID, *decision.RuleID)

	decision, err = svc.Decide(alice, root.ID, PermissionWrite)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDefaultDeny, decision.Source)
	require.Nil(t, decision.RuleAlbumID)
	require.Nil(t, decision.GroupID)
	require.False(t, decision.Inherited)
}

func TestACLDirectAndLegacyBeatGroupPerPermission(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-legacy", nil)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	family := createGroup(t, db, "family")
	addGroupMember(t, db, family.ID, alice.ID)
	createGroupEntry(t, db, root.ID, family.ID, 0, PermissionAll)

	decision, err := svc.Decide(alice, root.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceLegacyOwner, decision.Source)
	require.NotNil(t, decision.RuleAlbumID)

	createEntry(t, db, root.ID, alice.ID, 0, PermissionRead)
	decision, err = svc.Decide(alice, root.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)

	decision, err = svc.Decide(alice, root.ID, PermissionWrite)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceLegacyOwner, decision.Source)
}

func TestACLEffectiveExplainsGroupInheritanceAndOverride(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-effective", nil)
	child := createAlbum(t, db, "child", "/lib/group-effective/child", &root)
	grandchild := createAlbum(t, db, "grandchild", "/lib/group-effective/child/grandchild", &child)
	family := createGroup(t, db, "family")
	addGroupMember(t, db, family.ID, alice.ID)
	rootGroup := createGroupEntry(t, db, root.ID, family.ID, PermissionRead|PermissionDownload, 0)
	childDirect := createEntry(t, db, child.ID, alice.ID, 0, PermissionRead)

	effective, err := svc.Effective(alice, child.ID)
	require.NoError(t, err)
	byPerm := decisionByPermission(t, effective)

	read := byPerm[PermissionRead]
	require.False(t, read.Allowed)
	require.Equal(t, SourceDirect, read.Source)
	require.Equal(t, childDirect.ID, *read.RuleID)
	require.NotNil(t, read.RuleAlbumID)
	require.Equal(t, child.ID, *read.RuleAlbumID)
	require.False(t, read.Inherited)
	require.Nil(t, read.GroupID)

	download := byPerm[PermissionDownload]
	require.True(t, download.Allowed)
	require.Equal(t, SourceGroup, download.Source)
	require.Equal(t, rootGroup.ID, *download.RuleID)
	require.Equal(t, family.ID, *download.GroupID)
	require.Equal(t, "family", download.GroupName)
	require.NotNil(t, download.RuleAlbumID)
	require.Equal(t, root.ID, *download.RuleAlbumID)
	require.True(t, download.Inherited)

	write := byPerm[PermissionWrite]
	require.False(t, write.Allowed)
	require.Equal(t, SourceDefaultDeny, write.Source)
	require.Nil(t, write.GroupID)
	require.Nil(t, write.RuleAlbumID)
	require.False(t, write.Inherited)

	effective, err = svc.Effective(alice, grandchild.ID)
	require.NoError(t, err)
	byPerm = decisionByPermission(t, effective)
	require.Equal(t, SourceDirect, byPerm[PermissionRead].Source)
	require.True(t, byPerm[PermissionRead].Inherited)
	require.Equal(t, SourceGroup, byPerm[PermissionDownload].Source)
	require.True(t, byPerm[PermissionDownload].Inherited)
}

func TestAccessibleAlbumsWithGroupRules(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-accessible/root", nil)
	child := createAlbum(t, db, "child", "/lib/group-accessible/root/child", &root)
	grandchild := createAlbum(t, db, "grandchild", "/lib/group-accessible/root/child/grandchild", &child)
	sibling := createAlbum(t, db, "sibling", "/lib/group-accessible/root/sibling", &root)
	family := createGroup(t, db, "family")
	addGroupMember(t, db, family.ID, alice.ID)
	createGroupEntry(t, db, root.ID, family.ID, PermissionRead, 0)
	createGroupEntry(t, db, child.ID, family.ID, 0, PermissionRead)
	createGroupEntry(t, db, grandchild.ID, family.ID, PermissionRead, 0)

	ids, err := svc.AccessibleAlbumIDs(alice, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, sibling.ID, grandchild.ID}, ids)

	ids, err = svc.AccessibleAlbumIDs(alice, PermissionDownload)
	require.NoError(t, err)
	require.Empty(t, ids)

	require.NoError(t, db.Where("group_id = ? AND user_id = ?", family.ID, alice.ID).Delete(&models.GroupMember{}).Error)
	ids, err = svc.AccessibleAlbumIDs(alice, PermissionRead)
	require.NoError(t, err)
	require.Empty(t, ids)
}

func TestACLCycleTerminatesWithGroupRule(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/group-cycle/root", nil)
	child := createAlbum(t, db, "child", "/lib/group-cycle/root/child", &root)
	require.NoError(t, db.Model(&root).Update("parent_album_id", child.ID).Error)
	family := createGroup(t, db, "family")
	addGroupMember(t, db, family.ID, alice.ID)
	createGroupEntry(t, db, root.ID, family.ID, PermissionRead, 0)

	decision, err := svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceGroup, decision.Source)
	require.True(t, decision.Inherited)

	ids, err := svc.AccessibleAlbumIDs(alice, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID}, ids)
}
