package actions_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/graphql/models/actions"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAlbumFaceRecognitionActionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:album_face_actions_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

func createActionTestAlbum(t *testing.T, db *gorm.DB, title, path string, parentID *int, mode models.FaceRecognitionMode) *models.Album {
	t.Helper()
	album := &models.Album{Title: title, Path: path, ParentAlbumID: parentID, FaceRecognitionMode: mode}
	require.NoError(t, db.Create(album).Error)
	return album
}

func createActionTestMedia(t *testing.T, db *gorm.DB, albumID int, name string) *models.Media {
	t.Helper()
	media := &models.Media{
		Title:    name,
		Path:     fmt.Sprintf("/lib/face-action/%s-%d", name, time.Now().UnixNano()),
		AlbumID:  albumID,
		DateShot: time.Now().UTC(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(media).Error)
	return media
}

func createActionTestGroup(t *testing.T, db *gorm.DB, label string) *models.FaceGroup {
	t.Helper()
	group := &models.FaceGroup{Label: &label}
	require.NoError(t, db.Create(group).Error)
	return group
}

func createActionTestFace(t *testing.T, db *gorm.DB, mediaID, groupID int) *models.ImageFace {
	t.Helper()
	face := &models.ImageFace{
		FaceGroupID: groupID,
		MediaID:     mediaID,
		Rectangle:   models.FaceRectangle{MinX: 0.1, MaxX: 0.5, MinY: 0.1, MaxY: 0.5},
	}
	require.NoError(t, db.Create(face).Error)
	return face
}

func actionTestCount(t *testing.T, db *gorm.DB, model interface{}, query string, args ...interface{}) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(model).Where(query, args...).Count(&count).Error)
	return count
}

func TestSetAlbumFaceRecognitionModeRequiresAdminAndValidInput(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = nil
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := openAlbumFaceRecognitionActionTestDB(t)
	admin := &models.User{Username: "face_admin", Admin: true}
	regular := &models.User{Username: "face_regular"}
	require.NoError(t, db.Create(admin).Error)
	require.NoError(t, db.Create(regular).Error)
	album := createActionTestAlbum(t, db, "album", "/lib/face-action/errors", nil, models.FaceRecognitionModeInherit)

	_, err := actions.SetAlbumFaceRecognitionMode(db, nil, album.ID, models.FaceRecognitionModeDisabled)
	require.EqualError(t, err, "unauthorized")
	_, err = actions.SetAlbumFaceRecognitionMode(db, regular, album.ID, models.FaceRecognitionModeDisabled)
	require.EqualError(t, err, "forbidden")
	_, err = actions.SetAlbumFaceRecognitionMode(db, admin, album.ID, models.FaceRecognitionMode("bogus"))
	require.ErrorIs(t, err, actions.ErrInvalidFaceRecognitionMode)
	_, err = actions.SetAlbumFaceRecognitionMode(db, admin, 999999, models.FaceRecognitionModeDisabled)
	require.EqualError(t, err, "album not found")

	require.Equal(t, int64(0), actionTestCount(t, db, &models.AuditEvent{}, "action = ?", "album.face_recognition.set"))
	var stored models.Album
	require.NoError(t, db.First(&stored, album.ID).Error)
	require.Equal(t, models.FaceRecognitionModeInherit, stored.FaceRecognitionMode)
}

func TestSetAlbumFaceRecognitionModeUpdatesAuditsAndCleansDisabledSubtree(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = nil
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := openAlbumFaceRecognitionActionTestDB(t)
	admin := &models.User{Username: "face_setter", Admin: true}
	require.NoError(t, db.Create(admin).Error)

	root := createActionTestAlbum(t, db, "root", "/lib/face-action/root", nil, models.FaceRecognitionModeInherit)
	inheritedChild := createActionTestAlbum(t, db, "inherited", "/lib/face-action/root/inherited", &root.ID, models.FaceRecognitionModeInherit)
	enabledChild := createActionTestAlbum(t, db, "enabled", "/lib/face-action/root/enabled", &root.ID, models.FaceRecognitionModeEnabled)

	rootMedia := createActionTestMedia(t, db, root.ID, "root.jpg")
	inheritedMedia := createActionTestMedia(t, db, inheritedChild.ID, "inherited.jpg")
	enabledMedia := createActionTestMedia(t, db, enabledChild.ID, "enabled.jpg")

	sharedGroup := createActionTestGroup(t, db, "shared")
	inheritedGroup := createActionTestGroup(t, db, "inherited-only")
	rootFace := createActionTestFace(t, db, rootMedia.ID, sharedGroup.ID)
	inheritedFace := createActionTestFace(t, db, inheritedMedia.ID, inheritedGroup.ID)
	enabledFace := createActionTestFace(t, db, enabledMedia.ID, sharedGroup.ID)

	updated, err := actions.SetAlbumFaceRecognitionMode(db, admin, root.ID, models.FaceRecognitionModeDisabled)
	require.NoError(t, err)
	require.NotNil(t, updated)
	require.Equal(t, models.FaceRecognitionModeDisabled, updated.FaceRecognitionMode)

	var stored models.Album
	require.NoError(t, db.First(&stored, root.ID).Error)
	require.Equal(t, models.FaceRecognitionModeDisabled, stored.FaceRecognitionMode)

	require.Equal(t, int64(0), actionTestCount(t, db, &models.ImageFace{}, "id = ?", rootFace.ID))
	require.Equal(t, int64(0), actionTestCount(t, db, &models.ImageFace{}, "id = ?", inheritedFace.ID))
	require.Equal(t, int64(1), actionTestCount(t, db, &models.ImageFace{}, "id = ?", enabledFace.ID))
	require.Equal(t, int64(1), actionTestCount(t, db, &models.FaceGroup{}, "id = ?", sharedGroup.ID))
	require.Equal(t, int64(0), actionTestCount(t, db, &models.FaceGroup{}, "id = ?", inheritedGroup.ID))

	var events []models.AuditEvent
	require.NoError(t, db.Where("action = ?", "album.face_recognition.set").Find(&events).Error)
	require.Len(t, events, 1)
	event := events[0]
	require.Equal(t, "album", event.TargetType)
	require.NotNil(t, event.TargetID)
	require.Equal(t, root.ID, *event.TargetID)
	require.Equal(t, "success", event.Result)
	require.NotNil(t, event.ActorUserID)
	require.Equal(t, admin.ID, *event.ActorUserID)
	require.Equal(t, admin.Username, event.ActorUsername)

	var details map[string]string
	require.NoError(t, json.Unmarshal([]byte(event.Details), &details))
	require.Equal(t, "inherit", details["before_mode"])
	require.Equal(t, "disabled", details["mode"])
}
