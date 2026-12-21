package dsphoto

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
)

func TestReadOnlyGuarantee(t *testing.T) {
	h, db := testHandler(t)
	baseDir, cacheDir := t.TempDir(), t.TempDir()
	utils.ConfigureTestCache(cacheDir)
	t.Cleanup(func() { utils.ConfigureTestCache("") })
	alice := createTestUser(t, db, "alice", "pw", false)
	root := seedAlbum(t, db, "root", filepath.Join(baseDir, "root"), nil, alice)
	seedMediaWithURLs(t, db, root, "photo", "a.jpg")
	sid := loginSession(t, h, "alice", "pw")
	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	share := mustAlbumSharepath(t, lib, &root)
	pid := encodeMediaID(idKindPhoto, share, "a.jpg")
	before := snapshotState(t, db, cacheDir, baseDir)
	for _, path := range []string{
		"/query.php?api=SYNO.API.Info&method=query&version=1&query=all",
		"/info.php?api=SYNO.PhotoStation.Info&method=getinfo&version=1",
		"/album.php?api=SYNO.PhotoStation.Album&method=list&version=1&type=album,photo,video&limit=10&offset=0&additional=item_count,thumb_size&PHPSESSID=" + sid,
		"/album.php?api=SYNO.PhotoStation.Album&method=getinfo&version=1&PHPSESSID=" + sid,
		"/photo.php?api=SYNO.PhotoStation.Photo&method=list&version=1&type=photo,video&limit=10&offset=0&PHPSESSID=" + sid,
		"/photo.php?api=SYNO.PhotoStation.Photo&method=getinfo&version=1&id=" + pid + "&additional=photo_exif,thumb_size&PHPSESSID=" + sid,
		"/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1&id=" + pid + "&PHPSESSID=" + sid,
		"/download.php?api=SYNO.PhotoStation.Download&method=getphoto&version=1&id=" + pid + "&PHPSESSID=" + sid,
		"/file.php?api=SYNO.PhotoStation.File&method=upload&version=1&PHPSESSID=" + sid,
	} {
		rec := doRequest(t, h, http.MethodGet, path, nil)
		require.Equal(t, 200, rec.Code, path)
		require.Equal(t, before, snapshotState(t, db, cacheDir, baseDir), path)
	}
}
