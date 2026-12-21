package routes

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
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
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func configureRouteTestCache(t *testing.T) {
	t.Helper()
	original := utils.GetTestCachePath()
	utils.ConfigureTestCache(t.TempDir())
	t.Cleanup(func() {
		utils.ConfigureTestCache(original)
	})
}

func routeTestUser(t *testing.T, db *gorm.DB, username string, admin bool) *models.User {
	t.Helper()
	user := &models.User{Username: username, Admin: admin}
	require.NoError(t, db.Create(user).Error)
	return user
}

func routeTestAlbum(t *testing.T, db *gorm.DB, title, albumPath string, parent *models.Album) *models.Album {
	t.Helper()
	album := &models.Album{Title: title, Path: albumPath}
	if parent != nil {
		album.ParentAlbumID = &parent.ID
	}
	require.NoError(t, db.Create(album).Error)
	return album
}

func routeTestEntry(t *testing.T, db *gorm.DB, albumID, userID int, allow, deny authorization.Permission) *models.AlbumACLEntry {
	t.Helper()
	entry := &models.AlbumACLEntry{
		AlbumID:   albumID,
		UserID:    &userID,
		AllowMask: int(allow),
		DenyMask:  int(deny),
	}
	require.NoError(t, db.Create(entry).Error)
	return entry
}

func routeTestMedia(t *testing.T, db *gorm.DB, albumID int, title, mediaPath string) *models.Media {
	t.Helper()
	media := &models.Media{
		Title:    title,
		Path:     mediaPath,
		AlbumID:  albumID,
		DateShot: time.Now(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(media).Error)
	return media
}

func routeTestMediaURL(t *testing.T, db *gorm.DB, media *models.Media, name string, purpose models.MediaPurpose, contentType string) *models.MediaURL {
	t.Helper()
	mediaURL := &models.MediaURL{
		MediaID:     media.ID,
		MediaName:   name,
		Width:       1000,
		Height:      800,
		Purpose:     purpose,
		ContentType: contentType,
		FileSize:    1024,
	}
	require.NoError(t, db.Create(mediaURL).Error)
	return mediaURL
}

func writeRouteTestMediaFile(t *testing.T, media *models.Media, mediaURL *models.MediaURL, content string) string {
	t.Helper()
	var cachedPath string
	if mediaURL.Purpose == models.MediaOriginal {
		cachedPath = media.Path
	} else {
		cachedPath = filepath.Join(utils.MediaCachePath(), strconv.Itoa(media.AlbumID), strconv.Itoa(media.ID), mediaURL.MediaName)
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(cachedPath), 0755))
	require.NoError(t, os.WriteFile(cachedPath, []byte(content), 0644))
	return cachedPath
}

func routeTestRequest(target string, user *models.User) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if user != nil {
		req = req.WithContext(auth.AddUserToContext(req.Context(), user))
	}
	return req
}

func routeTestShareRequest(basePath, token, password string, user *models.User) *http.Request {
	separator := "?"
	if strings.Contains(basePath, "?") {
		separator = "&"
	}
	req := routeTestRequest(basePath+separator+"token="+url.QueryEscape(token), user)
	if password != "" {
		req.AddCookie(&http.Cookie{
			Name:  fmt.Sprintf("share-token-pw-%s", token),
			Value: password,
		})
	}
	return req
}

func routeTestServe(router *mux.Router, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func routeTestDownloadRequest(router *mux.Router, albumID int, purpose string, user *models.User, token, password string) *httptest.ResponseRecorder {
	target := fmt.Sprintf("/album/%d/%s", albumID, purpose)
	var req *http.Request
	if token != "" {
		req = routeTestShareRequest(target, token, password, user)
	} else {
		req = routeTestRequest(target, user)
	}
	return routeTestServe(router, req)
}

func readRouteTestZip(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	require.NoError(t, err)
	entries := map[string]string{}
	for _, file := range reader.File {
		rc, err := file.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, err)
		entries[file.Name] = string(data)
	}
	return entries
}

