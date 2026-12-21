package authorization_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openACLActionsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:acl_actions_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	return db
}

func testUser(t *testing.T, db *gorm.DB, username string, admin bool) *models.User {
	t.Helper()
	user := &models.User{Username: username, Admin: admin}
	require.NoError(t, db.Create(user).Error)
	return user
}

func testAlbum(t *testing.T, db *gorm.DB, title, path string, parent *models.Album) models.Album {
	t.Helper()
	album := models.Album{Title: title, Path: path}
	if parent != nil {
		album.ParentAlbumID = &parent.ID
	}
	require.NoError(t, db.Create(&album).Error)
	return album
}

func TestACLActionsAPIAndPermissions(t *testing.T) {
	db := openACLActionsTestDB(t)
	admin := testUser(t, db, "admin", true)
	alice := testUser(t, db, "alice", false)
	bob := testUser(t, db, "bob", false)
	carol := testUser(t, db, "carol", false)
	root := testAlbum(t, db, "root", "/lib/root", nil)
	child := testAlbum(t, db, "child", "/lib/root/child", &root)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))

	readOnlyEntry, err := actions.SetAlbumACL(db, admin, root.ID, bob.ID,
		authorization.PermissionRead, 0)
	require.NoError(t, err)
	require.NotNil(t, readOnlyEntry)
	require.Equal(t, []string{"read"}, authorization.Permission(readOnlyEntry.AllowMask).Names())

	var auditCount int64
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "acl.set").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	entries, err := actions.ListAlbumACL(db, admin, root.ID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, bob.ID, *entries[0].UserID)
	require.Equal(t, []models.AlbumPermission{models.AlbumPermission("read")},
		permissionNamesForTest(entries[0].AllowMask))

	effective, err := actions.EffectiveAlbumPermissions(db, admin, bob.ID, child.ID)
	require.NoError(t, err)
	byPerm := map[authorization.Permission]authorization.Decision{}
	for _, item := range effective {
		byPerm[item.Permission] = item
	}
	require.True(t, byPerm[authorization.PermissionRead].Allowed)
	require.Equal(t, authorization.SourceDirect, byPerm[authorization.PermissionRead].Source)
	require.NotNil(t, byPerm[authorization.PermissionRead].RuleID)
	require.False(t, byPerm[authorization.PermissionWrite].Allowed)
	require.Equal(t, authorization.SourceDefaultDeny, byPerm[authorization.PermissionWrite].Source)

	myPermissions, err := actions.MyAlbumPermissions(db, bob, child.ID)
	require.NoError(t, err)
	require.Len(t, myPermissions, 5)

	_, err = actions.SetAlbumACL(db, bob, root.ID, carol.ID,
		authorization.PermissionRead, 0)
	require.Error(t, err)

	_, err = actions.SetAlbumACL(db, admin, root.ID, bob.ID,
		authorization.PermissionRead, authorization.PermissionRead)
	require.ErrorIs(t, err, actions.ErrInvalidACLMask)
	require.NoError(t, db.Model(&models.AuditEvent{}).Where("action = ?", "acl.set").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)

	_, err = actions.SetAlbumACL(db, admin, root.ID, bob.ID,
		authorization.Permission(64), 0)
	require.ErrorIs(t, err, actions.ErrInvalidACLMask)

	_, err = actions.SetAlbumACL(db, admin, root.ID, 999999,
		authorization.PermissionRead, 0)
	require.Error(t, err)

	_, err = actions.SetAlbumACL(db, admin, root.ID, bob.ID,
		authorization.PermissionRead|authorization.PermissionManage, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, bob, root.ID, carol.ID,
		authorization.PermissionWrite, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	carolEntry, err := actions.SetAlbumACL(db, admin, root.ID, carol.ID,
		authorization.PermissionWrite, 0)
	require.NoError(t, err)
	require.NotNil(t, carolEntry)

	_, err = actions.SetAlbumACL(db, alice, root.ID, carol.ID,
		authorization.PermissionRead, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	cleared, err := actions.SetAlbumACL(db, admin, root.ID, carol.ID, 0, 0)
	require.NoError(t, err)
	require.Nil(t, cleared)

	entries, err = actions.ListAlbumACL(db, admin, root.ID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, bob.ID, *entries[0].UserID)

	_, err = actions.DeleteAlbumACL(db, alice, root.ID, carol.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	deleted, err := actions.DeleteAlbumACL(db, admin, root.ID, carol.ID)
	require.NoError(t, err)
	require.False(t, deleted)

	_, err = actions.ListAlbumACL(db, bob, child.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	entries, err = actions.ListAlbumACL(db, admin, child.ID)
	require.NoError(t, err)
	require.Empty(t, entries)

	_, err = actions.ListAlbumACL(db, bob, root.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	_, err = actions.EffectiveAlbumPermissions(db, bob, alice.ID, root.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")
}

func permissionNamesForTest(mask int) []models.AlbumPermission {
	names := authorization.Permission(mask).Names()
	result := make([]models.AlbumPermission, 0, len(names))
	for _, name := range names {
		result = append(result, models.AlbumPermission(name))
	}
	return result
}
