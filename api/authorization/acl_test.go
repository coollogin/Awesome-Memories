package authorization

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createAlbum(t *testing.T, db *gorm.DB, title, path string, parent *models.Album) models.Album {
	t.Helper()
	album := models.Album{Title: title, Path: path}
	if parent != nil {
		album.ParentAlbumID = &parent.ID
	}
	require.NoError(t, db.Create(&album).Error)
	return album
}

func createEntry(t *testing.T, db *gorm.DB, albumID, userID int, allow, deny Permission) models.AlbumACLEntry {
	t.Helper()
	entry := models.AlbumACLEntry{
		AlbumID:   albumID,
		UserID:    &userID,
		AllowMask: int(allow),
		DenyMask:  int(deny),
	}
	require.NoError(t, db.Create(&entry).Error)
	return entry
}

func TestPermissionParsing(t *testing.T) {
	all, err := ParsePermissions([]string{"read", "download", "share", "manage", "write"})
	require.NoError(t, err)
	require.Equal(t, PermissionAll, all)
	require.Equal(t, []string{"read", "download", "write", "share", "manage"}, all.Names())

	_, err = ParsePermissions([]string{"read", "admin"})
	require.ErrorIs(t, err, ErrUnknownPermission)

	require.False(t, Permission(0).Valid())
	require.False(t, Permission(1<<7).Valid())
	require.True(t, PermissionAll.Valid())
	require.True(t, PermissionAll.Has(PermissionRead|PermissionManage))
	require.False(t, PermissionRead.Has(0))
	require.False(t, PermissionRead.Has(PermissionWrite))
}

func TestACLDirectNearestRuleAndIndependentPermissions(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	bob := createUser(t, db, "bob", false)
	svc := NewService(db)

	root := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	child := createAlbum(t, db, "child", "/lib/root/child", &root)
	grandchild := createAlbum(t, db, "grandchild", "/lib/root/child/grandchild", &child)
	sibling := createAlbum(t, db, "sibling", "/lib/root/sibling", &root)

	decision, err := svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceLegacyOwner, decision.Source)

	denyEntry := createEntry(t, db, child.ID, alice.ID, 0, PermissionRead)

	decision, err = svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)
	require.NotNil(t, decision.RuleID)
	require.Equal(t, denyEntry.ID, *decision.RuleID)

	decision, err = svc.Decide(alice, child.ID, PermissionDownload)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceLegacyOwner, decision.Source)

	decision, err = svc.Decide(alice, grandchild.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)

	createEntry(t, db, grandchild.ID, alice.ID, PermissionRead, 0)
	decision, err = svc.Decide(alice, grandchild.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceDirect, decision.Source)

	createEntry(t, db, sibling.ID, bob.ID, PermissionManage, 0)
	decision, err = svc.Decide(bob, sibling.ID, PermissionManage)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	decision, err = svc.Decide(bob, child.ID, PermissionManage)
	require.NoError(t, err)
	require.False(t, decision.Allowed)

	decision, err = svc.Decide(bob, root.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceDefaultDeny, decision.Source)

	decision, err = svc.Decide(nil, root.ID, PermissionRead)
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, SourceAnonymous, decision.Source)
}

func TestACLDirectOverridesLegacyPerPermission(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	child := createAlbum(t, db, "child", "/lib/root/child", &root)
	createEntry(t, db, root.ID, alice.ID, PermissionDownload, PermissionRead)

	effective, err := svc.Effective(alice, child.ID)
	require.NoError(t, err)
	byPerm := map[Permission]Decision{}
	for _, decision := range effective {
		byPerm[decision.Permission] = decision
	}
	require.False(t, byPerm[PermissionRead].Allowed)
	require.Equal(t, SourceDirect, byPerm[PermissionRead].Source)
	require.True(t, byPerm[PermissionDownload].Allowed)
	require.Equal(t, SourceDirect, byPerm[PermissionDownload].Source)
	require.True(t, byPerm[PermissionWrite].Allowed)
	require.Equal(t, SourceLegacyOwner, byPerm[PermissionWrite].Source)
}

