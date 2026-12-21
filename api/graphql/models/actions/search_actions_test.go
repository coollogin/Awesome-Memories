package actions_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSearch(t *testing.T) {
	db := test_utils.DatabaseTest(t)

	user, err := models.RegisterUser(db, "user", nil, true)
	assert.NoError(t, err)

	rootAlbum := models.Album{
		Title: "root_album",
		Path:  "/media/",
	}

	assert.NoError(t, db.Create(&rootAlbum).Error)
	assert.NoError(t, db.Model(&rootAlbum).Association("Owners").Append(user))

	type Result struct {
		ID      int
		UserID  int
		AlbumID int
	}

	mediaTitles := []string{
		"SOME_IMAGE.jpg",
		"imageA.jpg",
		"imageB.jpg",
		"imageC.jpg",
		"movie.mp4",
		"person.png",
		"123.png",
		"ABC.gif",
		"dog.mov",
		"cat.mov",
		"IMG_3255.JPG",
		"IMG_5532.JPG",
		"IMG_5533.JPG",
		"IMG_5534.JPG",
		"IMG_5535.JPG",
		"IMG_5536.JPG",
	}

	for _, mediaTitle := range mediaTitles {
		image := models.Media{
			Title:   mediaTitle,
			Path:    fmt.Sprintf("/media/%s", mediaTitle),
			AlbumID: rootAlbum.ID,
		}
		assert.NoError(t, db.Create(&image).Error)
	}

	type SearchTest = struct {
		query      string
		userID     int
		limitMedia *int
		limitAlbum *int

		expectedMediaCount int
		expectedAlbumCount int
	}

	searchTests := []SearchTest{
		{
			query:              "image",
			userID:             user.ID,
			expectedMediaCount: 4,
			expectedAlbumCount: 0,
		},
		{
			query:              "g",
			userID:             user.ID,
			expectedMediaCount: 10,
			expectedAlbumCount: 0,
		},
		{
			query:              "media",
			userID:             user.ID,
			expectedMediaCount: 10,
			expectedAlbumCount: 1,
		},
	}

	for _, test := range searchTests {
		t.Run(fmt.Sprintf("Search query: '%s'", test.query), func(t *testing.T) {
			result, err := actions.Search(db, test.query, user, test.limitMedia, test.limitAlbum, nil, nil, nil)
			assert.NoError(t, err)

			assert.Equal(t, result.Query, test.query)
			assert.Len(t, result.Albums, test.expectedAlbumCount)
			assert.Len(t, result.Media, test.expectedMediaCount)
		})
	}
}

