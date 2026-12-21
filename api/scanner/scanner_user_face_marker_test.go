package scanner_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFindAlbumsForUserDisablesFaceRecognitionForNoFacesMarker(t *testing.T) {
	test_utils.FilesystemTest(t)
	db := test_utils.DatabaseTest(t)
	disableGlobalFaceDetectorForTest(t)

	pass := "1234"
	user, err := models.RegisterUser(db, "no_faces_new_album", &pass, true)
	require.NoError(t, err)

	rootPath := t.TempDir()
	writeNoFacesTestJPEG(t, rootPath, "root.jpg")

	privatePath := filepath.Join(rootPath, "private")
	writeNoFacesTestJPEG(t, privatePath, "private.jpg")
	writeNoFacesTestFile(t, filepath.Join(privatePath, ".no_faces"), "")

	publicPath := filepath.Join(rootPath, "public")
	writeNoFacesTestJPEG(t, publicPath, "public.jpg")

	rootAlbum := models.Album{Title: "root album", Path: rootPath}
	require.NoError(t, db.Create(&rootAlbum).Error)
	require.NoError(t, db.Model(user).Association("Albums").Append(&rootAlbum))

	albums := findAlbumsForUserByPath(t, db, user)

	privateAlbum := albums[privatePath]
	require.NotNil(t, privateAlbum)
	require.Equal(t, models.FaceRecognitionModeDisabled, privateAlbum.FaceRecognitionMode)

	publicAlbum := albums[publicPath]
	require.NotNil(t, publicAlbum)
	require.Equal(t, models.FaceRecognitionModeInherit, publicAlbum.FaceRecognitionMode)

	root := albums[rootPath]
	require.NotNil(t, root)
	require.Equal(t, models.FaceRecognitionModeInherit, root.FaceRecognitionMode)
}

func TestFindAlbumsForUserAppliesNoFacesMarkerToExistingAlbumAndCleansFaces(t *testing.T) {
	test_utils.FilesystemTest(t)
	db := test_utils.DatabaseTest(t)
	disableGlobalFaceDetectorForTest(t)

	pass := "1234"
	user, err := models.RegisterUser(db, "no_faces_existing_album", &pass, true)
	require.NoError(t, err)

	rootPath := t.TempDir()
	writeNoFacesTestJPEG(t, rootPath, "root.jpg")

	privatePath := filepath.Join(rootPath, "private")
	writeNoFacesTestJPEG(t, privatePath, "private.jpg")
	markerPath := filepath.Join(privatePath, ".no_faces")
	writeNoFacesTestFile(t, markerPath, "")

	rootAlbum := models.Album{Title: "root album", Path: rootPath}
	require.NoError(t, db.Create(&rootAlbum).Error)
	require.NoError(t, db.Model(user).Association("Albums").Append(&rootAlbum))

	privateAlbum := models.Album{
		Title:               "private",
		Path:                privatePath,
		ParentAlbumID:       &rootAlbum.ID,
		FaceRecognitionMode: models.FaceRecognitionModeEnabled,
	}
	require.NoError(t, db.Create(&privateAlbum).Error)

	media := &models.Media{
		Title:    "private.jpg",
		Path:     filepath.Join(privatePath, "private.jpg"),
		AlbumID:  privateAlbum.ID,
		DateShot: time.Now().UTC(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(media).Error)

	label := "person"
	group := &models.FaceGroup{Label: &label}
	require.NoError(t, db.Create(group).Error)

	face := &models.ImageFace{
		FaceGroupID: group.ID,
		MediaID:     media.ID,
		Rectangle:   models.FaceRectangle{MinX: 0.1, MaxX: 0.5, MinY: 0.1, MaxY: 0.5},
	}
	require.NoError(t, db.Create(face).Error)

	findAlbumsForUserByPath(t, db, user)

	var stored models.Album
	require.NoError(t, db.First(&stored, privateAlbum.ID).Error)
	require.Equal(t, models.FaceRecognitionModeDisabled, stored.FaceRecognitionMode)

	var faceCount int64
	require.NoError(t, db.Model(&models.ImageFace{}).Where("id = ?", face.ID).Count(&faceCount).Error)
	require.Zero(t, faceCount)

	var groupCount int64
	require.NoError(t, db.Model(&models.FaceGroup{}).Where("id = ?", group.ID).Count(&groupCount).Error)
	require.Zero(t, groupCount)

	require.NoError(t, os.Remove(markerPath))
	findAlbumsForUserByPath(t, db, user)

	require.NoError(t, db.First(&stored, privateAlbum.ID).Error)
	require.Equal(t, models.FaceRecognitionModeDisabled, stored.FaceRecognitionMode)
}

func disableGlobalFaceDetectorForTest(t *testing.T) {
	t.Helper()
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = nil
	t.Cleanup(func() {
		face_detection.GlobalFaceDetector = previous
	})
}

func findAlbumsForUserByPath(t *testing.T, db *gorm.DB, user *models.User) map[string]*models.Album {
	t.Helper()
	albums, scanErrors := scanner.FindAlbumsForUser(db, user, scanner_cache.MakeAlbumCache())
	require.Empty(t, scanErrors)

	byPath := make(map[string]*models.Album, len(albums))
	for _, album := range albums {
		byPath[album.Path] = album
	}
	return byPath
}

func writeNoFacesTestJPEG(t *testing.T, dir, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("test_media", "real_media", "jpeg.jpg"))
	require.NoError(t, err)
	writeNoFacesTestFile(t, filepath.Join(dir, name), string(data))
}

func writeNoFacesTestFile(t *testing.T, path, contents string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
}
