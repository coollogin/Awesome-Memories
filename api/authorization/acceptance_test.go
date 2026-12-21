package authorization_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/dataloader"
	"github.com/photoview/photoview/api/dsphoto"
	"github.com/photoview/photoview/api/graphql/auth"
	graphql_endpoint "github.com/photoview/photoview/api/graphql/endpoint"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/routes"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAcceptanceDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:acceptance_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

func acceptanceUser(t *testing.T, db *gorm.DB, username string, admin bool) *models.User {
	t.Helper()
	password := "pw"
	user, err := models.RegisterUser(db, username, &password, admin)
	require.NoError(t, err)
	return user
}

func configureAcceptanceCache(t *testing.T) {
	t.Helper()
	original := utils.GetTestCachePath()
	utils.ConfigureTestCache(t.TempDir())
	t.Cleanup(func() {
		utils.ConfigureTestCache(original)
	})
}

func acceptanceMedia(t *testing.T, db *gorm.DB, album models.Album, kind models.MediaType, filename, originalContent string) models.Media {
	t.Helper()
	mediaPath := filepath.Join(album.Path, filename)
	require.NoError(t, os.MkdirAll(filepath.Dir(mediaPath), 0755))
	require.NoError(t, os.WriteFile(mediaPath, []byte(originalContent), 0644))
	media := models.Media{
		Title:    filename,
		Path:     mediaPath,
		AlbumID:  album.ID,
		DateShot: time.Now(),
		Type:     kind,
	}
	require.NoError(t, db.Create(&media).Error)
	return media
}

func acceptanceMediaURL(t *testing.T, db *gorm.DB, media models.Media, purpose models.MediaPurpose, name, contentType, content string) {
	t.Helper()
	mediaURL := models.MediaURL{
		MediaID:     media.ID,
		MediaName:   name,
		Width:       1000,
		Height:      800,
		Purpose:     purpose,
		ContentType: contentType,
		FileSize:    int64(len(content)),
	}
	require.NoError(t, db.Create(&mediaURL).Error)
	var cachedPath string
	if purpose == models.MediaOriginal {
		cachedPath = media.Path
	} else {
		cachedPath = filepath.Join(utils.MediaCachePath(), strconv.Itoa(media.AlbumID), strconv.Itoa(media.ID), name)
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(cachedPath), 0755))
	require.NoError(t, os.WriteFile(cachedPath, []byte(content), 0644))
}

func acceptanceRouter(db *gorm.DB) *mux.Router {
	root := mux.NewRouter()
	routes.RegisterPhotoRoutes(db, root.PathPrefix("/photo").Subrouter())
	routes.RegisterVideoRoutes(db, root.PathPrefix("/video").Subrouter())
	routes.RegisterDownloadRoutes(db, root.PathPrefix("/download").Subrouter())
	return root
}

func acceptanceRouteRequest(target string, user *models.User) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if user != nil {
		req = req.WithContext(auth.AddUserToContext(req.Context(), user))
	}
	return req
}

func acceptanceRouteServe(router *mux.Router, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type acceptanceFaceDetector struct{}

func (acceptanceFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error { return nil }
func (acceptanceFaceDetector) DetectFaces(*gorm.DB, *models.Media) error {
	return nil
}
func (acceptanceFaceDetector) DeleteFacesForAlbums(*gorm.DB, []int) error { return nil }
func (acceptanceFaceDetector) MergeCategories(int32, int32)               {}
func (acceptanceFaceDetector) MergeImageFaces([]int, int32)               {}
func (acceptanceFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	return []*models.ImageFace{}, nil
}

func acceptanceGraphQL(t *testing.T, db *gorm.DB, user *models.User, query string, variables map[string]any) map[string]json.RawMessage {
	t.Helper()
	token, err := user.GenerateAccessToken(db)
	require.NoError(t, err)

	payload := map[string]any{"query": query}
	if variables != nil {
		payload["variables"] = variables
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	handler := dataloader.Middleware(db)(auth.Middleware(db)(graphql_endpoint.GraphqlEndpoint(db, nil)))
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "auth-token", Value: token.Value})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var response struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response), rec.Body.String())
	require.Empty(t, response.Errors, rec.Body.String())
	return response.Data
}