func TestACLAdminBypass(t *testing.T) {
	db := openTestDB(t)
	admin := createUser(t, db, "admin", true)
	svc := NewService(db)
	album := createAlbum(t, db, "root", "/lib/root", nil)
	createEntry(t, db, album.ID, admin.ID, 0, PermissionAll)

	decision, err := svc.Decide(admin, album.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, SourceSystemAdmin, decision.Source)

	effective, err := svc.Effective(admin, album.ID)
	require.NoError(t, err)
	require.Len(t, effective, 5)
	for _, item := range effective {
		require.True(t, item.Allowed)
		require.Equal(t, SourceSystemAdmin, item.Source)
	}
}

func TestACLCycleTerminates(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	child := createAlbum(t, db, "child", "/lib/root/child", &root)
	require.NoError(t, db.Model(&root).Update("parent_album_id", child.ID).Error)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, err := svc.Decide(alice, child.ID, PermissionRead)
		require.NoError(t, err)
	}()
	<-done

	decision, err := svc.Decide(alice, child.ID, PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
}

func TestACLDatabaseErrorFailsClosed(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	album := createAlbum(t, db, "root", "/lib/root", nil)
	svc := NewService(db)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	allowed, err := svc.Can(alice, album.ID, PermissionRead)
	require.Error(t, err)
	require.False(t, allowed)
}

func TestACLUnknownPermissionFailsClosed(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	admin := createUser(t, db, "admin", true)
	album := createAlbum(t, db, "root", "/lib/root", nil)
	svc := NewService(db)

	for _, user := range []*models.User{alice, admin} {
		decision, err := svc.Decide(user, album.ID, Permission(1<<7))
		require.ErrorIs(t, err, ErrUnknownPermission)
		require.False(t, decision.Allowed)
	}
}

func TestAccessibleAlbumsWithACL(t *testing.T) {
	db := openTestDB(t)
	alice := createUser(t, db, "alice", false)
	admin := createUser(t, db, "admin", true)
	svc := NewService(db)
	root := createAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))
	child := createAlbum(t, db, "child", "/lib/root/child", &root)
	grandchild := createAlbum(t, db, "grandchild", "/lib/root/child/grandchild", &child)
	sibling := createAlbum(t, db, "sibling", "/lib/root/sibling", &root)
	foreign := createAlbum(t, db, "foreign", "/lib/foreign", nil)
	createEntry(t, db, child.ID, alice.ID, 0, PermissionRead)

	count := 0
	origLogger := db.Logger
	db.Logger = countingLogger{Interface: origLogger, count: &count}
	defer func() { db.Logger = origLogger }()

	count = 0
	ids, err := svc.AccessibleAlbumIDs(alice, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, sibling.ID}, ids)
	require.LessOrEqual(t, count, 4)

	count = 0
	roots, err := svc.AccessibleTopLevelAlbums(alice, PermissionRead)
	require.NoError(t, err)
	require.Equal(t, []int{root.ID}, albumIDs(roots))
	require.LessOrEqual(t, count, 4)

	createEntry(t, db, grandchild.ID, alice.ID, PermissionRead, 0)
	ids, err = svc.AccessibleAlbumIDs(alice, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, sibling.ID, grandchild.ID}, ids)
	roots, err = svc.AccessibleTopLevelAlbums(alice, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, grandchild.ID}, albumIDs(roots))

	count = 0
	ids, err = svc.AccessibleAlbumIDs(admin, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID, grandchild.ID, sibling.ID, foreign.ID}, ids)
	require.Equal(t, 1, count)

	count = 0
	roots, err = svc.AccessibleTopLevelAlbums(admin, PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, foreign.ID}, albumIDs(roots))
	require.Equal(t, 1, count)

	media := models.Media{Path: "/lib/root/child/x.jpg", AlbumID: child.ID, Type: models.MediaTypePhoto}
	allowed, err := svc.CanMedia(alice, &media, PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)
	restricted := svc.RestrictMediaQuery(db.Model(&models.Media{}), alice, PermissionRead)
	var found []models.Media
	require.NoError(t, restricted.Find(&found).Error)
	require.Empty(t, found)
}
