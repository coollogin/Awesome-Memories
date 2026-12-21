package dsphoto

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func configureDSPhotoACLCache(t *testing.T) {
	t.Helper()
	utils.ConfigureTestCache(t.TempDir())
	t.Cleanup(func() { utils.ConfigureTestCache("") })
}

func setDSPhotoACL(t *testing.T, db *gorm.DB, album models.Album, user *models.User, allow, deny authorization.Permission) models.AlbumACLEntry {
	t.Helper()
	entry := models.AlbumACLEntry{
		AlbumID:   album.ID,
		UserID:    &user.ID,
		AllowMask: int(allow),
		DenyMask:  int(deny),
	}
	require.NoError(t, db.Create(&entry).Error)
	return entry
}

func TestDSPhotoACLReadVsDownload(t *testing.T) {
	h, db := testHandler(t)
	configureDSPhotoACLCache(t)
	baseDir := t.TempDir()

	legacyOwner := createTestUser(t, db, "legacy", "pw", false)
	reader := createTestUser(t, db, "reader", "pw", false)
	downloader := createTestUser(t, db, "downloader", "pw", false)
	createTestUser(t, db, "closed", "pw", false)
	outsider := createTestUser(t, db, "outsider", "pw", false)
	admin := createTestUser(t, db, "admin", "pw", true)

	root := seedAlbum(t, db, "root", filepath.Join(baseDir, "root"), nil, legacyOwner)
	child := seedAlbum(t, db, "child", filepath.Join(baseDir, "root", "child"), &root.ID, nil)
	denied := seedAlbum(t, db, "secret", filepath.Join(baseDir, "root", "secret"), &root.ID, nil)
	closedAlbum := seedAlbum(t, db, "closed", filepath.Join(baseDir, "closed"), nil, outsider)

	seedMediaWithURLs(t, db, root, "photo", "root.jpg")
	seedMediaWithURLs(t, db, root, "video", "root.mp4")
	seedMediaWithURLs(t, db, child, "photo", "child.jpg")
	seedMediaWithURLs(t, db, denied, "photo", "secret.jpg")
	seedMediaWithURLs(t, db, closedAlbum, "photo", "closed.jpg")

	readerRootEntry := setDSPhotoACL(t, db, root, reader, authorization.PermissionRead, 0)
	setDSPhotoACL(t, db, denied, reader, 0, authorization.PermissionRead)
	setDSPhotoACL(t, db, root, downloader, authorization.PermissionDownload, 0)

	readerSID := loginSession(t, h, "reader", "pw")
	downloaderSID := loginSession(t, h, "downloader", "pw")
	legacySID := loginSession(t, h, "legacy", "pw")
	closedSID := loginSession(t, h, "closed", "pw")
	adminSID := loginSession(t, h, "admin", "pw")

	rootPhotoID := encodeMediaID(idKindPhoto, "", "root.jpg")
	rootVideoID := encodeMediaID(idKindVideo, "", "root.mp4")
	childPhotoID := encodeMediaID(idKindPhoto, "child", "child.jpg")
	secretPhotoID := encodeMediaID(idKindPhoto, "secret", "secret.jpg")

	albumBase := func(sid string) string {
		return "/album.php?api=SYNO.PhotoStation.Album&version=1&PHPSESSID=" + sid
	}
	photoBase := func(sid string) string {
		return "/photo.php?api=SYNO.PhotoStation.Photo&version=1&PHPSESSID=" + sid
	}
	thumbURL := func(sid, id string) string {
		return "/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1&PHPSESSID=" + sid + "&id=" + id + "&size=small"
	}
	downloadBase := func(sid string) string {
		return "/download.php?api=SYNO.PhotoStation.Download&version=1&PHPSESSID=" + sid
	}

	t.Run("reader can browse previews video but not download originals", func(t *testing.T) {
		rec := doRequest(t, h, http.MethodGet, albumBase(readerSID)+"&method=list&type=album&limit=10&offset=0", nil)
		data := successData(t, rec).(map[string]any)
		require.Equal(t, float64(1), data["total"])
		items := data["items"].([]any)
		require.Len(t, items, 1)
		require.Equal(t, encodeAlbumID("child"), items[0].(map[string]any)["id"])
		require.NotContains(t, rec.Body.String(), "secret")

		rec = doRequest(t, h, http.MethodGet, albumBase(readerSID)+"&method=getinfo&id="+encodeAlbumID("child")+"&additional=item_count", nil)
		data = successData(t, rec).(map[string]any)
		require.Len(t, data["items"].([]any), 1)
		require.Equal(t, 417, errorCode(t, doRequest(t, h, http.MethodGet, albumBase(readerSID)+"&method=getinfo&id="+encodeAlbumID("secret"), nil)))

		rec = doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=list&type=photo&limit=10&offset=0", nil)
		data = successData(t, rec).(map[string]any)
		require.Equal(t, float64(2), data["total"])
		require.NotContains(t, rec.Body.String(), "secret.jpg")

		data = successData(t, doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=list&type=photo&limit=10&offset=0&filter_album="+encodeAlbumID("child"), nil)).(map[string]any)
		require.Equal(t, float64(1), data["total"])
		require.Equal(t, 457, errorCode(t, doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=list&type=photo&limit=10&offset=0&filter_album="+encodeAlbumID("secret"), nil)))

		require.Len(t, successData(t, doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=getinfo&id="+childPhotoID, nil)).([]any), 1)
		rec = doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=getinfo&id="+secretPhotoID, nil)
		require.Equal(t, 457, errorCode(t, rec))
		require.NotContains(t, rec.Body.String(), "secret")

		rec = doRequest(t, h, http.MethodGet, thumbURL(readerSID, childPhotoID), nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "thumb:child.jpg", rec.Body.String())
		rec = doRequest(t, h, http.MethodGet, thumbURL(readerSID, secretPhotoID), nil)
		require.Equal(t, 502, errorCode(t, rec))
		require.NotContains(t, rec.Body.String(), "secret")

		rec = doRequest(t, h, http.MethodGet, downloadBase(readerSID)+"&method=getphoto&id="+rootPhotoID, nil)
		require.Equal(t, 507, errorCode(t, rec))
		require.NotContains(t, rec.Body.String(), "original:root.jpg")
		require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, downloadBase(readerSID)+"&method=getphoto&id="+childPhotoID, nil)))

		rec = doRequest(t, h, http.MethodGet, downloadBase(readerSID)+"&method=getvideo&id="+rootVideoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:root.mp4", rec.Body.String())
		require.Equal(t, "inline", rec.Header().Get("Content-Disposition"))
	})

	t.Run("download only can fetch originals but cannot browse or stream video", func(t *testing.T) {
		data := successData(t, doRequest(t, h, http.MethodGet, albumBase(downloaderSID)+"&method=list&type=album&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(0), data["total"])
		require.Equal(t, 417, errorCode(t, doRequest(t, h, http.MethodGet, albumBase(downloaderSID)+"&method=getinfo&id="+encodeAlbumID("child"), nil)))

		data = successData(t, doRequest(t, h, http.MethodGet, photoBase(downloaderSID)+"&method=list&type=photo&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(0), data["total"])
		require.Equal(t, 457, errorCode(t, doRequest(t, h, http.MethodGet, photoBase(downloaderSID)+"&method=getinfo&id="+childPhotoID, nil)))
		require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURL(downloaderSID, childPhotoID), nil)))
		require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, downloadBase(downloaderSID)+"&method=getvideo&id="+rootVideoID, nil)))

		rec := doRequest(t, h, http.MethodGet, downloadBase(downloaderSID)+"&method=getphoto&id="+rootPhotoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:root.jpg", rec.Body.String())
		rec = doRequest(t, h, http.MethodGet, downloadBase(downloaderSID)+"&method=getphoto&id="+childPhotoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:child.jpg", rec.Body.String())
	})

	t.Run("legacy owner and admin keep full access", func(t *testing.T) {
		rec := doRequest(t, h, http.MethodGet, downloadBase(legacySID)+"&method=getphoto&id="+secretPhotoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:secret.jpg", rec.Body.String())
		rec = doRequest(t, h, http.MethodGet, downloadBase(legacySID)+"&method=getvideo&id="+rootVideoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		data := successData(t, doRequest(t, h, http.MethodGet, albumBase(legacySID)+"&method=list&type=album&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(2), data["total"])

		require.Equal(t, http.StatusOK, doRequest(t, h, http.MethodGet, thumbURL(legacySID, secretPhotoID), nil).Code)

		adminLib, err := h.loadLibrary(admin)
		require.NoError(t, err)
		require.Equal(t, "root", mustAlbumSharepath(t, adminLib, &root))
		require.Equal(t, "closed", mustAlbumSharepath(t, adminLib, &closedAlbum))

		data = successData(t, doRequest(t, h, http.MethodGet, albumBase(adminSID)+"&method=list&type=album&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(2), data["total"])
		require.Contains(t, successData(t, doRequest(t, h, http.MethodGet, albumBase(adminSID)+"&method=getinfo&id="+encodeAlbumID("closed"), nil)), "items")

		adminRootPhotoID := encodeMediaID(idKindPhoto, "root", "root.jpg")
		rec = doRequest(t, h, http.MethodGet, downloadBase(adminSID)+"&method=getphoto&id="+adminRootPhotoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:root.jpg", rec.Body.String())
		adminSecretPhotoID := encodeMediaID(idKindPhoto, "root/secret", "secret.jpg")
		rec = doRequest(t, h, http.MethodGet, downloadBase(adminSID)+"&method=getphoto&id="+adminSecretPhotoID, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "original:secret.jpg", rec.Body.String())
	})

	t.Run("closed user is denied every entry point", func(t *testing.T) {
		data := successData(t, doRequest(t, h, http.MethodGet, albumBase(closedSID)+"&method=list&type=album&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(0), data["total"])
		data = successData(t, doRequest(t, h, http.MethodGet, photoBase(closedSID)+"&method=list&type=photo&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(0), data["total"])
		require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURL(closedSID, rootPhotoID), nil)))
		require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, downloadBase(closedSID)+"&method=getphoto&id="+rootPhotoID, nil)))
		require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, downloadBase(closedSID)+"&method=getvideo&id="+rootVideoID, nil)))
	})

	t.Run("revoking direct read takes effect immediately", func(t *testing.T) {
		require.NoError(t, db.Model(&models.AlbumACLEntry{}).
			Where("id = ?", readerRootEntry.ID).
			Updates(map[string]any{
				"allow_mask": 0,
				"deny_mask":  int(authorization.PermissionRead),
			}).Error)

		data := successData(t, doRequest(t, h, http.MethodGet, photoBase(readerSID)+"&method=list&type=photo&limit=10&offset=0", nil)).(map[string]any)
		require.Equal(t, float64(0), data["total"])
		require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURL(readerSID, childPhotoID), nil)))
		require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, downloadBase(readerSID)+"&method=getvideo&id="+rootVideoID, nil)))
	})
}