func assertRouteTestZip(t *testing.T, rec *httptest.ResponseRecorder, want map[string]string) {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "application/zip", rec.Header().Get("Content-Type"))
	assert.Equal(t, want, readRouteTestZip(t, rec))
}

func TestPhotoRouteRequiresReadAndOriginalRequiresDownload(t *testing.T) {
	db := test_utils.DatabaseTest(t)
	configureRouteTestCache(t)

	owner := routeTestUser(t, db, "photo-owner", false)
	reader := routeTestUser(t, db, "photo-reader", false)
	downloader := routeTestUser(t, db, "photo-downloader", false)
	closed := routeTestUser(t, db, "photo-closed", false)
	admin := routeTestUser(t, db, "photo-admin", true)

	album := routeTestAlbum(t, db, "Photo Album", "/route-test/photo-album", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	routeTestEntry(t, db, album.ID, reader.ID, authorization.PermissionRead, 0)
	routeTestEntry(t, db, album.ID, downloader.ID, authorization.PermissionDownload, 0)

	media := routeTestMedia(t, db, album.ID, "photo", filepath.Join(t.TempDir(), "source-original.jpg"))
	original := routeTestMediaURL(t, db, media, "route-photo-original.jpg", models.MediaOriginal, "image/jpeg")
	thumbnail := routeTestMediaURL(t, db, media, "route-photo-thumbnail.jpg", models.PhotoThumbnail, "image/jpeg")
	writeRouteTestMediaFile(t, media, original, "original-content")
	writeRouteTestMediaFile(t, media, thumbnail, "thumbnail-content")

	rawMedia := routeTestMedia(t, db, album.ID, "raw", filepath.Join(t.TempDir(), "source-raw.raw"))
	rawOriginal := routeTestMediaURL(t, db, rawMedia, "route-photo-raw.raw", models.MediaOriginal, "image/x-adobe-dng")
	writeRouteTestMediaFile(t, rawMedia, rawOriginal, "raw-content")

	router := mux.NewRouter()
	RegisterPhotoRoutes(db, router)

	tests := []struct {
		name         string
		mediaName    string
		user         *models.User
		expectedCode int
		expectedBody string
	}{
		{name: "reader preview", mediaName: "route-photo-thumbnail.jpg", user: reader, expectedCode: http.StatusOK, expectedBody: "thumbnail-content"},
		{name: "reader original denied", mediaName: "route-photo-original.jpg", user: reader, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "downloader original", mediaName: "route-photo-original.jpg", user: downloader, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "downloader preview denied", mediaName: "route-photo-thumbnail.jpg", user: downloader, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "owner preview", mediaName: "route-photo-thumbnail.jpg", user: owner, expectedCode: http.StatusOK, expectedBody: "thumbnail-content"},
		{name: "owner original", mediaName: "route-photo-original.jpg", user: owner, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "closed preview denied", mediaName: "route-photo-thumbnail.jpg", user: closed, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "admin original", mediaName: "route-photo-original.jpg", user: admin, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "anonymous preview denied", mediaName: "route-photo-thumbnail.jpg", user: nil, expectedCode: http.StatusForbidden, expectedBody: "unauthorized"},
		{name: "anonymous original denied", mediaName: "route-photo-original.jpg", user: nil, expectedCode: http.StatusForbidden, expectedBody: "unauthorized"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := routeTestRequest("/"+test.mediaName, test.user)
			rec := routeTestServe(router, req)
			assert.Equal(t, test.expectedCode, rec.Code)
			assert.Equal(t, test.expectedBody, rec.Body.String())
		})
	}

	previewTests := []struct {
		name         string
		mediaName    string
		user         *models.User
		expectedCode int
		expectedBody string
	}{
		{name: "reader original preview", mediaName: "route-photo-original.jpg", user: reader, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "downloader original preview denied", mediaName: "route-photo-original.jpg", user: downloader, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "owner original preview", mediaName: "route-photo-original.jpg", user: owner, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "admin original preview", mediaName: "route-photo-original.jpg", user: admin, expectedCode: http.StatusOK, expectedBody: "original-content"},
		{name: "closed original preview denied", mediaName: "route-photo-original.jpg", user: closed, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "anonymous original preview denied", mediaName: "route-photo-original.jpg", user: nil, expectedCode: http.StatusForbidden, expectedBody: "unauthorized"},
		{name: "reader non-web original preview denied", mediaName: "route-photo-raw.raw", user: reader, expectedCode: http.StatusNotFound, expectedBody: "404"},
	}

	for _, test := range previewTests {
		t.Run(test.name, func(t *testing.T) {
			req := routeTestRequest("/preview/"+test.mediaName, test.user)
			rec := routeTestServe(router, req)
			assert.Equal(t, test.expectedCode, rec.Code)
			assert.Equal(t, test.expectedBody, rec.Body.String())
		})
	}
}

