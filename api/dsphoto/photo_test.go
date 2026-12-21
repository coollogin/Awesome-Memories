package dsphoto

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPhotoListAndGetinfo(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	bob := createTestUser(t, db, "bob", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	a1 := seedAlbum(t, db, "2020", "/lib/root/2020", &root.ID, nil)
	foreignAlbum := seedAlbum(t, db, "foreign", "/lib/foreign", nil, bob)
	seedMedia(t, db, a1, "photo", "one.jpg", time.Unix(100, 0), nil)
	seedMedia(t, db, a1, "video", "clip.mp4", time.Unix(200, 0), nil)
	seedMedia(t, db, foreignAlbum, "photo", "secret.jpg", time.Unix(300, 0), nil)
	sid := loginSession(t, h, "alice", "pw")
	base := "/photo.php?api=SYNO.PhotoStation.Photo&version=1&PHPSESSID=" + sid
	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	albumShare := mustAlbumSharepath(t, lib, &a1)
	albumID := encodeAlbumID(albumShare)

	rec := doRequest(t, h, http.MethodGet, base+"&method=list&type=photo,video&limit=10&offset=0&filter_album="+albumID+"&sort_by=takendate", nil)
	data := successData(t, rec).(map[string]any)
	require.Equal(t, float64(2), data["total"])
	require.Len(t, data["items"].([]any), 2)
	require.Equal(t, "photo", data["items"].([]any)[0].(map[string]any)["type"])
	require.Equal(t, float64(0), data["items"].([]any)[0].(map[string]any)["pos"])

	// без filter_album — только доступные медиа; type=photo; сортировки; неподдерживаемый фильтр → 456
	all := successData(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0", nil)).(map[string]any)
	require.Equal(t, float64(1), all["total"])
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0&sort_by=mtime", nil)))
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0&filter_shared_album=1", nil)))
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=album&limit=10&offset=0", nil)))
	require.Equal(t, 457, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0&filter_album="+encodeAlbumID("foreign"), nil)))
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0&filter_album=bad", nil)))

	// getinfo: массив в порядке запроса; ошибка одного ID → вся ошибка
	pid, vid := encodeMediaID(idKindPhoto, albumShare, "one.jpg"), encodeMediaID(idKindVideo, albumShare, "clip.mp4")
	rec = doRequest(t, h, http.MethodGet, base+"&method=getinfo&id="+vid+","+pid+"&additional=thumb_size,video_quality", nil)
	arr := successData(t, rec).([]any)
	require.Len(t, arr, 2)
	require.Equal(t, vid, arr[0].(map[string]any)["id"])
	require.Equal(t, "video", arr[0].(map[string]any)["type"])
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getinfo&id=", nil)))
	require.Equal(t, 456, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getinfo&id=bad", nil)))
	require.Equal(t, 457, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getinfo&id="+encodeMediaID(idKindPhoto, albumShare, "missing.jpg"), nil)))
	require.Equal(t, 457, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=getinfo&id="+pid+","+encodeMediaID(idKindPhoto, "foreign", "secret.jpg"), nil)))
	require.Equal(t, 105, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=delete&id="+pid, nil)))
}