func TestDSPhotoACLThumbnailAndGetinfo(t *testing.T) {
	h, db := testHandler(t)
	configureDSPhotoACLCache(t)
	baseDir := t.TempDir()

	legacyOwner := createTestUser(t, db, "legacy", "pw", false)
	reader := createTestUser(t, db, "reader", "pw", false)
	root := seedAlbum(t, db, "root", filepath.Join(baseDir, "root"), nil, legacyOwner)
	child := seedAlbum(t, db, "child", filepath.Join(baseDir, "root", "child"), &root.ID, nil)
	hidden := seedAlbum(t, db, "hidden", filepath.Join(baseDir, "root", "child", "hidden"), &child.ID, nil)

	seedMediaWithURLs(t, db, child, "photo", "visible.jpg")
	seedMediaWithURLs(t, db, hidden, "photo", "secret-cover.jpg")

	setDSPhotoACL(t, db, root, reader, authorization.PermissionRead, 0)
	setDSPhotoACL(t, db, hidden, reader, 0, authorization.PermissionRead)

	cover, err := child.Thumbnail(db)
	require.NoError(t, err)
	require.NotNil(t, cover)
	require.Equal(t, hidden.ID, cover.AlbumID, "album cover selection should prefer newer hidden media for this test")

	readerSID := loginSession(t, h, "reader", "pw")
	albumBase := "/album.php?api=SYNO.PhotoStation.Album&version=1&PHPSESSID=" + readerSID
	photoBase := "/photo.php?api=SYNO.PhotoStation.Photo&version=1&PHPSESSID=" + readerSID
	thumbBase := "/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1&PHPSESSID=" + readerSID

	visibleID := encodeMediaID(idKindPhoto, "child", "visible.jpg")
	secretID := encodeMediaID(idKindPhoto, "child/hidden", "secret-cover.jpg")

	rec := doRequest(t, h, http.MethodGet, albumBase+"&method=getinfo&id="+encodeAlbumID("child")+"&additional=item_count,thumb_size", nil)
	data := successData(t, rec).(map[string]any)
	items := data["items"].([]any)
	require.Len(t, items, 1)
	childItem := items[0].(map[string]any)
	require.Equal(t, "default", childItem["thumbnail_status"])
	require.Equal(t, map[string]any{"w": float64(0), "h": float64(0), "hash": ""}, childItem["cover"])
	add := childItem["additional"].(map[string]any)
	require.Equal(t, map[string]any{"photo": float64(1), "video": float64(0)}, add["item_count"])
	thumbSize := add["thumb_size"].(map[string]any)
	require.Equal(t, float64(0), thumbSize["small"].(map[string]any)["resolutionx"])
	require.Equal(t, float64(0), thumbSize["large"].(map[string]any)["resolutionx"])
	require.NotContains(t, rec.Body.String(), "secret-cover")

	rootInfo := successData(t, doRequest(t, h, http.MethodGet, albumBase+"&method=getinfo&additional=thumb_size", nil)).(map[string]any)
	rootItem := rootInfo["items"].([]any)[0].(map[string]any)
	require.Equal(t, "default", rootItem["thumbnail_status"])
	require.Equal(t, float64(0), rootItem["additional"].(map[string]any)["thumb_size"].(map[string]any)["large"].(map[string]any)["resolutionx"])

	rec = doRequest(t, h, http.MethodGet, albumBase+"&method=list&type=album&limit=10&offset=0&id="+encodeAlbumID("child"), nil)
	data = successData(t, rec).(map[string]any)
	require.Equal(t, float64(0), data["total"])
	require.NotContains(t, rec.Body.String(), "hidden")

	rec = doRequest(t, h, http.MethodGet, thumbBase+"&id="+encodeAlbumID("child"), nil)
	require.Equal(t, 502, errorCode(t, rec))
	require.NotContains(t, rec.Body.String(), "secret-cover")
	require.NotContains(t, rec.Body.String(), "thumb:secret-cover.jpg")
	require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbBase+"&id="+encodeAlbumID("child/hidden"), nil)))

	rec = doRequest(t, h, http.MethodGet, photoBase+"&method=getinfo&id="+secretID, nil)
	require.Equal(t, 457, errorCode(t, rec))
	require.NotContains(t, rec.Body.String(), "secret-cover")
	rec = doRequest(t, h, http.MethodGet, photoBase+"&method=getinfo&id="+visibleID, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = doRequest(t, h, http.MethodGet, photoBase+"&method=list&type=photo&limit=10&offset=0", nil)
	data = successData(t, rec).(map[string]any)
	require.Equal(t, float64(1), data["total"])
	require.NotContains(t, rec.Body.String(), "secret-cover")
}
