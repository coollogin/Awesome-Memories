package dsphoto

import (
	"net/http"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestAlbumListPaginationSortingAdditional(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	seedAlbum(t, db, "b-album", "/lib/root/b", &root.ID, nil)
	aAlbum := seedAlbum(t, db, "A-album", "/lib/root/a", &root.ID, nil)
	seedMedia(t, db, aAlbum, "photo", "child.jpg", time.Unix(500, 0), nil)
	seedMedia(t, db, root, "photo", "z.jpg", time.Unix(1000, 0), nil)
	seedMedia(t, db, root, "photo", "a.jpg", time.Unix(2000, 0), nil)
	seedMedia(t, db, root, "video", "v.mp4", time.Unix(3000, 0), nil)
	sid := loginSession(t, h, "alice", "pw")
	base := "/album.php?api=SYNO.PhotoStation.Album&version=1&PHPSESSID=" + sid

	rec := doRequest(t, h, http.MethodGet, base+"&method=list&type=album,photo,video&limit=2&offset=0&sort_by=filename&sort_direction=asc&additional=item_count,album_permission,unknown,file_location", nil)
	data := successData(t, rec).(map[string]any)
	require.Equal(t, float64(5), data["total"])
	require.Equal(t, float64(2), data["offset"])
	items := data["items"].([]any)
	require.Len(t, items, 2)
	first := items[0].(map[string]any)
	require.Equal(t, "album", first["type"])
	require.Equal(t, "a", first["info"].(map[string]any)["name"])
	firstAdd := first["additional"].(map[string]any)
	require.Equal(t, "a", firstAdd["file_location"])
	require.Equal(t, map[string]any{"photo": float64(1), "video": float64(0)}, firstAdd["item_count"])
	require.Equal(t, encodeAlbumID("a"), first["id"])

	// последняя страница: offset становится total; type фильтрует
	last := successData(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=5", nil)).(map[string]any)
	require.Equal(t, float64(2), last["total"])
	require.Equal(t, float64(2), last["offset"])
	require.Empty(t, last["items"])
	// сортировка takendate dsc: m2 (2000) раньше m1 (1000), pos = offset+i
	page := successData(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=0&sort_by=takendate&sort_direction=dsc", nil)).(map[string]any)
	pitems := page["items"].([]any)
	require.Len(t, pitems, 2)
	require.Equal(t, encodeMediaID(idKindPhoto, "", "a.jpg"), pitems[0].(map[string]any)["id"])
	require.Equal(t, encodeMediaID(idKindPhoto, "", "z.jpg"), pitems[1].(map[string]any)["id"])
	require.Equal(t, float64(0), pitems[0].(map[string]any)["pos"])
	require.Equal(t, "small,large", pitems[0].(map[string]any)["thumbnail_status"])
	require.Equal(t, float64(1), successData(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=photo&limit=10&offset=1", nil)).(map[string]any)["items"].([]any)[0].(map[string]any)["pos"])

	// неподдерживаемый поиск → 101; неверные параметры → 101; write-метод → 105 без изменений
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=album&limit=10&offset=0&keyword=x", nil)))
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=album&limit=0&offset=0", nil)))
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=list&type=album&limit=10&offset=-1", nil)))
	require.Equal(t, 105, errorCode(t, doRequest(t, h, http.MethodGet, base+"&method=delete&id=x", nil)))
	var count int64
	db.Model(&models.Album{}).Count(&count)
	require.Equal(t, int64(3), count)
}

func TestAlbumGetinfo(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	bob := createTestUser(t, db, "bob", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	seedAlbum(t, db, "2020", "/lib/root/2020", &root.ID, nil)
	seedAlbum(t, db, "2021", "/lib/root/2021", &root.ID, nil)
	seedAlbum(t, db, "foreign", "/lib/foreign", nil, bob)
	sid := loginSession(t, h, "alice", "pw")
	base := "/album.php?api=SYNO.PhotoStation.Album&version=1&method=getinfo&PHPSESSID=" + sid

	data := successData(t, doRequest(t, h, http.MethodGet, base+"&additional=item_count", nil)).(map[string]any)
	items := data["items"].([]any)
	require.Len(t, items, 1)
	rootItem := items[0].(map[string]any)
	require.Equal(t, "", rootItem["id"])
	require.Equal(t, "", rootItem["info"].(map[string]any)["sharepath"])
	require.Equal(t, map[string]any{"w": float64(0), "h": float64(0), "hash": ""}, rootItem["cover"])

	two := successData(t, doRequest(t, h, http.MethodGet, base+"&id="+encodeAlbumID("2020")+","+encodeAlbumID("2021"), nil)).(map[string]any)
	twoItems := two["items"].([]any)
	require.Len(t, twoItems, 2)
	require.Equal(t, encodeAlbumID("2020"), twoItems[0].(map[string]any)["id"])
	require.Equal(t, encodeAlbumID("2021"), twoItems[1].(map[string]any)["id"])
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, base+"&id=bad", nil)))
	require.Equal(t, 101, errorCode(t, doRequest(t, h, http.MethodGet, base+"&id="+encodeAlbumID("2020")+",", nil)))
	require.Equal(t, 417, errorCode(t, doRequest(t, h, http.MethodGet, base+"&id="+encodeAlbumID("foreign"), nil)))
	require.Equal(t, 417, errorCode(t, doRequest(t, h, http.MethodGet, base+"&id="+encodeAlbumID("missing"), nil)))
}