func acceptanceDSLogin(t *testing.T, handler http.Handler, username, password string) string {
	t.Helper()
	form := url.Values{
		"api":      {"SYNO.PhotoStation.Auth"},
		"method":   {"login"},
		"version":  {"1"},
		"username": {username},
		"password": {password},
	}
	req := httptest.NewRequest(http.MethodPost, "/auth.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			SID string `json:"sid"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	require.True(t, envelope.Success, rec.Body.String())
	require.Len(t, envelope.Data.SID, 64)
	return envelope.Data.SID
}

func acceptanceDSGet(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func acceptanceDSListTotal(t *testing.T, rec *httptest.ResponseRecorder) float64 {
	t.Helper()
	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			Total float64 `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	require.True(t, envelope.Success, rec.Body.String())
	return envelope.Data.Total
}

func acceptanceDSErrorCode(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	var envelope struct {
		Success bool `json:"success"`
		Error   struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	require.False(t, envelope.Success, rec.Body.String())
	return envelope.Error.Code
}

func acceptanceDSMediaID(kind, albumSharepath, filename string) string {
	return kind + "_" + hex.EncodeToString([]byte(albumSharepath)) + "_" + hex.EncodeToString([]byte(filename))
}

func TestAcceptanceLegacyMigrationPreservesAccessAndShareScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:legacy_acceptance_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	require.NoError(t, db.SetupJoinTable(&models.User{}, "Albums", &models.UserAlbums{}))
	require.NoError(t, db.AutoMigrate(
		&models.User{},
		&models.Album{},
		&models.Media{},
		&models.MediaURL{},
		&models.ShareToken{},
		&models.UserAlbums{},
	))
	require.False(t, db.Migrator().HasTable(&models.AlbumACLEntry{}))
	require.False(t, db.Migrator().HasTable(&models.AuditEvent{}))

	owner := testUser(t, db, "legacy-owner", false)
	root := testAlbum(t, db, "legacy-root", "/legacy/root", nil)
	child := testAlbum(t, db, "legacy-child", "/legacy/root/child", &root)
	sibling := testAlbum(t, db, "legacy-sibling", "/legacy/sibling", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	childMedia := testMedia(t, db, child.ID, "/legacy/root/child/legacy.jpg")

	legacyToken := models.ShareToken{Value: "legacy8c", OwnerID: owner.ID, AlbumID: &root.ID}
	require.NoError(t, db.Create(&legacyToken).Error)
	nilNilToken := models.ShareToken{Value: "nilnil00", OwnerID: owner.ID}
	require.NoError(t, db.Create(&nilNilToken).Error)

	require.NoError(t, database.MigrateDatabase(db))
	require.True(t, db.Migrator().HasTable(&models.AlbumACLEntry{}))
	require.True(t, db.Migrator().HasTable(&models.AuditEvent{}))

	service := authorization.NewService(db)
	decision, err := service.Decide(owner, child.ID, authorization.PermissionRead)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, authorization.SourceLegacyOwner, decision.Source)

	accessibleIDs, err := service.AccessibleAlbumIDs(owner, authorization.PermissionRead)
	require.NoError(t, err)
	require.ElementsMatch(t, []int{root.ID, child.ID}, accessibleIDs)
	require.NotContains(t, accessibleIDs, sibling.ID)

	state, err := service.ValidateShareToken("legacy8c", time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, root.ID, state.ScopeAlbumID)

	allowed, err := service.CanShareToken(state, child.ID, nil, authorization.PermissionRead)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = service.CanShareToken(state, child.ID, &childMedia.ID, authorization.PermissionRead)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = service.CanShareToken(state, sibling.ID, nil, authorization.PermissionRead)
	require.NoError(t, err)
	require.False(t, allowed)

	_, err = service.ValidateShareToken("nilnil00", time.Now().UTC())
	require.True(t, errors.Is(err, authorization.ErrShareInvalid))
}

func TestAcceptanceClosedAlbumHiddenEverywhere(t *testing.T) {
	db := openAcceptanceDB(t)
	configureAcceptanceCache(t)

	owner := acceptanceUser(t, db, "closed-owner", false)
	closed := acceptanceUser(t, db, "closed-user", false)

	rootPath := filepath.Join(t.TempDir(), "closed-root")
	root := testAlbum(t, db, "closed-root", rootPath, nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))

	photo := acceptanceMedia(t, db, root, models.MediaTypePhoto, "accept-photo.jpg", "original-photo")
	acceptanceMediaURL(t, db, photo, models.MediaOriginal, "accept-photo-original.jpg", "image/jpeg", "original-photo")
	acceptanceMediaURL(t, db, photo, models.PhotoThumbnail, "accept-photo-thumb.jpg", "image/jpeg", "thumb-photo")

	video := acceptanceMedia(t, db, root, models.MediaTypeVideo, "accept-video.mp4", "original-video")
	acceptanceMediaURL(t, db, video, models.MediaOriginal, "accept-video-original.mp4", "video/mp4", "original-video")
	acceptanceMediaURL(t, db, video, models.VideoWeb, "accept-video-web.mp4", "video/mp4", "video-web")

	service := authorization.NewService(db)
	accessibleIDs, err := service.AccessibleAlbumIDs(closed, authorization.PermissionRead)
	require.NoError(t, err)
	require.Empty(t, accessibleIDs)

	albums, err := actions.MyAlbums(db, closed, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, albums)
	media, err := actions.MyMedia(db, closed, nil, nil)
	require.NoError(t, err)
	require.Empty(t, media)
	timeline, err := actions.MyTimeline(db, closed, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, timeline)
	searchResult, err := actions.Search(db, "accept", closed, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Empty(t, searchResult.Albums)
	require.Empty(t, searchResult.Media)
	_, err = actions.Album(db, closed, root.ID)
	require.EqualError(t, err, "forbidden")

	originalFaceDetector := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = acceptanceFaceDetector{}
	t.Cleanup(func() {
		face_detection.GlobalFaceDetector = originalFaceDetector
	})

	graphqlQuery := `query ClosedCheck($q: String!) {
		myAlbums { id }
		myMedia { id }
		myTimeline { id }
		search(query: $q) { query albums { id } media { id } }
		myMediaGeoJson
		myFaceGroups { id }
	}`
	data := acceptanceGraphQL(t, db, closed, graphqlQuery, map[string]any{"q": "accept"})

	var ids []struct {
		ID int `json:"id"`
	}
	for _, field := range []string{"myAlbums", "myMedia", "myTimeline", "myFaceGroups"} {
		require.NoError(t, json.Unmarshal(data[field], &ids), field)
		require.Empty(t, ids, field)
		ids = nil
	}
	var searchPayload struct {
		Query  string `json:"query"`
		Albums []struct {
			ID int `json:"id"`
		} `json:"albums"`
		Media []struct {
			ID int `json:"id"`
		} `json:"media"`
	}
	require.NoError(t, json.Unmarshal(data["search"], &searchPayload))
	require.Equal(t, "accept", searchPayload.Query)
	require.Empty(t, searchPayload.Albums)
	require.Empty(t, searchPayload.Media)
	var geoPayload struct {
		Type     string            `json:"type"`
		Features []json.RawMessage `json:"features"`
	}
	require.NoError(t, json.Unmarshal(data["myMediaGeoJson"], &geoPayload))
	require.Equal(t, "FeatureCollection", geoPayload.Type)
	require.Empty(t, geoPayload.Features)

	router := acceptanceRouter(db)
	closedRequests := []struct {
		name string
		path string
	}{
		{name: "preview", path: "/photo/accept-photo-thumb.jpg"},
		{name: "original", path: "/photo/accept-photo-original.jpg"},
		{name: "video", path: "/video/accept-video-web.mp4"},
		{name: "download", path: fmt.Sprintf("/download/album/%d/original", root.ID)},
	}
	for _, test := range closedRequests {
		t.Run("closed REST "+test.name, func(t *testing.T) {
			rec := acceptanceRouteServe(router, acceptanceRouteRequest(test.path, closed))
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.Equal(t, "invalid credentials", rec.Body.String())
		})
	}
	for _, path := range []string{"/photo/accept-photo-thumb.jpg", "/photo/accept-photo-original.jpg"} {
		t.Run("anonymous REST "+path, func(t *testing.T) {
			rec := acceptanceRouteServe(router, acceptanceRouteRequest(path, nil))
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.Equal(t, "unauthorized", rec.Body.String())
		})
	}
	rec := acceptanceRouteServe(router, acceptanceRouteRequest("/photo/accept-photo-thumb.jpg?token=invalid", nil))
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.Equal(t, "unauthorized", rec.Body.String())

	ownerPreview := acceptanceRouteServe(router, acceptanceRouteRequest("/photo/accept-photo-thumb.jpg", owner))
	require.Equal(t, http.StatusOK, ownerPreview.Code, ownerPreview.Body.String())
	require.Equal(t, "thumb-photo", ownerPreview.Body.String())

	dsHandler := dsphoto.NewHandler(db)
	sid := acceptanceDSLogin(t, dsHandler, "closed-user", "pw")
	albumBase := "/album.php?api=SYNO.PhotoStation.Album&version=1&PHPSESSID=" + sid
	photoBase := "/photo.php?api=SYNO.PhotoStation.Photo&version=1&PHPSESSID=" + sid
	downloadBase := "/download.php?api=SYNO.PhotoStation.Download&version=1&PHPSESSID=" + sid
	thumbBase := "/thumb.php?api=SYNO.PhotoStation.Thumb&method=get&version=1&PHPSESSID=" + sid
	photoID := acceptanceDSMediaID("photo", "", "accept-photo.jpg")
	videoID := acceptanceDSMediaID("video", "", "accept-video.mp4")

	require.Equal(t, float64(0), acceptanceDSListTotal(t, acceptanceDSGet(t, dsHandler, albumBase+"&method=list&type=album&limit=10&offset=0")))
	require.Equal(t, float64(0), acceptanceDSListTotal(t, acceptanceDSGet(t, dsHandler, photoBase+"&method=list&type=photo&limit=10&offset=0")))
	require.Equal(t, 502, acceptanceDSErrorCode(t, acceptanceDSGet(t, dsHandler, thumbBase+"&id="+photoID+"&size=small")))
	require.Equal(t, 507, acceptanceDSErrorCode(t, acceptanceDSGet(t, dsHandler, downloadBase+"&method=getphoto&id="+photoID)))
	require.Equal(t, 507, acceptanceDSErrorCode(t, acceptanceDSGet(t, dsHandler, downloadBase+"&method=getvideo&id="+videoID)))
}

func TestAcceptanceWebOriginalHighResPreviewUsesReadPermission(t *testing.T) {
	db := openAcceptanceDB(t)
	configureAcceptanceCache(t)

	owner := acceptanceUser(t, db, "preview-owner", false)
	reader := acceptanceUser(t, db, "preview-reader", false)
	admin := acceptanceUser(t, db, "preview-admin", true)

	rootPath := filepath.Join(t.TempDir(), "preview-root")
	root := testAlbum(t, db, "preview-root", rootPath, nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: root.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)

	photo := acceptanceMedia(t, db, root, models.MediaTypePhoto, "accept-preview.jpg", "original-photo")
	acceptanceMediaURL(t, db, photo, models.MediaOriginal, "accept-preview-original.jpg", "image/jpeg", "original-photo")
	acceptanceMediaURL(t, db, photo, models.PhotoThumbnail, "accept-preview-thumb.jpg", "image/jpeg", "thumb-photo")

	query := `query PreviewMedia($id: ID!) {
		media(id: $id) {
			highRes { url }
			thumbnail { url }
			downloads { title mediaUrl { url } }
		}
	}`

	type mediaURLPayload struct {
		URL string `json:"url"`
	}
	type downloadPayload struct {
		Title    string          `json:"title"`
		MediaURL mediaURLPayload `json:"mediaUrl"`
	}
	type mediaPayload struct {
		HighRes   *mediaURLPayload  `json:"highRes"`
		Thumbnail *mediaURLPayload  `json:"thumbnail"`
		Downloads []downloadPayload `json:"downloads"`
	}

	queryMedia := func(t *testing.T, user *models.User) mediaPayload {
		t.Helper()
		data := acceptanceGraphQL(t, db, user, query, map[string]any{"id": strconv.Itoa(photo.ID)})
		var media mediaPayload
		require.NoError(t, json.Unmarshal(data["media"], &media))
		return media
	}
	previewRoutePath := func(t *testing.T, media mediaPayload) string {
		t.Helper()
		require.NotNil(t, media.HighRes)
		parsed, err := url.Parse(media.HighRes.URL)
		require.NoError(t, err)
		require.True(t, strings.HasSuffix(parsed.Path, "/photo/preview/accept-preview-original.jpg"), media.HighRes.URL)
		routePath := parsed.Path
		if strings.HasPrefix(routePath, "/api/") {
			routePath = strings.TrimPrefix(routePath, "/api")
		}
		return routePath
	}

	router := acceptanceRouter(db)

	readerMedia := queryMedia(t, reader)
	require.NotNil(t, readerMedia.HighRes)
	require.NotEqual(t, readerMedia.HighRes.URL, readerMedia.Thumbnail.URL)
	for _, download := range readerMedia.Downloads {
		require.NotEqual(t, "Original", download.Title)
	}
	readerPreview := acceptanceRouteServe(router, acceptanceRouteRequest(previewRoutePath(t, readerMedia), reader))
	require.Equal(t, http.StatusOK, readerPreview.Code, readerPreview.Body.String())
	require.Equal(t, "original-photo", readerPreview.Body.String())

	readerOriginal := acceptanceRouteServe(router, acceptanceRouteRequest("/photo/accept-preview-original.jpg", reader))
	require.Equal(t, http.StatusForbidden, readerOriginal.Code, readerOriginal.Body.String())

	adminMedia := queryMedia(t, admin)
	adminPreview := acceptanceRouteServe(router, acceptanceRouteRequest(previewRoutePath(t, adminMedia), admin))
	require.Equal(t, http.StatusOK, adminPreview.Code, adminPreview.Body.String())
	require.Equal(t, "original-photo", adminPreview.Body.String())

	foundOriginal := false
	for _, download := range adminMedia.Downloads {
		if download.Title == "Original" {
			foundOriginal = true
		}
	}
	require.True(t, foundOriginal)
}

func TestAcceptanceRevocationAndManageRemoval(t *testing.T) {
	db := openAcceptanceDB(t)
	configureAcceptanceCache(t)

	owner := acceptanceUser(t, db, "revoke-owner", false)
	admin := acceptanceUser(t, db, "revoke-admin", true)
	manager := acceptanceUser(t, db, "revoke-manager", false)
	target := acceptanceUser(t, db, "revoke-target", false)

	rootPath := filepath.Join(t.TempDir(), "revoke-root")
	root := testAlbum(t, db, "revoke-root", rootPath, nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))

	photo := acceptanceMedia(t, db, root, models.MediaTypePhoto, "accept-revoke.jpg", "original-content")
	acceptanceMediaURL(t, db, photo, models.MediaOriginal, "accept-revoke-original.jpg", "image/jpeg", "original-content")
	acceptanceMediaURL(t, db, photo, models.PhotoThumbnail, "accept-revoke-thumb.jpg", "image/jpeg", "thumb-content")

	router := acceptanceRouter(db)
	share, err := actions.AddAlbumShare(db, owner, root.ID, nil, nil, nil)
	require.NoError(t, err)
	sharePath := "/photo/accept-revoke-thumb.jpg?token=" + url.QueryEscape(share.Value)
	shareRec := acceptanceRouteServe(router, acceptanceRouteRequest(sharePath, nil))
	require.Equal(t, http.StatusOK, shareRec.Code, shareRec.Body.String())
	require.Equal(t, "thumb-content", shareRec.Body.String())

	service := authorization.NewService(db)
	_, err = service.ValidateShareToken(share.Value, time.Now().UTC())
	require.NoError(t, err)

	_, err = actions.SetAlbumACL(db, admin, root.ID, owner.ID, 0,
		authorization.PermissionRead|authorization.PermissionDownload|authorization.PermissionShare)
	require.NoError(t, err)

	_, err = service.ValidateShareToken(share.Value, time.Now().UTC())
	require.True(t, errors.Is(err, authorization.ErrShareInvalid))

	shareRec = acceptanceRouteServe(router, acceptanceRouteRequest(sharePath, nil))
	require.Equal(t, http.StatusForbidden, shareRec.Code, shareRec.Body.String())
	require.Equal(t, "unauthorized", shareRec.Body.String())

	for _, test := range []struct {
		name string
		path string
	}{
		{name: "preview", path: "/photo/accept-revoke-thumb.jpg"},
		{name: "original", path: "/photo/accept-revoke-original.jpg"},
		{name: "download", path: fmt.Sprintf("/download/album/%d/original", root.ID)},
	} {
		t.Run("revoked REST "+test.name, func(t *testing.T) {
			rec := acceptanceRouteServe(router, acceptanceRouteRequest(test.path, owner))
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.Equal(t, "invalid credentials", rec.Body.String())
		})
	}

	_, err = actions.SetAlbumACL(db, admin, root.ID, manager.ID,
		authorization.PermissionRead|authorization.PermissionManage, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, manager, root.ID, target.ID, authorization.PermissionRead, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")
	_, err = actions.SetAlbumACL(db, admin, root.ID, manager.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, manager, root.ID, target.ID, authorization.PermissionDownload, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")

	adminRec := acceptanceRouteServe(router, acceptanceRouteRequest("/photo/accept-revoke-original.jpg", admin))
	require.Equal(t, http.StatusOK, adminRec.Code, adminRec.Body.String())
	require.Equal(t, "original-content", adminRec.Body.String())
	adminAlbumRec := acceptanceRouteServe(router, acceptanceRouteRequest(fmt.Sprintf("/download/album/%d/original", root.ID), admin))
	require.Equal(t, http.StatusOK, adminAlbumRec.Code, adminAlbumRec.Body.String())

	dsHandler := dsphoto.NewHandler(db)
	adminSID := acceptanceDSLogin(t, dsHandler, "revoke-admin", "pw")
	adminPhotoID := acceptanceDSMediaID("photo", "", "accept-revoke.jpg")
	dsAdminRec := acceptanceDSGet(t, dsHandler, "/download.php?api=SYNO.PhotoStation.Download&version=1&PHPSESSID="+adminSID+"&method=getphoto&id="+adminPhotoID)
	require.Equal(t, http.StatusOK, dsAdminRec.Code, dsAdminRec.Body.String())
	require.Equal(t, "original-content", dsAdminRec.Body.String())

	var bypassEvents []models.AuditEvent
	require.NoError(t, db.Where("action = ? AND target_type = ?", "admin.bypass", "media").Find(&bypassEvents).Error)
	require.NotEmpty(t, bypassEvents)
	operations := make([]string, 0, len(bypassEvents))
	for _, event := range bypassEvents {
		var details struct {
			Operation string `json:"operation"`
		}
		require.NoError(t, json.Unmarshal([]byte(event.Details), &details))
		operations = append(operations, details.Operation)
		require.Equal(t, "revoke-admin", event.ActorUsername)
	}
	require.ElementsMatch(t, []string{"download", "getphoto"}, operations)

	var albumBypassEvents []models.AuditEvent
	require.NoError(t, db.Where("action = ? AND target_type = ?", "admin.bypass", "album").Find(&albumBypassEvents).Error)
	albumDownloadAudited := false
	for _, event := range albumBypassEvents {
		if strings.Contains(event.Details, `"operation":"download"`) {
			albumDownloadAudited = true
		}
	}
	require.True(t, albumDownloadAudited)
}

func TestAcceptanceAuditAndCascades(t *testing.T) {
	db := openAcceptanceDB(t)
	configureAcceptanceCache(t)

	admin := acceptanceUser(t, db, "audit-admin", true)
	owner := acceptanceUser(t, db, "audit-owner", false)
	target := acceptanceUser(t, db, "audit-target", false)
	actor := acceptanceUser(t, db, "audit-actor", false)

	rootPath := filepath.Join(t.TempDir(), "audit-root")
	root := testAlbum(t, db, "audit-root", rootPath, nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&root))

	_, err := actions.SetAlbumACL(db, admin, root.ID, target.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	deleted, err := actions.DeleteAlbumACL(db, admin, root.ID, target.ID)
	require.NoError(t, err)
	require.True(t, deleted)

	password := "accept-secret-password"
	passwordShare, err := actions.AddAlbumShare(db, owner, root.ID, nil, &password, nil)
	require.NoError(t, err)
	_, err = actions.DeleteShareToken(db, owner, passwordShare.Value)
	require.NoError(t, err)

	_, err = actions.SetAlbumACL(db, admin, root.ID, actor.ID,
		authorization.PermissionRead|authorization.PermissionManage|authorization.PermissionShare, 0)
	require.NoError(t, err)
	_, err = actions.SetAlbumACL(db, actor, root.ID, target.ID, authorization.PermissionRead, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID:         root.ID,
		UserID:          &target.ID,
		AllowMask:       int(authorization.PermissionRead),
		CreatedByUserID: &actor.ID,
		UpdatedByUserID: &actor.ID,
	}).Error)
	actorShare, err := actions.AddAlbumShare(db, actor, root.ID, nil, nil, nil)
	require.NoError(t, err)
	adminShare, err := actions.AddAlbumShare(db, admin, root.ID, nil, nil, nil)
	require.NoError(t, err)

	var events []models.AuditEvent
	require.NoError(t, db.Order("id ASC").Find(&events).Error)
	require.NotEmpty(t, events)

	actionCounts := map[string]int{}
	secrets := []string{passwordShare.Value, actorShare.Value, adminShare.Value, password}
	if passwordShare.Password != nil {
		secrets = append(secrets, *passwordShare.Password)
	}
	adminBypasses := 0
	for _, event := range events {
		actionCounts[event.Action]++
		for _, secret := range secrets {
			require.NotContains(t, event.Details, secret)
		}
		require.NotContains(t, strings.ToLower(event.Details), "token=")
		if event.Action == "admin.bypass" {
			adminBypasses++
			require.Equal(t, "audit-admin", event.ActorUsername)
			require.NotNil(t, event.ActorUserID)
			require.Equal(t, admin.ID, *event.ActorUserID)
		}
	}
	require.GreaterOrEqual(t, actionCounts["acl.set"], 2)
	require.Equal(t, 1, actionCounts["acl.delete"])
	require.GreaterOrEqual(t, actionCounts["share.create"], 3)
	require.Equal(t, 1, actionCounts["share.delete"])
	require.GreaterOrEqual(t, adminBypasses, 1)

	cascadeAlbum := testAlbum(t, db, "cascade-album", filepath.Join(t.TempDir(), "cascade-album"), nil)
	_, err = actions.SetAlbumACL(db, admin, cascadeAlbum.ID, target.ID, authorization.PermissionRead, 0)
	require.NoError(t, err)
	_, err = actions.AddAlbumShare(db, admin, cascadeAlbum.ID, nil, nil, nil)
	require.NoError(t, err)
	require.NoError(t, db.Delete(&cascadeAlbum).Error)

	var count int64
	require.NoError(t, db.Model(&models.AlbumACLEntry{}).Where("album_id = ?", cascadeAlbum.ID).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&models.ShareToken{}).Where("album_id = ?", cascadeAlbum.ID).Count(&count).Error)
	require.Zero(t, count)

	_, err = actions.DeleteUser(db, actor.ID)
	require.NoError(t, err)
	require.NoError(t, db.Model(&models.ShareToken{}).Where("owner_id = ?", actor.ID).Count(&count).Error)
	require.Zero(t, count)

	var actorEvents []models.AuditEvent
	require.NoError(t, db.Where("actor_username = ?", "audit-actor").Find(&actorEvents).Error)
	require.NotEmpty(t, actorEvents)
	for _, event := range actorEvents {
		require.Nil(t, event.ActorUserID)
	}

	var targetEntry models.AlbumACLEntry
	require.NoError(t, db.Where("album_id = ? AND user_id = ?", root.ID, target.ID).First(&targetEntry).Error)
	require.Nil(t, targetEntry.CreatedByUserID)
	require.Nil(t, targetEntry.UpdatedByUserID)
}
