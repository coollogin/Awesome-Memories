package dsphoto

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testHandler(t *testing.T) (*handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:dsphoto_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	return newHandler(db), db
}

func createTestUser(t *testing.T, db *gorm.DB, username, password string, admin bool) *models.User {
	t.Helper()
	u, err := models.RegisterUser(db, username, &password, admin)
	require.NoError(t, err)
	return u
}

func serve(h http.Handler, method, target string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func doRequest(t *testing.T, h http.Handler, method, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if len(form) > 0 {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if len(form) > 0 {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	var env struct {
		Success bool `json:"success"`
		Error   struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "body: %s", rec.Body.String())
	require.False(t, env.Success, "expected error response, body: %s", rec.Body.String())
	return env.Error.Code
}

func successData(t *testing.T, rec *httptest.ResponseRecorder) any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "body: %s", rec.Body.String())
	ok, _ := env["success"].(bool)
	require.True(t, ok, "expected success response, body: %s", rec.Body.String())
	return env["data"]
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func loginSession(t *testing.T, h http.Handler, username, password string) string {
	t.Helper()
	rec := doRequest(t, h, http.MethodPost, "/auth.php", url.Values{
		"api":      {"SYNO.PhotoStation.Auth"},
		"method":   {"login"},
		"version":  {"1"},
		"username": {username},
		"password": {password},
	})
	require.Equal(t, http.StatusOK, rec.Code)
	data := successData(t, rec).(map[string]any)
	sid, _ := data["sid"].(string)
	require.Len(t, sid, 64)
	return sid
}

func requireCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	var found *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			found = c
			break
		}
	}
	require.NotNil(t, found, "missing cookie %s", name)
	if found.MaxAge < 0 {
		found.MaxAge = 0
	}
	return found
}

func doRequestWithCookie(t *testing.T, h http.Handler, target string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func seedAlbum(t *testing.T, db *gorm.DB, title, albumPath string, parentID *int, owner *models.User) models.Album {
	t.Helper()
	album := models.Album{
		Title:         title,
		Path:          albumPath,
		ParentAlbumID: parentID,
	}
	require.NoError(t, db.Create(&album).Error)
	if owner != nil {
		require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	}
	return album
}

func seedMedia(t *testing.T, db *gorm.DB, album models.Album, kind, filename string, date time.Time, exif *models.MediaEXIF) models.Media {
	t.Helper()
	var exifID *int
	if exif != nil {
		require.NoError(t, db.Create(exif).Error)
		exifID = &exif.ID
	}
	media := models.Media{
		Title:    filename,
		Path:     filepath.Join(album.Path, filename),
		AlbumID:  album.ID,
		Type:     models.MediaType(kind),
		DateShot: date,
		ExifID:   exifID,
	}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func ptr[T any](v T) *T { return &v }

func hexOf(s string) string {
	return hex.EncodeToString([]byte(s))
}

func mustAlbumSharepath(t *testing.T, lib *library, album *models.Album) string {
	t.Helper()
	sharepath, err := lib.albumSharepath(album)
	require.NoError(t, err)
	return sharepath
}

func seedMediaURL(t *testing.T, db *gorm.DB, m *models.Media, purpose models.MediaPurpose, mediaName string, width, height int, fileSize int64) models.MediaURL {
	t.Helper()
	u := models.MediaURL{
		MediaID:     m.ID,
		MediaName:   mediaName,
		Width:       width,
		Height:      height,
		Purpose:     purpose,
		ContentType: mime.TypeByExtension(filepath.Ext(mediaName)),
		FileSize:    fileSize,
	}
	require.NoError(t, db.Create(&u).Error)
	return u
}

func marshalToMap(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func seedMediaWithURLs(t *testing.T, db *gorm.DB, album models.Album, kind, filename string) models.Media {
	t.Helper()
	m := seedMedia(t, db, album, kind, filename, time.Unix(1500000000, 0), nil)
	write := func(p string, data []byte) {
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, data, 0o644))
	}
	origData := []byte("original:" + filename)
	write(m.Path, origData)
	seedMediaURL(t, db, &m, models.MediaOriginal, filename, 400, 300, int64(len(origData)))
	thumbPurpose, thumbName := models.PhotoThumbnail, "thumb.jpg"
	if kind == "video" {
		thumbPurpose, thumbName = models.VideoThumbnail, "vthumb.jpg"
	}
	tu := seedMediaURL(t, db, &m, thumbPurpose, thumbName, 120, 90, 8)
	write(mustCachedPath(t, &tu, &m), []byte("thumb:"+filename))
	if kind == "photo" {
		hu := seedMediaURL(t, db, &m, models.PhotoHighRes, "high"+filepath.Ext(filename), 800, 600, 6)
		write(mustCachedPath(t, &hu, &m), []byte("high:"+filename))
	}
	require.NoError(t, db.Preload("MediaURL").Find(&m, m.ID).Error)
	return m
}

func findURL(t *testing.T, m *models.Media, purpose models.MediaPurpose) models.MediaURL {
	t.Helper()
	for _, u := range m.MediaURL {
		if u.Purpose == purpose {
			return u
		}
	}
	t.Fatalf("media %d: no URL with purpose %q", m.ID, purpose)
	return models.MediaURL{}
}

func mustCachedPath(t *testing.T, u *models.MediaURL, m *models.Media) string {
	t.Helper()
	cp := *u
	cp.Media = m
	p, err := cp.CachedPath()
	require.NoError(t, err)
	return p
}

func snapshotState(t *testing.T, db *gorm.DB, dirs ...string) string {
	t.Helper()
	tables, err := db.Migrator().GetTables()
	require.NoError(t, err)
	sort.Strings(tables)
	var b strings.Builder
	for _, table := range tables {
		if table == "dsphoto_sessions" {
			continue
		}
		var n int64
		require.NoError(t, db.Table(table).Count(&n).Error)
		fmt.Fprintf(&b, "table:%s=%d\n", table, n)
	}
	hashFiles := func(dir string) {
		var files []string
		require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				files = append(files, p)
			}
			return nil
		}))
		sort.Strings(files)
		for _, p := range files {
			data, err := os.ReadFile(p)
			require.NoError(t, err)
			fmt.Fprintf(&b, "file:%s=%x\n", p, sha256.Sum256(data))
		}
	}
	for _, dir := range dirs {
		hashFiles(dir)
	}
	return b.String()
}
