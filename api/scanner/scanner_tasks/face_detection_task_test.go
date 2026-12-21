package scanner_tasks

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/scanner/media_encoding"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type taskFakeFaceDetector struct {
	detectedMediaIDs []int
}

func (f *taskFakeFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error { return nil }

func (f *taskFakeFaceDetector) DetectFaces(_ *gorm.DB, media *models.Media) error {
	f.detectedMediaIDs = append(f.detectedMediaIDs, media.ID)
	return nil
}

func (f *taskFakeFaceDetector) DeleteFacesForAlbums(*gorm.DB, []int) error { return nil }

func (f *taskFakeFaceDetector) MergeCategories(int32, int32) {}

func (f *taskFakeFaceDetector) MergeImageFaces([]int, int32) {}

func (f *taskFakeFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	return nil, nil
}

func openFaceDetectionTaskTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:face_task_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

func createTaskTestAlbum(t *testing.T, db *gorm.DB, title, path string, parentID *int, mode models.FaceRecognitionMode) *models.Album {
	t.Helper()
	album := &models.Album{Title: title, Path: path, ParentAlbumID: parentID, FaceRecognitionMode: mode}
	require.NoError(t, db.Create(album).Error)
	return album
}

func createTaskTestMedia(t *testing.T, db *gorm.DB, albumID int, name string, mediaType models.MediaType) *models.Media {
	t.Helper()
	media := &models.Media{
		Title:    name,
		Path:     fmt.Sprintf("/lib/face-task/%s-%d", name, time.Now().UnixNano()),
		AlbumID:  albumID,
		DateShot: time.Now().UTC(),
		Type:     mediaType,
	}
	require.NoError(t, db.Create(media).Error)
	return media
}

func taskTestContext(db *gorm.DB, album *models.Album) scanner_task.TaskContext {
	return scanner_task.NewTaskContext(context.Background(), db, album, scanner_cache.MakeAlbumCache())
}

func TestFaceDetectionTaskSkipsDisabledAndUnchangedMedia(t *testing.T) {
	fake := &taskFakeFaceDetector{}
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = fake
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := openFaceDetectionTaskTestDB(t)
	disabledParent := createTaskTestAlbum(t, db, "disabled-parent", "/lib/face-task/disabled", nil, models.FaceRecognitionModeDisabled)
	inheritedChild := createTaskTestAlbum(t, db, "inherited-child", "/lib/face-task/disabled/child", &disabledParent.ID, models.FaceRecognitionModeInherit)
	enabledAlbum := createTaskTestAlbum(t, db, "enabled", "/lib/face-task/enabled", nil, models.FaceRecognitionModeEnabled)

	disabledMedia := createTaskTestMedia(t, db, disabledParent.ID, "disabled.jpg", models.MediaTypePhoto)
	inheritedMedia := createTaskTestMedia(t, db, inheritedChild.ID, "inherited.jpg", models.MediaTypePhoto)
	enabledMedia := createTaskTestMedia(t, db, enabledAlbum.ID, "enabled.jpg", models.MediaTypePhoto)
	videoMedia := createTaskTestMedia(t, db, enabledAlbum.ID, "enabled.mp4", models.MediaTypeVideo)
	unchangedMedia := createTaskTestMedia(t, db, enabledAlbum.ID, "unchanged.jpg", models.MediaTypePhoto)

	updatedURLs := []*models.MediaURL{{MediaID: enabledMedia.ID}}
	task := FaceDetectionTask{}

	for _, tc := range []struct {
		name       string
		album      *models.Album
		media      *models.Media
		updatedURL []*models.MediaURL
	}{
		{"disabled album", disabledParent, disabledMedia, updatedURLs},
		{"inherited disabled album", inheritedChild, inheritedMedia, updatedURLs},
		{"video media", enabledAlbum, videoMedia, updatedURLs},
		{"unchanged media", enabledAlbum, unchangedMedia, nil},
	} {
		require.NoError(t, task.AfterProcessMedia(
			taskTestContext(db, tc.album),
			&media_encoding.EncodeMediaData{Media: tc.media},
			tc.updatedURL,
			0,
			1,
		))
	}
	require.Empty(t, fake.detectedMediaIDs)

	require.NoError(t, task.AfterProcessMedia(
		taskTestContext(db, enabledAlbum),
		&media_encoding.EncodeMediaData{Media: enabledMedia},
		updatedURLs,
		0,
		1,
	))
	require.Equal(t, []int{enabledMedia.ID}, fake.detectedMediaIDs)
}

func TestFaceDetectionTaskDoesNothingWithoutGlobalDetector(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	face_detection.GlobalFaceDetector = nil
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := openFaceDetectionTaskTestDB(t)
	album := createTaskTestAlbum(t, db, "enabled", "/lib/face-task/nil", nil, models.FaceRecognitionModeEnabled)
	media := createTaskTestMedia(t, db, album.ID, "photo.jpg", models.MediaTypePhoto)

	task := FaceDetectionTask{}
	require.NoError(t, task.AfterProcessMedia(
		taskTestContext(db, album),
		&media_encoding.EncodeMediaData{Media: media},
		[]*models.MediaURL{{MediaID: media.ID}},
		0,
		1,
	))
}