func TestVideoRouteRequiresRead(t *testing.T) {
	db := test_utils.DatabaseTest(t)
	configureRouteTestCache(t)

	owner := routeTestUser(t, db, "video-owner", false)
	reader := routeTestUser(t, db, "video-reader", false)
	downloader := routeTestUser(t, db, "video-downloader", false)
	closed := routeTestUser(t, db, "video-closed", false)
	admin := routeTestUser(t, db, "video-admin", true)

	album := routeTestAlbum(t, db, "Video Album", "/route-test/video-album", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	routeTestEntry(t, db, album.ID, reader.ID, authorization.PermissionRead, 0)
	routeTestEntry(t, db, album.ID, downloader.ID, authorization.PermissionDownload, 0)

	media := routeTestMedia(t, db, album.ID, "video", filepath.Join(t.TempDir(), "source-video.mp4"))
	videoURL := routeTestMediaURL(t, db, media, "route-video-read.mp4", models.VideoWeb, "video/mp4")
	writeRouteTestMediaFile(t, media, videoURL, "video-content")

	router := mux.NewRouter()
	RegisterVideoRoutes(db, router)

	tests := []struct {
		name         string
		user         *models.User
		expectedCode int
		expectedBody string
	}{
		{name: "owner", user: owner, expectedCode: http.StatusOK, expectedBody: "video-content"},
		{name: "reader", user: reader, expectedCode: http.StatusOK, expectedBody: "video-content"},
		{name: "downloader denied", user: downloader, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "closed denied", user: closed, expectedCode: http.StatusForbidden, expectedBody: "invalid credentials"},
		{name: "admin", user: admin, expectedCode: http.StatusOK, expectedBody: "video-content"},
		{name: "anonymous denied", user: nil, expectedCode: http.StatusForbidden, expectedBody: "unauthorized"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := routeTestRequest("/route-video-read.mp4", test.user)
			rec := routeTestServe(router, req)
			assert.Equal(t, test.expectedCode, rec.Code)
			assert.Equal(t, test.expectedBody, rec.Body.String())
		})
	}

	t.Run("reader range request", func(t *testing.T) {
		req := routeTestRequest("/route-video-read.mp4", reader)
		req.Header.Set("Range", "bytes=0-4")
		rec := routeTestServe(router, req)
		assert.Equal(t, http.StatusPartialContent, rec.Code)
		assert.Equal(t, "video", rec.Body.String())
	})

	expire := time.Now().Add(time.Hour)
	password := "video-share-password"
	shareToken, err := actions.AddMediaShare(db, owner, media.ID, &expire, &password, nil)
	require.NoError(t, err)

	t.Run("share token with password cookie", func(t *testing.T) {
		req := routeTestShareRequest("/route-video-read.mp4", shareToken.Value, password, nil)
		rec := routeTestServe(router, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "video-content", rec.Body.String())
	})

	t.Run("share token without password cookie denied", func(t *testing.T) {
		req := routeTestShareRequest("/route-video-read.mp4", shareToken.Value, "", nil)
		rec := routeTestServe(router, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), shareToken.Value)
	})

	t.Run("share token with wrong password denied", func(t *testing.T) {
		req := routeTestShareRequest("/route-video-read.mp4", shareToken.Value, "wrong-password", nil)
		rec := routeTestServe(router, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
	})

	t.Run("album share token grants video read", func(t *testing.T) {
		albumToken, err := actions.AddAlbumShare(db, owner, album.ID, &expire, &password, nil)
		require.NoError(t, err)
		req := routeTestShareRequest("/route-video-read.mp4", albumToken.Value, password, nil)
		rec := routeTestServe(router, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "video-content", rec.Body.String())
	})
}

