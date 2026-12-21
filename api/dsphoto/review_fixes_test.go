package dsphoto

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type queryEvent struct {
	sql  string
	vars []any
}

func captureQueries(t *testing.T, db *gorm.DB) *[]queryEvent {
	t.Helper()
	events := &[]queryEvent{}
	var mu sync.Mutex
	record := func(tx *gorm.DB) {
		if tx == nil || tx.Statement == nil {
			return
		}
		sql := tx.Statement.SQL.String()
		if sql == "" {
			return
		}
		vars := append([]any(nil), tx.Statement.Vars...)
		mu.Lock()
		*events = append(*events, queryEvent{sql: sql, vars: vars})
		mu.Unlock()
	}
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:capture_query", record))
	require.NoError(t, db.Callback().Row().After("gorm:row").Register("test:capture_row", record))
	return events
}

func TestPasswordlessLoginReturnsInvalidCredentialsAndCountsTowardRateLimit(t *testing.T) {
	h, db := testHandler(t)
	_, err := models.RegisterUser(db, "nopass", nil, false)
	require.NoError(t, err)
	now := time.Unix(1000, 0).UTC()
	h.now = func() time.Time { return now }
	h.limiter = newLoginLimiter(h.now)

	form := url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
		"username": {"nopass"}, "password": {"anything"},
	}
	for i := 0; i < 10; i++ {
		require.Equal(t, 407, errorCode(t, doRequest(t, h, http.MethodPost, "/auth.php", form)))
	}
	require.Equal(t, 410, errorCode(t, doRequest(t, h, http.MethodPost, "/auth.php", form)))
}

func TestAuthAdminIsAdminAndSecureCookie(t *testing.T) {
	h, db := testHandler(t)
	createTestUser(t, db, "admin", "adminpw", true)

	rec := doRequest(t, h, http.MethodPost, "/auth.php", url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
		"username": {"admin"}, "password": {"adminpw"},
	})
	require.Equal(t, true, successData(t, rec).(map[string]any)["is_admin"])

	form := url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
		"username": {"admin"}, "password": {"adminpw"},
	}
	req := httptest.NewRequest(http.MethodPost, "https://photos.example.com/auth.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.TLS = &tls.ConnectionState{}
	httpsRec := httptest.NewRecorder()
	h.ServeHTTP(httpsRec, req)
	require.Equal(t, http.StatusOK, httpsRec.Code)
	httpsCookie := requireCookie(t, httpsRec, "PHPSESSID")
	require.True(t, httpsCookie.Secure)
	require.Equal(t, 14*24*3600, httpsCookie.MaxAge)
}

func TestAuthIPWideRateLimit(t *testing.T) {
	h, db := testHandler(t)
	createTestUser(t, db, "alice", "secret", false)
	now := time.Unix(1000, 0).UTC()
	h.now = func() time.Time { return now }
	h.limiter = newLoginLimiter(h.now)

	for i := 0; i < 100; i++ {
		form := url.Values{
			"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
			"username": {fmt.Sprintf("nobody-%d", i)},
			"password": {"x"},
		}
		require.Equal(t, 407, errorCode(t, doRequest(t, h, http.MethodPost, "/auth.php", form)))
	}
	blocked := url.Values{
		"api": {"SYNO.PhotoStation.Auth"}, "method": {"login"}, "version": {"1"},
		"username": {"alice"}, "password": {"secret"},
	}
	require.Equal(t, 410, errorCode(t, doRequest(t, h, http.MethodPost, "/auth.php", blocked)))

	now = now.Add(16 * time.Minute)
	require.Equal(t, "alice", successData(t, doRequest(t, h, http.MethodPost, "/auth.php", blocked)).(map[string]any)["username"])
}

