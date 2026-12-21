package dsphoto

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
)

func TestDownloadPhotoVideoRangeAndErrors(t *testing.T) {
	h, db := testHandler(t)
	baseDir, cacheDir := t.TempDir(), t.TempDir()
	utils.ConfigureTestCache(cacheDir)
	t.Cleanup(func() { utils.ConfigureTestCache("") })
	alice := createTestUser(t, db, "alice", "pw", false)
	bob := createTestUser(t, db, "bob", "pw", false)
	root := seedAlbum(t, db, "root", filepath.Join(baseDir, "root"), nil, alice)
	bobAlbum := seedAlbum(t, db, "bob", filepath.Join(baseDir, "bob"), nil, bob)
	photo := seedMediaWithURLs(t, db, root, "photo", "a b.jpg")
	seedMediaWithURLs(t, db, root, "video", "clip.mp4")
	seedMediaWithURLs(t, db, bobAlbum, "photo", "secret.jpg")
	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	albumShare := mustAlbumSharepath(t, lib, &root)
	pid := encodeMediaID(idKindPhoto, albumShare, "a b.jpg")
	vid := encodeMediaID(idKindVideo, albumShare, "clip.mp4")
	sid := loginSession(t, h, "alice", "pw")
	base := "/download.php?api=SYNO.PhotoStation.Download&version=1&PHPSESSID=" + sid

	// фото: байты оригинала, attachment filename*, Content-Type, no-store/nosniff
	rec := doRequest(t, h, http.MethodGet, base+"&method=getphoto&id="+pid+"&quality_id=1", nil)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, "original:a b.jpg", rec.Body.String())
	require.Equal(t, "image/jpeg", rec.Header().Get("Content-Type"))
	require.Equal(t, "attachment; filename*=UTF-8''a%20b.jpg", rec.Header().Get("Content-Disposition"))
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	// видео: inline, Range → 206, HEAD без тела
	rec = doRequest(t, h, http.MethodGet, base+"&method=getvideo&id="+vid, nil)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, "inline", rec.Header().Get("Content-Disposition"))
	req := httptest.NewRequest(http.MethodGet, base+"&method=getvideo&id="+vid, nil)
	req.Header.Set("Range", "bytes=0-3")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, 206, rec.Code)
	require.Len(t, rec.Body.Bytes(), 4)
	head := httptest.NewRecorder()
	h.ServeHTTP(head, httptest.NewRequest(http.MethodHead, base+"&method=getvideo&id="+vid, nil))
	require.Equal(t, 200, head.Code)
	require.Empty(t, head.Body.Bytes())

	// без сессии → 106; неверный метод/тип/ID → 506; чужой/нет → 507; отсутствующий файл → 508
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, "/download.php?api=SYNO.PhotoStation.Download&version=1&method=getphoto&id="+pid, nil)))
	require.Equal(t, 103, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getitem&id="+pid, nil)))
	require.Equal(t, 506, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getphoto&id="+vid, nil)))
	require.Equal(t, 506, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getvideo&id="+pid, nil)))
	require.Equal(t, 506, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getphoto&id=bad", nil)))
	require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getphoto&id="+encodeMediaID(idKindPhoto, "bob", "secret.jpg"), nil)))
	require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getphoto&id="+encodeMediaID(idKindPhoto, albumShare, "missing.jpg"), nil)))
	require.NoError(t, os.Remove(photo.Path))
	require.Equal(t, 508, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getphoto&id="+pid, nil)))

	// отзыв прав → 507; удаление пользователя → 106
	require.NoError(t, db.Model(&alice).Association("Albums").Clear())
	require.Equal(t, 507, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getvideo&id="+vid, nil)))
	require.NoError(t, db.Delete(&alice).Error)
	require.Equal(t, 106, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getvideo&id="+vid, nil)))
}
