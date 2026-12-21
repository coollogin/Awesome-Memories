package authorization_test

import (
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createEnforcementMedia(t *testing.T, db *gorm.DB, albumID int, name string) models.Media {
	t.Helper()
	media := models.Media{
		Title:   name,
		Path:    "/lib/" + name,
		AlbumID: albumID,
		Type:    models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func albumIDs(albums []*models.Album) []int {
	ids := make([]int, 0, len(albums))
	for _, album := range albums {
		ids = append(ids, album.ID)
	}
	return ids
}

func mediaIDs(media []*models.Media) []int {
	ids := make([]int, 0, len(media))
	for _, item := range media {
		ids = append(ids, item.ID)
	}
	return ids
}

func TestClosedAlbumHiddenFromListsAndSearch(t *testing.T) {
	db := openACLActionsTestDB(t)
	alice := testUser(t, db, "alice", false)
	bob := testUser(t, db, "bob", false)
	admin := testUser(t, db, "admin", true)

	root := testAlbum(t, db, "root", "/lib/root", nil)
	child := testAlbum(t, db, "child", "/lib/root/child", &root)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))

	rootMedia := createEnforcementMedia(t, db, root.ID, "root photo.jpg")
	childMedia := createEnforcementMedia(t, db, child.ID, "child photo.jpg")

	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &bob.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: child.ID, UserID: &bob.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)

	aliceAlbums, err := actions.MyAlbums(db, alice, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID}, albumIDs(aliceAlbums))

	bobAlbums, err := actions.MyAlbums(db, bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID}, albumIDs(bobAlbums))

	aliceMedia, err := actions.MyMedia(db, alice, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID, childMedia.ID}, mediaIDs(aliceMedia))

	bobMedia, err := actions.MyMedia(db, bob, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID}, mediaIDs(bobMedia))

	bobSearch, err := actions.Search(db, "photo", bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID}, mediaIDs(bobSearch.Media))
	require.Empty(t, bobSearch.Albums)

	aliceSearch, err := actions.Search(db, "photo", alice, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID, childMedia.ID}, mediaIDs(aliceSearch.Media))

	adminSearch, err := actions.Search(db, "photo", admin, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID, childMedia.ID}, mediaIDs(adminSearch.Media))

	now := time.Now().UTC()
	require.NoError(t, db.Create(&[]models.MediaMetadataTag{
		{MediaID: rootMedia.ID, Value: "metaroottoken", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
		{MediaID: childMedia.ID, Value: "metachildtoken", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
	}).Error)
	require.NoError(t, db.Create(&models.MediaMetadataDescription{
		MediaID: childMedia.ID, Lang: "x-default", Text: "metachilddescription", Position: 0, Origin: "embedded_xmp", ObservedAt: now,
	}).Error)

	bobRootMetaSearch, err := actions.Search(db, "metaroottoken", bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID}, mediaIDs(bobRootMetaSearch.Media))

	bobChildMetaSearch, err := actions.Search(db, "metachildtoken", bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, bobChildMetaSearch.Media)

	bobChildDescSearch, err := actions.Search(db, "metachilddescription", bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, bobChildDescSearch.Media)

	adminChildMetaSearch, err := actions.Search(db, "metachildtoken", admin, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{childMedia.ID}, mediaIDs(adminChildMetaSearch.Media))

	adminChildDescSearch, err := actions.Search(db, "metachilddescription", admin, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{childMedia.ID}, mediaIDs(adminChildDescSearch.Media))

	bobTimeline, err := actions.MyTimeline(db, bob, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID}, mediaIDs(bobTimeline))

	_, err = actions.Album(db, bob, child.ID)
	require.EqualError(t, err, "forbidden")
	album, err := actions.Album(db, bob, root.ID)
	require.NoError(t, err)
	require.Equal(t, root.ID, album.ID)

	path, err := actions.AlbumPath(db, bob, &child)
	require.NoError(t, err)
	require.Empty(t, path)
}

