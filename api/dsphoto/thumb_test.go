package dsphoto

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
)

func TestThumbMediaAlbumAndErrors(t *testing.T) {
	h, db := testHandler(t)
	baseDir, cacheDir := t.TempDir(), t.TempDir()
	utils.ConfigureTestCache(cacheDir)
	t.Cleanup(func() { utils.ConfigureTestCache("") })
	alice := createTestUser(t, db, "alice", "pw", false)
	bob := createTestUser(t, db, "bob", "pw", false)
	root := seedAlbum(t, db, "root", filepath.Join(baseDir, "root"), nil, alice)
	subAlbum := seedAlbum(t, db, "sub", filepath.Join(baseDir, "root", "sub"), &root.ID, nil)
	bobAlbum := seedAlbum(t, db, "bob", filepath.Join(baseDir, "bob"), nil, bob)
	photo := seedMediaWithURLs(t, db, root, "photo", "a.jpg")
	seedMediaWithURLs(t, db, root, "video", "v.mp4")
	seedMediaWithURLs(t, db, bobAlbum, "photo", "secret.jpg")
	seedMediaWithURLs(t, db, subAlbum, "photo", "cover.jpg")
	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	albumShare := mustAlbumSharepath(t, lib, &root)
	subShare := mustAlbumSharepath(t, lib, &subAlbum)
	pid := encodeMediaID(idKindPhoto, albumShare, "a.jpg")
	vid := encodeMediaID(idKindVideo, albumShare, "v.mp4")
	aid := encodeAlbumID(subShare)
	require.Equal(t, "sub", subShare)
	sid := loginSession(t, h, "alice", "pw")
	thumbURLBase := "/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1"

	// без/с невалидной сессией → 106 (даже для мусорного ID/размера)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&id="+pid+"&size=small", nil)))
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&id=bad&size=huge&PHPSESSID=invalid", nil)))

	// small/preview → thumbnail; large → high-res; заголовки кэширования
	for _, suffix := range []string{"&id=" + pid + "&size=small", "&id=" + pid + "&size=preview", "&id=" + pid + "&size=large&mtime=1&sig="} {
		rec := doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+suffix, nil)
		require.Equal(t, 200, rec.Code)
		require.NotEmpty(t, rec.Body.Bytes())
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	}
	// HEAD без тела; видео → video-thumbnail для любого размера; альбом → обложка из поддерева
	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, thumbURLBase+"&PHPSESSID="+sid+"&id="+pid, nil))
	require.Equal(t, 200, headRec.Code)
	require.Empty(t, headRec.Body.Bytes())
	require.Equal(t, 200, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+vid+"&size=large", nil).Code)
	require.Equal(t, 200, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+aid, nil).Code)

	// пустой альбом без обложки → 503
	empty := seedAlbum(t, db, "empty", filepath.Join(baseDir, "root", "empty"), &root.ID, nil)
	emptyShare := mustAlbumSharepath(t, lib, &empty)
	require.Equal(t, 503, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+encodeAlbumID(emptyShare), nil)))

	// отсутствующий файл кэша → 504; GET не меняет БД и файлы
	thumbURL := findURL(t, &photo, models.PhotoThumbnail)
	require.NoError(t, os.Remove(mustCachedPath(t, &thumbURL, &photo)))
	before := snapshotState(t, db, cacheDir, baseDir)
	rec := doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+pid, nil)
	require.Equal(t, 504, errorCode(t, rec))
	require.Equal(t, before, snapshotState(t, db, cacheDir, baseDir))
	require.Equal(t, "application/json", strings.Split(rec.Header().Get("Content-Type"), ";")[0])

	// неверный размер → 501; крафтовый id → 501; чужой/несуществующий → 502
	require.Equal(t, 501, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+pid+"&size=original", nil)))
	require.Equal(t, 501, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id=photo_2e2e_61", nil)))
	require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+encodeMediaID(idKindPhoto, "bob", "secret.jpg"), nil)))
	require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+encodeMediaID(idKindPhoto, albumShare, "missing.jpg"), nil)))

	// JPEG large fallback на web-совместимый оригинал (high-res удалён из MediaURL)
	jpeg := seedMediaWithURLs(t, db, root, "photo", "b.jpg")
	require.NoError(t, db.Where("media_id = ? AND purpose = ?", jpeg.ID, models.PhotoHighRes).Delete(&models.MediaURL{}).Error)
	require.NoError(t, db.Preload("MediaURL").Find(&jpeg, jpeg.ID).Error)
	jlib := encodeMediaID(idKindPhoto, albumShare, "b.jpg")
	rec = doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+jlib+"&size=large", nil)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, "original:b.jpg", rec.Body.String())

	// отзыв прав немедленно запрещает ранее выданный URL; удаление пользователя → 106
	require.NoError(t, db.Model(&alice).Association("Albums").Clear())
	require.Equal(t, 502, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+pid, nil)))
	require.NoError(t, db.Delete(&alice).Error)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, thumbURLBase+"&PHPSESSID="+sid+"&id="+pid, nil)))
}