func createMetadataSearchMedia(t *testing.T, db *gorm.DB, albumID int, title, path string) models.Media {
	t.Helper()
	media := models.Media{
		Title:    title,
		Path:     path,
		AlbumID:  albumID,
		DateShot: time.Now().UTC(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func TestSearchMatchesCanonicalMetadataUnderReadACL(t *testing.T) {
	db := openMetadataActionsTestDB(t)
	owner := &models.User{Username: "search_owner"}
	reader := &models.User{Username: "search_reader"}
	denied := &models.User{Username: "search_denied"}
	admin := &models.User{Username: "search_admin", Admin: true}
	for _, user := range []*models.User{owner, reader, denied, admin} {
		require.NoError(t, db.Create(user).Error)
	}

	album := models.Album{Title: "root", Path: "/lib/search"}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)

	titleMedia := createMetadataSearchMedia(t, db, album.ID, "sunset.jpg", "/lib/search/title.jpg")
	pathMedia := createMetadataSearchMedia(t, db, album.ID, "img-path.jpg", "/lib/search/sunset/folder.jpg")
	tagMedia := createMetadataSearchMedia(t, db, album.ID, "img-tag.jpg", "/lib/search/tag.jpg")
	bothMedia := createMetadataSearchMedia(t, db, album.ID, "img-both.jpg", "/lib/search/both.jpg")
	descMedia := createMetadataSearchMedia(t, db, album.ID, "img-desc.jpg", "/lib/search/desc.jpg")
	unrelatedMedia := createMetadataSearchMedia(t, db, album.ID, "other.jpg", "/lib/search/other.jpg")

	now := time.Now().UTC()
	require.NoError(t, db.Create(&[]models.MediaMetadataTag{
		{MediaID: tagMedia.ID, Value: "SunsetTag", Position: 0, Origin: "user_edit", ObservedAt: now},
		{MediaID: bothMedia.ID, Value: "sunset", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
		{MediaID: unrelatedMedia.ID, Value: "night", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
	}).Error)
	require.NoError(t, db.Create(&[]models.MediaMetadataDescription{
		{MediaID: descMedia.ID, Lang: "ru", Text: "Закат над морем", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
		{MediaID: descMedia.ID, Lang: "de", Text: "Abendrot am Meer", Position: 1, Origin: "embedded_xmp", ObservedAt: now},
		{MediaID: descMedia.ID, Lang: "x-default", Text: "Sunset over the sea", Position: 2, Origin: "embedded_xmp", ObservedAt: now},
		{MediaID: bothMedia.ID, Lang: "en", Text: "Also mentions sunset", Position: 0, Origin: "embedded_xmp", ObservedAt: now},
	}).Error)

	result, err := actions.Search(db, "sunset", reader, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, []int{titleMedia.ID, pathMedia.ID, tagMedia.ID, bothMedia.ID, descMedia.ID}, mediaResultIDs(result.Media))

	for _, tc := range []struct {
		name  string
		query string
	}{
		{name: "russian description unicode case", query: "ЗАКАТ"},
		{name: "german description", query: "abendrot"},
		{name: "default description", query: "over the sea"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, err := actions.Search(db, tc.query, reader, nil, nil, nil, nil, nil)
			require.NoError(t, err)
			require.Equal(t, []int{descMedia.ID}, mediaResultIDs(found.Media))
		})
	}

	deniedResult, err := actions.Search(db, "sunset", denied, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, deniedResult.Media)

	adminResult, err := actions.Search(db, "sunset", admin, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, 5, len(adminResult.Media))
}

func mediaResultIDs(media []*models.Media) []int {
	ids := make([]int, 0, len(media))
	for _, item := range media {
		ids = append(ids, item.ID)
	}
	return ids
}

func intPtr(value int) *int {
	return &value
}

func albumResultIDs(albums []*models.Album) []int {
	ids := make([]int, 0, len(albums))
	for _, item := range albums {
		ids = append(ids, item.ID)
	}
	return ids
}

func TestSearchPaginationReturnsAllAccessibleResults(t *testing.T) {
	db := openMetadataActionsTestDB(t)
	owner := &models.User{Username: "search_page_owner"}
	reader := &models.User{Username: "search_page_reader"}
	hiddenOwner := &models.User{Username: "search_page_hidden_owner"}
	denied := &models.User{Username: "search_page_denied"}
	for _, user := range []*models.User{owner, reader, hiddenOwner, denied} {
		require.NoError(t, db.Create(user).Error)
	}

	const token = "paginationtoken"
	visibleAlbums := []models.Album{
		{Title: token + " A", Path: "/lib/page/a"},
		{Title: token + " B", Path: "/lib/page/b"},
		{Title: "path match", Path: "/lib/page/" + token},
	}
	for i := range visibleAlbums {
		require.NoError(t, db.Create(&visibleAlbums[i]).Error)
		require.NoError(t, db.Model(owner).Association("Albums").Append(&visibleAlbums[i]))
		require.NoError(t, db.Create(&models.AlbumACLEntry{
			AlbumID: visibleAlbums[i].ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
		}).Error)
	}

	hiddenAlbum := models.Album{Title: token + " hidden", Path: "/lib/hidden"}
	require.NoError(t, db.Create(&hiddenAlbum).Error)
	require.NoError(t, db.Model(hiddenOwner).Association("Albums").Append(&hiddenAlbum))

	var visibleMedia []models.Media
	for i := 1; i <= 5; i++ {
		visibleMedia = append(visibleMedia, createMetadataSearchMedia(
			t, db, visibleAlbums[0].ID,
			fmt.Sprintf("%s-%d.jpg", token, i),
			fmt.Sprintf("/lib/page/%d.jpg", i),
		))
	}
	hiddenMedia := createMetadataSearchMedia(t, db, hiddenAlbum.ID, token+"-hidden.jpg", "/lib/hidden/hidden.jpg")

	var gotAlbums []int
	var gotMedia []int
	for offset := 0; offset < 20; offset += 2 {
		page, err := actions.Search(
			db, token, reader,
			intPtr(2), intPtr(2), intPtr(offset), intPtr(offset), nil,
		)
		require.NoError(t, err)
		gotAlbums = append(gotAlbums, albumResultIDs(page.Albums)...)
		gotMedia = append(gotMedia, mediaResultIDs(page.Media)...)
		if len(page.Albums) == 0 && len(page.Media) == 0 {
			break
		}
	}

	require.Equal(t, []int{visibleAlbums[0].ID, visibleAlbums[1].ID, visibleAlbums[2].ID}, gotAlbums)
	require.Equal(t, []int{
		visibleMedia[0].ID, visibleMedia[1].ID, visibleMedia[2].ID,
		visibleMedia[3].ID, visibleMedia[4].ID,
	}, gotMedia)
	require.NotContains(t, gotAlbums, hiddenAlbum.ID)
	require.NotContains(t, gotMedia, hiddenMedia.ID)

	empty, err := actions.Search(db, token, reader, intPtr(0), intPtr(0), nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, empty.Albums)
	require.Empty(t, empty.Media)

	deniedResult, err := actions.Search(db, token, denied, intPtr(10), intPtr(10), intPtr(0), intPtr(0), nil)
	require.NoError(t, err)
	require.Empty(t, deniedResult.Albums)
	require.Empty(t, deniedResult.Media)
}

func TestSearchPaginationUnicode(t *testing.T) {
	db := openMetadataActionsTestDB(t)
	owner := &models.User{Username: "search_unicode_owner"}
	reader := &models.User{Username: "search_unicode_reader"}
	for _, user := range []*models.User{owner, reader} {
		require.NoError(t, db.Create(user).Error)
	}

	album := models.Album{Title: "root", Path: "/lib/unicode"}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)

	titleOne := createMetadataSearchMedia(t, db, album.ID, "Закат 1.jpg", "/lib/unicode/one.jpg")
	titleTwo := createMetadataSearchMedia(t, db, album.ID, "Закат 2.jpg", "/lib/unicode/two.jpg")
	titleThree := createMetadataSearchMedia(t, db, album.ID, "Закат 3.jpg", "/lib/unicode/three.jpg")
	tagMedia := createMetadataSearchMedia(t, db, album.ID, "img-tag.jpg", "/lib/unicode/tag.jpg")
	descriptionMedia := createMetadataSearchMedia(t, db, album.ID, "img-desc.jpg", "/lib/unicode/desc.jpg")

	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.MediaMetadataTag{
		MediaID: tagMedia.ID, Value: "закат", Position: 0, Origin: "embedded_xmp", ObservedAt: now,
	}).Error)
	require.NoError(t, db.Create(&models.MediaMetadataDescription{
		MediaID: descriptionMedia.ID, Lang: "ru", Text: "Вечерний закат", Position: 0, Origin: "embedded_xmp", ObservedAt: now,
	}).Error)

	var gotMedia []int
	for offset := 0; offset < 10; offset++ {
		page, err := actions.Search(db, "ЗАКАТ", reader, intPtr(1), nil, intPtr(offset), nil, nil)
		require.NoError(t, err)
		gotMedia = append(gotMedia, mediaResultIDs(page.Media)...)
		if len(page.Media) == 0 {
			break
		}
	}

	require.Equal(t, []int{
		titleOne.ID, titleTwo.ID, titleThree.ID, tagMedia.ID, descriptionMedia.ID,
	}, gotMedia)
}

func TestSearchScopedToAlbumSubtree(t *testing.T) {
	db := openMetadataActionsTestDB(t)
	owner := &models.User{Username: "scope_owner"}
	reader := &models.User{Username: "scope_reader"}
	admin := &models.User{Username: "scope_admin", Admin: true}
	for _, user := range []*models.User{owner, reader, admin} {
		require.NoError(t, db.Create(user).Error)
	}

	scopeAlbum := models.Album{Title: "scopedtoken scope", Path: "/lib/scope"}
	siblingAlbum := models.Album{Title: "scopedtoken sibling", Path: "/lib/scope-sibling"}
	hiddenAlbum := models.Album{Title: "scopedtoken hidden", Path: "/lib/hidden-scope"}
	for _, album := range []*models.Album{&scopeAlbum, &siblingAlbum, &hiddenAlbum} {
		require.NoError(t, db.Create(album).Error)
		require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	}

	childAlbum := models.Album{
		Title:         "scopedtoken child",
		Path:          "/lib/scope/child",
		ParentAlbumID: &scopeAlbum.ID,
	}
	grandchildAlbum := models.Album{
		Title:         "scopedtoken grandchild",
		Path:          "/lib/scope/child/grandchild",
		ParentAlbumID: &childAlbum.ID,
	}
	for _, album := range []*models.Album{&childAlbum, &grandchildAlbum} {
		require.NoError(t, db.Create(album).Error)
		require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	}

	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: scopeAlbum.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: grandchildAlbum.ID, UserID: &reader.ID, DenyMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: siblingAlbum.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)

	scopeMedia := createMetadataSearchMedia(t, db, scopeAlbum.ID, "scopedtoken-root.jpg", "/lib/scope/root.jpg")
	childMedia := createMetadataSearchMedia(t, db, childAlbum.ID, "scopedtoken-child.jpg", "/lib/scope/child/child.jpg")
	grandchildMedia := createMetadataSearchMedia(t, db, grandchildAlbum.ID, "scopedtoken-grandchild.jpg", "/lib/scope/child/grandchild/grandchild.jpg")
	siblingMedia := createMetadataSearchMedia(t, db, siblingAlbum.ID, "scopedtoken-sibling.jpg", "/lib/scope-sibling/sibling.jpg")
	hiddenMedia := createMetadataSearchMedia(t, db, hiddenAlbum.ID, "scopedtoken-hidden.jpg", "/lib/hidden-scope/hidden.jpg")

	global, err := actions.Search(db, "scopedtoken", reader, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, []int{scopeAlbum.ID, siblingAlbum.ID, childAlbum.ID}, albumResultIDs(global.Albums))
	require.Equal(t, []int{scopeMedia.ID, childMedia.ID, siblingMedia.ID}, mediaResultIDs(global.Media))
	require.NotContains(t, mediaResultIDs(global.Media), hiddenMedia.ID)

	scoped, err := actions.Search(db, "scopedtoken", reader, nil, nil, nil, nil, intPtr(scopeAlbum.ID))
	require.NoError(t, err)
	require.Equal(t, []int{scopeAlbum.ID, childAlbum.ID}, albumResultIDs(scoped.Albums))
	require.Equal(t, []int{scopeMedia.ID, childMedia.ID}, mediaResultIDs(scoped.Media))
	require.NotContains(t, mediaResultIDs(scoped.Media), grandchildMedia.ID)
	require.NotContains(t, mediaResultIDs(scoped.Media), siblingMedia.ID)
	require.NotContains(t, mediaResultIDs(scoped.Media), hiddenMedia.ID)

	adminScoped, err := actions.Search(db, "scopedtoken", admin, nil, nil, nil, nil, intPtr(scopeAlbum.ID))
	require.NoError(t, err)
	require.Equal(t, []int{scopeAlbum.ID, childAlbum.ID, grandchildAlbum.ID}, albumResultIDs(adminScoped.Albums))
	require.Equal(t, []int{scopeMedia.ID, childMedia.ID, grandchildMedia.ID}, mediaResultIDs(adminScoped.Media))
	require.NotContains(t, mediaResultIDs(adminScoped.Media), siblingMedia.ID)

	for _, tc := range []struct {
		name    string
		albumID int
	}{
		{name: "denied subtree album", albumID: grandchildAlbum.ID},
		{name: "hidden album", albumID: hiddenAlbum.ID},
		{name: "unknown album", albumID: 999999},
		{name: "zero album", albumID: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			empty, err := actions.Search(db, "scopedtoken", reader, nil, nil, nil, nil, intPtr(tc.albumID))
			require.NoError(t, err)
			require.Empty(t, empty.Albums)
			require.Empty(t, empty.Media)
		})
	}
}