func TestDenyOnChildOverridesLegacyParent(t *testing.T) {
	db := openACLActionsTestDB(t)
	alice := testUser(t, db, "alice", false)
	bob := testUser(t, db, "bob", false)

	root := testAlbum(t, db, "root", "/lib/root", nil)
	child := testAlbum(t, db, "child", "/lib/root/child", &root)
	grandchild := testAlbum(t, db, "grandchild", "/lib/root/child/grandchild", &child)
	require.NoError(t, db.Model(alice).Association("Albums").Append(&root))

	rootMedia := createEnforcementMedia(t, db, root.ID, "root.jpg")
	childMedia := createEnforcementMedia(t, db, child.ID, "child photo.jpg")
	grandchildMedia := createEnforcementMedia(t, db, grandchild.ID, "grandchild photo.jpg")

	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: child.ID, UserID: &alice.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: grandchild.ID, UserID: &alice.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &bob.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: child.ID, UserID: &bob.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)

	albums, err := actions.MyAlbums(db, alice, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, grandchild.ID}, albumIDs(albums))
	require.NotContains(t, albumIDs(albums), child.ID)

	media, err := actions.MyMedia(db, alice, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID, grandchildMedia.ID}, mediaIDs(media))
	require.NotContains(t, mediaIDs(media), childMedia.ID)

	search, err := actions.Search(db, "photo", alice, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{grandchildMedia.ID}, mediaIDs(search.Media))

	timeline, err := actions.MyTimeline(db, alice, nil, nil, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{rootMedia.ID, grandchildMedia.ID}, mediaIDs(timeline))
	require.NotContains(t, mediaIDs(timeline), childMedia.ID)

	_, err = actions.Album(db, alice, child.ID)
	require.EqualError(t, err, "forbidden")
	allowedGrandchild, err := actions.Album(db, alice, grandchild.ID)
	require.NoError(t, err)
	require.Equal(t, grandchild.ID, allowedGrandchild.ID)

	path, err := actions.AlbumPath(db, alice, &grandchild)
	require.NoError(t, err)
	require.Empty(t, path)

	bobSearch, err := actions.Search(db, "photo", bob, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, bobSearch.Albums)
	require.Empty(t, bobSearch.Media)
}

func TestMediaNestedCheck(t *testing.T) {
	db := openACLActionsTestDB(t)
	owner := testUser(t, db, "owner", false)
	reader := testUser(t, db, "reader", false)
	admin := testUser(t, db, "admin", true)

	root := testAlbum(t, db, "root", "/lib/root", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	media := createEnforcementMedia(t, db, root.ID, "photo.jpg")

	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)

	_, err := actions.SetAlbumCover(db, reader, media.ID)
	require.EqualError(t, err, "forbidden")
	_, err = actions.ResetAlbumCover(db, reader, root.ID)
	require.EqualError(t, err, "forbidden")
	_, err = actions.SetAlbumCover(db, owner, media.ID)
	require.EqualError(t, err, "forbidden")
	_, err = actions.ResetAlbumCover(db, owner, root.ID)
	require.EqualError(t, err, "forbidden")

	updated, err := actions.SetAlbumCover(db, admin, media.ID)
	require.NoError(t, err)
	require.Equal(t, media.ID, *updated.CoverID)

	require.NoError(t, db.Model(&models.AlbumACLEntry{}).
		Where("album_id = ? AND user_id = ?", root.ID, reader.ID).
		Update("allow_mask", int(authorization.PermissionRead|authorization.PermissionWrite)).Error)

	_, err = actions.SetAlbumCover(db, reader, media.ID)
	require.EqualError(t, err, "forbidden")
	_, err = actions.ResetAlbumCover(db, reader, root.ID)
	require.EqualError(t, err, "forbidden")

	reset, err := actions.ResetAlbumCover(db, admin, root.ID)
	require.NoError(t, err)
	require.Nil(t, reset.CoverID)

	_, err = actions.SetAlbumCover(db, admin, 999999)
	require.EqualError(t, err, "media not found")
	_, err = actions.ResetAlbumCover(db, admin, 999999)
	require.EqualError(t, err, "album not found")
}