func TestHeadErrorResponsesEmptyBodyWithJSONHeaders(t *testing.T) {
	h, _ := testHandler(t)
	targets := []string{
		"/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1&id=" + encodeMediaID(idKindPhoto, "", "x.jpg") + "&size=small",
		"/download.php?api=SYNO.PhotoStation.Download&method=getphoto&version=1&id=" + encodeMediaID(idKindPhoto, "", "x.jpg"),
	}
	for _, target := range targets {
		rec := serve(h, http.MethodHead, target, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Zero(t, rec.Body.Len())
		require.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	}
}

func TestListLimitClampedTo500(t *testing.T) {
	limit, offset, sortBy, direction, code := parseListParams(
		url.Values{"limit": {"501"}, "offset": {"0"}}, []string{"filename"}, "filename")
	require.Equal(t, 500, limit)
	require.Equal(t, 0, offset)
	require.Equal(t, "filename", sortBy)
	require.Equal(t, "asc", direction)
	require.Equal(t, 0, code)

	limit, _, _, _, code = parseListParams(
		url.Values{"limit": {"999999"}, "offset": {"0"}}, []string{"filename"}, "filename")
	require.Equal(t, 500, limit)
	require.Equal(t, 0, code)

	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	seedMedia(t, db, root, "photo", "a.jpg", time.Unix(100, 0), nil)
	seedMedia(t, db, root, "photo", "b.jpg", time.Unix(200, 0), nil)
	sid := loginSession(t, h, "alice", "pw")
	rec := doRequest(t, h, http.MethodGet, "/album.php?api=SYNO.PhotoStation.Album&method=list&version=1&PHPSESSID="+sid+"&type=photo&limit=1000&offset=0", nil)
	data := successData(t, rec).(map[string]any)
	require.Equal(t, float64(2), data["total"])
	require.Len(t, data["items"].([]any), 2)
}

func TestLibrarySharepathCacheAvoidsRepeatedParentQueries(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	child := seedAlbum(t, db, "child", "/lib/root/child", &root.ID, nil)
	grandchild := seedAlbum(t, db, "grandchild", "/lib/root/child/grandchild", &child.ID, nil)
	sibling := seedAlbum(t, db, "sibling", "/lib/root/sibling", &root.ID, nil)

	lib, err := h.loadLibrary(alice)
	require.NoError(t, err)
	events := captureQueries(t, db)

	sp, err := lib.albumSharepath(&grandchild)
	require.NoError(t, err)
	require.Equal(t, "child/grandchild", sp)
	require.LessOrEqual(t, len(*events), 1)

	*events = (*events)[:0]
	sp, err = lib.albumSharepath(&grandchild)
	require.NoError(t, err)
	require.Equal(t, "child/grandchild", sp)
	require.Empty(t, *events)

	sp, err = lib.albumSharepath(&child)
	require.NoError(t, err)
	require.Equal(t, "child", sp)
	require.Empty(t, *events)

	sp, err = lib.albumSharepath(&sibling)
	require.NoError(t, err)
	require.Equal(t, "sibling", sp)
	require.Empty(t, *events)
}

type stubFileInfo struct {
	os.FileInfo
	mod time.Time
}

func (s stubFileInfo) ModTime() time.Time { return s.mod }

func TestAlbumListStatsMediaOnlyForMtimeSort(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	seedMedia(t, db, root, "photo", "a.jpg", time.Unix(1000, 0), nil)
	seedMedia(t, db, root, "photo", "b.jpg", time.Unix(2000, 0), nil)
	sid := loginSession(t, h, "alice", "pw")
	base := "/album.php?api=SYNO.PhotoStation.Album&method=list&version=1&PHPSESSID=" + sid + "&type=photo&limit=10&offset=0"

	calls := 0
	h.statFile = func(p string) (os.FileInfo, error) {
		calls++
		switch filepath.Base(p) {
		case "a.jpg":
			return stubFileInfo{mod: time.Unix(3000, 0)}, nil
		case "b.jpg":
			return stubFileInfo{mod: time.Unix(500, 0)}, nil
		default:
			return nil, os.ErrNotExist
		}
	}

	filenameRec := doRequest(t, h, http.MethodGet, base+"&sort_by=filename", nil)
	require.Equal(t, 0, calls)
	data := successData(t, filenameRec).(map[string]any)
	require.Len(t, data["items"].([]any), 2)

	mtimeRec := doRequest(t, h, http.MethodGet, base+"&sort_by=mtime", nil)
	require.GreaterOrEqual(t, calls, 2)
	data = successData(t, mtimeRec).(map[string]any)
	items := data["items"].([]any)
	require.Len(t, items, 2)
	require.Equal(t, encodeMediaID(idKindPhoto, "", "b.jpg"), items[0].(map[string]any)["id"])
	require.Equal(t, encodeMediaID(idKindPhoto, "", "a.jpg"), items[1].(map[string]any)["id"])
}

func findMediaListQuery(events []queryEvent) *queryEvent {
	for i := range events {
		e := events[i]
		if strings.Contains(e.sql, "media") && strings.Contains(e.sql, "album_id IN") {
			copy := e
			return &copy
		}
	}
	return nil
}

func TestPhotoListGlobalUsesACLAccessibleAlbums(t *testing.T) {
	h, db := testHandler(t)
	alice := createTestUser(t, db, "alice", "pw", false)
	bob := createTestUser(t, db, "bob", "pw", false)
	createTestUser(t, db, "admin", "adminpw", true)
	root := seedAlbum(t, db, "root", "/lib/root", nil, alice)
	child := seedAlbum(t, db, "child", "/lib/root/child", &root.ID, nil)
	seedAlbum(t, db, "sibling", "/lib/root/sibling", &root.ID, nil)
	foreign := seedAlbum(t, db, "foreign", "/lib/foreign", nil, bob)
	seedMedia(t, db, child, "photo", "allowed.jpg", time.Unix(100, 0), nil)
	seedMedia(t, db, foreign, "photo", "secret.jpg", time.Unix(200, 0), nil)

	aliceSID := loginSession(t, h, "alice", "pw")
	events := captureQueries(t, db)
	rec := doRequest(t, h, http.MethodGet, "/photo.php?api=SYNO.PhotoStation.Photo&method=list&version=1&PHPSESSID="+aliceSID+"&type=photo&limit=10&offset=0", nil)
	data := successData(t, rec).(map[string]any)
	require.Equal(t, float64(1), data["total"])
	q := findMediaListQuery(*events)
	require.NotNil(t, q)
	require.Contains(t, strings.ToUpper(q.sql), "ALBUM_ID IN")
	require.NotContains(t, strings.ToUpper(q.sql), "WITH RECURSIVE")
	require.LessOrEqual(t, len(q.vars), 8)

	adminSID := loginSession(t, h, "admin", "adminpw")
	*events = (*events)[:0]
	rec = doRequest(t, h, http.MethodGet, "/photo.php?api=SYNO.PhotoStation.Photo&method=list&version=1&PHPSESSID="+adminSID+"&type=photo&limit=10&offset=0", nil)
	data = successData(t, rec).(map[string]any)
	require.Equal(t, float64(2), data["total"])
	q = findMediaListQuery(*events)
	require.Nil(t, q)
}