func TestAuthenticateMediaAndAlbumPermissionMatrix(t *testing.T) {
	db := test_utils.DatabaseTest(t)

	owner := routeTestUser(t, db, "matrix-owner", false)
	reader := routeTestUser(t, db, "matrix-reader", false)
	downloader := routeTestUser(t, db, "matrix-downloader", false)
	admin := routeTestUser(t, db, "matrix-admin", true)

	album := routeTestAlbum(t, db, "Matrix Album", "/route-test/matrix-album", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	routeTestEntry(t, db, album.ID, reader.ID, authorization.PermissionRead, 0)
	routeTestEntry(t, db, album.ID, downloader.ID, authorization.PermissionDownload, 0)
	media := routeTestMedia(t, db, album.ID, "matrix", filepath.Join(t.TempDir(), "matrix.jpg"))

	type authResult struct {
		success bool
		message string
		status  int
	}
	checkMedia := func(t *testing.T, user *models.User, perm authorization.Permission, want authResult, wantErr bool) {
		t.Helper()
		success, message, status, err := authenticateMedia(media, db, routeTestRequest("/matrix.jpg", user), perm)
		assert.Equal(t, want.success, success)
		assert.Equal(t, want.message, message)
		assert.Equal(t, want.status, status)
		if wantErr {
			assert.Error(t, err)
		} else {
			assert.NoError(t, err)
		}
	}
	checkAlbum := func(t *testing.T, user *models.User, perm authorization.Permission, want authResult, wantErr bool) {
		t.Helper()
		success, message, status, err := authenticateAlbum(album, db, routeTestRequest("/album/1/original", user), perm)
		assert.Equal(t, want.success, success)
		assert.Equal(t, want.message, message)
		assert.Equal(t, want.status, status)
		if wantErr {
			assert.Error(t, err)
		} else {
			assert.NoError(t, err)
		}
	}

	allowed := authResult{success: true, message: "success", status: http.StatusAccepted}
	deniedSession := authResult{success: false, message: "invalid credentials", status: http.StatusForbidden}
	deniedAnonymous := authResult{success: false, message: "unauthorized", status: http.StatusForbidden}

	tests := []struct {
		name    string
		user    *models.User
		perm    authorization.Permission
		want    authResult
		wantErr bool
	}{
		{name: "reader read", user: reader, perm: authorization.PermissionRead, want: allowed},
		{name: "reader download denied", user: reader, perm: authorization.PermissionDownload, want: deniedSession},
		{name: "downloader download", user: downloader, perm: authorization.PermissionDownload, want: allowed},
		{name: "downloader read denied", user: downloader, perm: authorization.PermissionRead, want: deniedSession},
		{name: "owner read", user: owner, perm: authorization.PermissionRead, want: allowed},
		{name: "owner download", user: owner, perm: authorization.PermissionDownload, want: allowed},
		{name: "admin read", user: admin, perm: authorization.PermissionRead, want: allowed},
		{name: "admin download", user: admin, perm: authorization.PermissionDownload, want: allowed},
		{name: "anonymous denied", user: nil, perm: authorization.PermissionRead, want: deniedAnonymous, wantErr: true},
	}

	for _, test := range tests {
		t.Run("media "+test.name, func(t *testing.T) {
			checkMedia(t, test.user, test.perm, test.want, test.wantErr)
		})
		t.Run("album "+test.name, func(t *testing.T) {
			checkAlbum(t, test.user, test.perm, test.want, test.wantErr)
		})
	}
}

func TestDownloadZipRequiresDownloadForOriginal(t *testing.T) {
	db := test_utils.DatabaseTest(t)
	configureRouteTestCache(t)

	owner := routeTestUser(t, db, "download-owner", false)
	reader := routeTestUser(t, db, "download-reader", false)
	downloader := routeTestUser(t, db, "download-downloader", false)
	readDownloader := routeTestUser(t, db, "download-both", false)
	closed := routeTestUser(t, db, "download-closed", false)
	admin := routeTestUser(t, db, "download-admin", true)

	album := routeTestAlbum(t, db, "Download Album", "/route-test/download-album", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(album))
	routeTestEntry(t, db, album.ID, reader.ID, authorization.PermissionRead, 0)
	routeTestEntry(t, db, album.ID, downloader.ID, authorization.PermissionDownload, 0)
	routeTestEntry(t, db, album.ID, readDownloader.ID, authorization.PermissionRead|authorization.PermissionDownload, 0)

	media := routeTestMedia(t, db, album.ID, "download", filepath.Join(t.TempDir(), "source-download.jpg"))
	original := routeTestMediaURL(t, db, media, "route-download-original.jpg", models.MediaOriginal, "image/jpeg")
	thumbnail := routeTestMediaURL(t, db, media, "route-download-thumbnail.jpg", models.PhotoThumbnail, "image/jpeg")
	writeRouteTestMediaFile(t, media, original, "download-original-data")
	writeRouteTestMediaFile(t, media, thumbnail, "download-thumbnail-data")

	router := mux.NewRouter()
	RegisterDownloadRoutes(db, router)

	originalZip := map[string]string{"Download Album/route-download-original.jpg": "download-original-data"}
	thumbnailZip := map[string]string{"Download Album/route-download-thumbnail.jpg": "download-thumbnail-data"}
	combinedZip := map[string]string{
		"Download Album/route-download-original.jpg":  "download-original-data",
		"Download Album/route-download-thumbnail.jpg": "download-thumbnail-data",
	}

	t.Run("original requires download", func(t *testing.T) {
		rec := routeTestDownloadRequest(router, album.ID, "original", reader, "", "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "invalid credentials", rec.Body.String())

		rec = routeTestDownloadRequest(router, album.ID, "original", downloader, "", "")
		assertRouteTestZip(t, rec, originalZip)

		rec = routeTestDownloadRequest(router, album.ID, "original", readDownloader, "", "")
		assertRouteTestZip(t, rec, originalZip)

		rec = routeTestDownloadRequest(router, album.ID, "original", owner, "", "")
		assertRouteTestZip(t, rec, originalZip)

		rec = routeTestDownloadRequest(router, album.ID, "original", admin, "", "")
		assertRouteTestZip(t, rec, originalZip)

		rec = routeTestDownloadRequest(router, album.ID, "original", closed, "", "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "invalid credentials", rec.Body.String())

		rec = routeTestDownloadRequest(router, album.ID, "original", nil, "", "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
	})

	t.Run("preview zip requires read", func(t *testing.T) {
		rec := routeTestDownloadRequest(router, album.ID, "thumbnail", reader, "", "")
		assertRouteTestZip(t, rec, thumbnailZip)

		rec = routeTestDownloadRequest(router, album.ID, "thumbnail", downloader, "", "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "invalid credentials", rec.Body.String())

		rec = routeTestDownloadRequest(router, album.ID, "thumbnail", owner, "", "")
		assertRouteTestZip(t, rec, thumbnailZip)
	})

	t.Run("mixed purposes containing original require download", func(t *testing.T) {
		rec := routeTestDownloadRequest(router, album.ID, "original,thumbnail", reader, "", "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "invalid credentials", rec.Body.String())

		rec = routeTestDownloadRequest(router, album.ID, "original,thumbnail", downloader, "", "")
		assertRouteTestZip(t, rec, combinedZip)
	})

	expire := time.Now().Add(time.Hour)
	password := "download-share-password"
	ownerToken, err := actions.AddAlbumShare(db, owner, album.ID, &expire, &password, nil)
	require.NoError(t, err)

	t.Run("owner share token carries delegated permissions", func(t *testing.T) {
		req := routeTestShareRequest(fmt.Sprintf("/album/%d/original", album.ID), ownerToken.Value, password, nil)
		rec := routeTestServe(router, req)
		assertRouteTestZip(t, rec, originalZip)

		req = routeTestShareRequest(fmt.Sprintf("/album/%d/original", album.ID), ownerToken.Value, "", nil)
		rec = routeTestServe(router, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), ownerToken.Value)

		req = routeTestShareRequest(fmt.Sprintf("/album/%d/original", album.ID), ownerToken.Value, "wrong-password", nil)
		rec = routeTestServe(router, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
	})

	t.Run("share token cannot exceed owner permissions and reflects revocation", func(t *testing.T) {
		restrictedOwner := routeTestUser(t, db, "download-restricted-owner", false)
		restrictedAlbum := routeTestAlbum(t, db, "Restricted Album", "/route-test/restricted-download-album", nil)
		entry := routeTestEntry(t, db, restrictedAlbum.ID, restrictedOwner.ID,
			authorization.PermissionRead|authorization.PermissionDownload|authorization.PermissionShare, 0)

		restrictedMedia := routeTestMedia(t, db, restrictedAlbum.ID, "restricted", filepath.Join(t.TempDir(), "source-restricted.jpg"))
		restrictedOriginal := routeTestMediaURL(t, db, restrictedMedia, "route-restricted-original.jpg", models.MediaOriginal, "image/jpeg")
		restrictedThumbnail := routeTestMediaURL(t, db, restrictedMedia, "route-restricted-thumbnail.jpg", models.PhotoThumbnail, "image/jpeg")
		writeRouteTestMediaFile(t, restrictedMedia, restrictedOriginal, "restricted-original-data")
		writeRouteTestMediaFile(t, restrictedMedia, restrictedThumbnail, "restricted-thumbnail-data")

		token, err := actions.AddAlbumShare(db, restrictedOwner, restrictedAlbum.ID, &expire, &password, nil)
		require.NoError(t, err)

		originalReq := fmt.Sprintf("/album/%d/original", restrictedAlbum.ID)
		thumbnailReq := fmt.Sprintf("/album/%d/thumbnail", restrictedAlbum.ID)

		rec := routeTestServe(router, routeTestShareRequest(originalReq, token.Value, password, nil))
		assertRouteTestZip(t, rec, map[string]string{"Restricted Album/route-restricted-original.jpg": "restricted-original-data"})

		rec = routeTestServe(router, routeTestShareRequest(thumbnailReq, token.Value, password, nil))
		assertRouteTestZip(t, rec, map[string]string{"Restricted Album/route-restricted-thumbnail.jpg": "restricted-thumbnail-data"})

		updateEntry := func(allow, deny authorization.Permission) {
			require.NoError(t, db.Model(&models.AlbumACLEntry{}).
				Where("id = ?", entry.ID).
				Updates(map[string]any{"allow_mask": int(allow), "deny_mask": int(deny)}).Error)
		}

		updateEntry(authorization.PermissionRead|authorization.PermissionShare, authorization.PermissionDownload)
		rec = routeTestServe(router, routeTestShareRequest(originalReq, token.Value, password, nil))
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), token.Value)

		rec = routeTestServe(router, routeTestShareRequest(thumbnailReq, token.Value, password, nil))
		assertRouteTestZip(t, rec, map[string]string{"Restricted Album/route-restricted-thumbnail.jpg": "restricted-thumbnail-data"})

		updateEntry(authorization.PermissionShare, authorization.PermissionRead|authorization.PermissionDownload)
		rec = routeTestServe(router, routeTestShareRequest(thumbnailReq, token.Value, password, nil))
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())

		updateEntry(0, authorization.PermissionRead|authorization.PermissionDownload|authorization.PermissionShare)
		rec = routeTestServe(router, routeTestShareRequest(thumbnailReq, token.Value, password, nil))
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), token.Value)
	})
}

func TestShareTokenNilNilAndCrossScopeRejected(t *testing.T) {
	db := test_utils.DatabaseTest(t)
	configureRouteTestCache(t)

	owner := routeTestUser(t, db, "share-scope-owner", false)
	root := routeTestAlbum(t, db, "Share Root", "/route-test/share-root", nil)
	sibling := routeTestAlbum(t, db, "Share Sibling", "/route-test/share-sibling", nil)
	require.NoError(t, db.Model(owner).Association("Albums").Append(root))

	rootMediaA := routeTestMedia(t, db, root.ID, "root-a", filepath.Join(t.TempDir(), "root-a.jpg"))
	rootMediaB := routeTestMedia(t, db, root.ID, "root-b", filepath.Join(t.TempDir(), "root-b.jpg"))
	siblingMedia := routeTestMedia(t, db, sibling.ID, "sibling", filepath.Join(t.TempDir(), "sibling.jpg"))

	rootAURL := routeTestMediaURL(t, db, rootMediaA, "route-share-root-a.jpg", models.PhotoThumbnail, "image/jpeg")
	rootBURL := routeTestMediaURL(t, db, rootMediaB, "route-share-root-b.jpg", models.PhotoThumbnail, "image/jpeg")
	siblingURL := routeTestMediaURL(t, db, siblingMedia, "route-share-sibling.jpg", models.PhotoThumbnail, "image/jpeg")
	writeRouteTestMediaFile(t, rootMediaA, rootAURL, "root-a-content")
	writeRouteTestMediaFile(t, rootMediaB, rootBURL, "root-b-content")
	writeRouteTestMediaFile(t, siblingMedia, siblingURL, "sibling-content")

	photoRouter := mux.NewRouter()
	RegisterPhotoRoutes(db, photoRouter)
	downloadRouter := mux.NewRouter()
	RegisterDownloadRoutes(db, downloadRouter)

	nilNilToken := models.ShareToken{Value: "nilnil-route-token", OwnerID: owner.ID}
	require.NoError(t, db.Create(&nilNilToken).Error)
	dualToken := models.ShareToken{
		Value:   "dual-route-token",
		OwnerID: owner.ID,
		AlbumID: &root.ID,
		MediaID: &rootMediaA.ID,
	}
	require.NoError(t, db.Create(&dualToken).Error)

	expire := time.Now().Add(time.Hour)
	password := "scope-password"
	albumToken, err := actions.AddAlbumShare(db, owner, root.ID, &expire, &password, nil)
	require.NoError(t, err)
	mediaToken, err := actions.AddMediaShare(db, owner, rootMediaA.ID, &expire, &password, nil)
	require.NoError(t, err)
	expiredAt := time.Now().Add(-time.Minute)
	expiredToken, err := actions.AddAlbumShare(db, owner, root.ID, &expiredAt, &password, nil)
	require.NoError(t, err)

	t.Run("nil nil and dual scope tokens rejected", func(t *testing.T) {
		for _, token := range []string{nilNilToken.Value, dualToken.Value} {
			req := routeTestShareRequest("/route-share-root-a.jpg", token, "anything", nil)
			rec := routeTestServe(photoRouter, req)
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Equal(t, "unauthorized", rec.Body.String())
			assert.NotContains(t, rec.Body.String(), token)
		}
	})

	t.Run("missing and expired tokens rejected without leaking token", func(t *testing.T) {
		req := routeTestRequest("/route-share-root-a.jpg", nil)
		rec := routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())

		req = routeTestShareRequest("/route-share-root-a.jpg", "missing-route-token", "", nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "missing-route-token")

		req = routeTestShareRequest("/route-share-root-a.jpg", expiredToken.Value, password, nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
		assert.NotContains(t, rec.Body.String(), expiredToken.Value)
	})

	t.Run("album token scope and password", func(t *testing.T) {
		req := routeTestShareRequest("/route-share-root-a.jpg", albumToken.Value, "", nil)
		rec := routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())

		req = routeTestShareRequest("/route-share-root-a.jpg", albumToken.Value, "wrong-password", nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())

		req = routeTestShareRequest("/route-share-root-a.jpg", albumToken.Value, password, nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "root-a-content", rec.Body.String())

		req = routeTestShareRequest("/route-share-root-b.jpg", albumToken.Value, password, nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "root-b-content", rec.Body.String())

		req = routeTestShareRequest("/route-share-sibling.jpg", albumToken.Value, password, nil)
		rec = routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())

		rec = routeTestDownloadRequest(downloadRouter, sibling.ID, "thumbnail", nil, albumToken.Value, password)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "unauthorized", rec.Body.String())
	})

	t.Run("media token grants only exact media", func(t *testing.T) {
		req := routeTestShareRequest("/route-share-root-a.jpg", mediaToken.Value, password, nil)
		rec := routeTestServe(photoRouter, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "root-a-content", rec.Body.String())

		for _, target := range []string{"/route-share-root-b.jpg", "/route-share-sibling.jpg"} {
			req = routeTestShareRequest(target, mediaToken.Value, password, nil)
			rec = routeTestServe(photoRouter, req)
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Equal(t, "unauthorized", rec.Body.String())
			assert.NotContains(t, rec.Body.String(), mediaToken.Value)
		}
	})

	t.Run("shareTokenFromRequest validates scope and permission", func(t *testing.T) {
		req := routeTestShareRequest("/route-share-root-a.jpg", mediaToken.Value, password, nil)
		ok, isShare, err := shareTokenFromRequest(db, req, &rootMediaA.ID, &root.ID, authorization.PermissionRead)
		require.NoError(t, err)
		require.True(t, ok)
		require.True(t, isShare)

		req = routeTestShareRequest("/route-share-root-b.jpg", mediaToken.Value, password, nil)
		ok, isShare, err = shareTokenFromRequest(db, req, &rootMediaB.ID, &root.ID, authorization.PermissionRead)
		require.False(t, ok)
		require.False(t, isShare)
		require.ErrorIs(t, err, errShareAuth)
		require.NotContains(t, err.Error(), mediaToken.Value)

		req = routeTestShareRequest("/route-share-root-a.jpg", albumToken.Value, password, nil)
		ok, isShare, err = shareTokenFromRequest(db, req, &rootMediaA.ID, &root.ID, authorization.PermissionWrite)
		require.False(t, ok)
		require.False(t, isShare)
		require.ErrorIs(t, err, errShareAuth)
		require.NotContains(t, err.Error(), albumToken.Value)

		for _, token := range []string{nilNilToken.Value, dualToken.Value} {
			req = routeTestShareRequest("/route-share-root-a.jpg", token, "", nil)
			ok, isShare, err = shareTokenFromRequest(db, req, &rootMediaA.ID, &root.ID, authorization.PermissionRead)
			require.False(t, ok)
			require.False(t, isShare)
			require.ErrorIs(t, err, authorization.ErrShareInvalid)
			require.NotContains(t, err.Error(), token)
		}

		ok, isShare, err = shareTokenFromRequest(db, routeTestRequest("/route-share-root-a.jpg", nil), &rootMediaA.ID, &root.ID, authorization.PermissionRead)
		require.False(t, ok)
		require.False(t, isShare)
		require.ErrorIs(t, err, errShareAuth)
	})
}
