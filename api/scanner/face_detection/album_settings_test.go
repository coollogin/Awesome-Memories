package face_detection

import (
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openFaceRecognitionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:face_recognition_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

func createFaceRecognitionTestAlbum(t *testing.T, db *gorm.DB, title, path string, parentID *int, mode models.FaceRecognitionMode) *models.Album {
	t.Helper()
	album := &models.Album{
		Title:               title,
		Path:                path,
		ParentAlbumID:       parentID,
		FaceRecognitionMode: mode,
	}
	require.NoError(t, db.Create(album).Error)
	return album
}

func TestResolveAlbumFaceRecognitionInheritance(t *testing.T) {
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/root", nil, models.FaceRecognitionModeInherit)
	child := createFaceRecognitionTestAlbum(t, db, "child", "/lib/root/child", &root.ID, models.FaceRecognitionModeInherit)
	sibling := createFaceRecognitionTestAlbum(t, db, "sibling", "/lib/root/sibling", &root.ID, models.FaceRecognitionModeInherit)

	resolution, err := ResolveAlbumFaceRecognition(db, root.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, resolution.Mode)
	require.Nil(t, resolution.SourceAlbumID)
	require.Empty(t, resolution.SourceAlbumTitle)

	resolution, err = ResolveAlbumFaceRecognition(db, child.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, resolution.Mode)
	require.Nil(t, resolution.SourceAlbumID)

	require.NoError(t, db.Model(root).Update("face_recognition_mode", models.FaceRecognitionModeDisabled).Error)

	resolution, err = ResolveAlbumFaceRecognition(db, child.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, resolution.Mode)
	require.NotNil(t, resolution.SourceAlbumID)
	require.Equal(t, root.ID, *resolution.SourceAlbumID)
	require.Equal(t, "root", resolution.SourceAlbumTitle)

	resolution, err = ResolveAlbumFaceRecognition(db, sibling.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, resolution.Mode)
	require.NotNil(t, resolution.SourceAlbumID)
	require.Equal(t, root.ID, *resolution.SourceAlbumID)

	require.NoError(t, db.Model(sibling).Update("face_recognition_mode", models.FaceRecognitionModeEnabled).Error)

	resolution, err = ResolveAlbumFaceRecognition(db, sibling.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, resolution.Mode)
	require.NotNil(t, resolution.SourceAlbumID)
	require.Equal(t, sibling.ID, *resolution.SourceAlbumID)
	require.Equal(t, "sibling", resolution.SourceAlbumTitle)

	resolution, err = ResolveAlbumFaceRecognition(db, child.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, resolution.Mode)

	enabled, err := IsFaceRecognitionEnabledForAlbum(db, sibling.ID)
	require.NoError(t, err)
	require.True(t, enabled)

	enabled, err = IsFaceRecognitionEnabledForAlbum(db, child.ID)
	require.NoError(t, err)
	require.False(t, enabled)
}

func TestResolveAlbumFaceRecognitionInvalidModeFallsBackToInherit(t *testing.T) {
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/invalid-root", nil, models.FaceRecognitionModeDisabled)
	child := createFaceRecognitionTestAlbum(t, db, "child", "/lib/invalid-root/child", &root.ID, models.FaceRecognitionModeDisabled)
	require.NoError(t, db.Exec("UPDATE albums SET face_recognition_mode = ? WHERE id = ?", "bogus", child.ID).Error)

	resolution, err := ResolveAlbumFaceRecognition(db, child.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, resolution.Mode)
	require.NotNil(t, resolution.SourceAlbumID)
	require.Equal(t, root.ID, *resolution.SourceAlbumID)

	require.NoError(t, db.Exec("UPDATE albums SET face_recognition_mode = ? WHERE id = ?", "bogus", root.ID).Error)
	resolution, err = ResolveAlbumFaceRecognition(db, child.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, resolution.Mode)
	require.Nil(t, resolution.SourceAlbumID)
}

func TestResolveAlbumFaceRecognitionMissingAlbumAndCycle(t *testing.T) {
	db := openFaceRecognitionTestDB(t)

	_, err := ResolveAlbumFaceRecognition(db, 999999)
	require.EqualError(t, err, "album not found")

	_, err = IsFaceRecognitionEnabledForAlbum(db, 999999)
	require.EqualError(t, err, "album not found")

	first := createFaceRecognitionTestAlbum(t, db, "first", "/lib/cycle/first", nil, models.FaceRecognitionModeInherit)
	second := createFaceRecognitionTestAlbum(t, db, "second", "/lib/cycle/second", &first.ID, models.FaceRecognitionModeDisabled)
	require.NoError(t, db.Model(first).Update("parent_album_id", second.ID).Error)

	resolution, err := ResolveAlbumFaceRecognition(db, first.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeDisabled, resolution.Mode)
	require.NotNil(t, resolution.SourceAlbumID)
	require.Equal(t, second.ID, *resolution.SourceAlbumID)

	require.NoError(t, db.Exec("UPDATE albums SET face_recognition_mode = ? WHERE id IN ?", models.FaceRecognitionModeInherit, []int{first.ID, second.ID}).Error)
	resolution, err = ResolveAlbumFaceRecognition(db, second.ID)
	require.NoError(t, err)
	require.Equal(t, models.FaceRecognitionModeEnabled, resolution.Mode)
	require.Nil(t, resolution.SourceAlbumID)
}
