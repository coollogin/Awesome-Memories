package face_detection

import (
	"fmt"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeFaceDetector struct {
	detectedMediaIDs  []int
	deletedAlbumIDs   []int
	deleteFromDB      bool
	detectErr         error
	deleteErr         error
	reloadFacesCalled int
}

func (f *fakeFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error {
	f.reloadFacesCalled++
	return nil
}

func (f *fakeFaceDetector) DetectFaces(_ *gorm.DB, media *models.Media) error {
	if f.detectErr != nil {
		return f.detectErr
	}
	f.detectedMediaIDs = append(f.detectedMediaIDs, media.ID)
	return nil
}

func (f *fakeFaceDetector) DeleteFacesForAlbums(db *gorm.DB, albumIDs []int) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedAlbumIDs = append(f.deletedAlbumIDs, albumIDs...)
	if f.deleteFromDB {
		return deleteFacesForAlbumsDB(db, albumIDs)
	}
	return nil
}

func (f *fakeFaceDetector) MergeCategories(int32, int32) {}

func (f *fakeFaceDetector) MergeImageFaces([]int, int32) {}

func (f *fakeFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	return nil, nil
}

func withGlobalFaceDetector(t *testing.T, detector FaceDetector) {
	t.Helper()
	previous := GlobalFaceDetector
	GlobalFaceDetector = detector
	t.Cleanup(func() { GlobalFaceDetector = previous })
}

func createFaceRecognitionTestMedia(t *testing.T, db *gorm.DB, albumID int, name string, mediaType models.MediaType, withThumbnail bool) *models.Media {
	t.Helper()
	media := &models.Media{
		Title:    name,
		Path:     fmt.Sprintf("/lib/face-test/%s-%d", name, time.Now().UnixNano()),
		AlbumID:  albumID,
		DateShot: time.Now().UTC(),
		Type:     mediaType,
	}
	require.NoError(t, db.Create(media).Error)
	if withThumbnail {
		url := &models.MediaURL{
			MediaID:     media.ID,
			MediaName:   fmt.Sprintf("%s-thumb-%d.jpg", name, time.Now().UnixNano()),
			Width:       100,
			Height:      100,
			Purpose:     models.PhotoThumbnail,
			ContentType: "image/jpeg",
			FileSize:    100,
		}
		require.NoError(t, db.Create(url).Error)
	}
	return media
}

func createFaceRecognitionTestGroup(t *testing.T, db *gorm.DB, label string) *models.FaceGroup {
	t.Helper()
	group := &models.FaceGroup{Label: &label}
	require.NoError(t, db.Create(group).Error)
	return group
}

func createFaceRecognitionTestFace(t *testing.T, db *gorm.DB, mediaID, groupID int) *models.ImageFace {
	t.Helper()
	face := &models.ImageFace{
		FaceGroupID: groupID,
		MediaID:     mediaID,
		Rectangle:   models.FaceRectangle{MinX: 0.1, MaxX: 0.5, MinY: 0.1, MaxY: 0.5},
	}
	require.NoError(t, db.Create(face).Error)
	return face
}

func faceRecognitionTestFaceExists(t *testing.T, db *gorm.DB, id int) bool {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.ImageFace{}).Where("id = ?", id).Count(&count).Error)
	return count > 0
}

func faceRecognitionTestGroupExists(t *testing.T, db *gorm.DB, id int) bool {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.FaceGroup{}).Where("id = ?", id).Count(&count).Error)
	return count > 0
}

func TestCleanupDisabledFacesInAlbumTreeRemovesOnlyDisabledSubtreeFaces(t *testing.T) {
	withGlobalFaceDetector(t, nil)
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/cleanup/root", nil, models.FaceRecognitionModeEnabled)
	enabledChild := createFaceRecognitionTestAlbum(t, db, "enabled-child", "/lib/cleanup/root/enabled", &root.ID, models.FaceRecognitionModeInherit)
	disabledChild := createFaceRecognitionTestAlbum(t, db, "disabled-child", "/lib/cleanup/root/disabled", &root.ID, models.FaceRecognitionModeDisabled)
	enabledGrandchild := createFaceRecognitionTestAlbum(t, db, "enabled-grandchild", "/lib/cleanup/root/disabled/enabled", &disabledChild.ID, models.FaceRecognitionModeEnabled)
	outside := createFaceRecognitionTestAlbum(t, db, "outside", "/lib/cleanup/outside", nil, models.FaceRecognitionModeDisabled)
	require.NotNil(t, enabledChild)

	rootMedia := createFaceRecognitionTestMedia(t, db, root.ID, "root.jpg", models.MediaTypePhoto, true)
	disabledMedia1 := createFaceRecognitionTestMedia(t, db, disabledChild.ID, "disabled-1.jpg", models.MediaTypePhoto, true)
	disabledMedia2 := createFaceRecognitionTestMedia(t, db, disabledChild.ID, "disabled-2.jpg", models.MediaTypePhoto, true)
	grandchildMedia := createFaceRecognitionTestMedia(t, db, enabledGrandchild.ID, "grandchild.jpg", models.MediaTypePhoto, true)
	outsideMedia := createFaceRecognitionTestMedia(t, db, outside.ID, "outside.jpg", models.MediaTypePhoto, true)

	sharedGroup := createFaceRecognitionTestGroup(t, db, "shared")
	disabledOnlyGroup := createFaceRecognitionTestGroup(t, db, "disabled-only")
	grandchildGroup := createFaceRecognitionTestGroup(t, db, "grandchild")
	outsideGroup := createFaceRecognitionTestGroup(t, db, "outside")

	rootFace := createFaceRecognitionTestFace(t, db, rootMedia.ID, sharedGroup.ID)
	disabledFace1 := createFaceRecognitionTestFace(t, db, disabledMedia1.ID, sharedGroup.ID)
	disabledFace2 := createFaceRecognitionTestFace(t, db, disabledMedia2.ID, disabledOnlyGroup.ID)
	grandchildFace := createFaceRecognitionTestFace(t, db, grandchildMedia.ID, grandchildGroup.ID)
	outsideFace := createFaceRecognitionTestFace(t, db, outsideMedia.ID, outsideGroup.ID)

	require.NoError(t, CleanupDisabledFacesInAlbumTree(db, root.ID))

	require.True(t, faceRecognitionTestFaceExists(t, db, rootFace.ID))
	require.False(t, faceRecognitionTestFaceExists(t, db, disabledFace1.ID))
	require.False(t, faceRecognitionTestFaceExists(t, db, disabledFace2.ID))
	require.True(t, faceRecognitionTestFaceExists(t, db, grandchildFace.ID))
	require.True(t, faceRecognitionTestFaceExists(t, db, outsideFace.ID))

	require.True(t, faceRecognitionTestGroupExists(t, db, sharedGroup.ID))
	require.False(t, faceRecognitionTestGroupExists(t, db, disabledOnlyGroup.ID))
	require.True(t, faceRecognitionTestGroupExists(t, db, grandchildGroup.ID))
	require.True(t, faceRecognitionTestGroupExists(t, db, outsideGroup.ID))

	_, err := albumSubtreeIDs(db, 999999)
	require.EqualError(t, err, "album not found")
}

func TestCleanupFacesForAlbumsUsesGlobalDetectorWhenPresent(t *testing.T) {
	fake := &fakeFaceDetector{}
	withGlobalFaceDetector(t, fake)
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/detector-cleanup/root", nil, models.FaceRecognitionModeEnabled)
	media := createFaceRecognitionTestMedia(t, db, root.ID, "photo.jpg", models.MediaTypePhoto, true)
	group := createFaceRecognitionTestGroup(t, db, "group")
	face := createFaceRecognitionTestFace(t, db, media.ID, group.ID)

	require.NoError(t, CleanupFacesForAlbums(db, nil))
	require.Empty(t, fake.deletedAlbumIDs)

	require.NoError(t, CleanupFacesForAlbums(db, []int{root.ID}))
	require.Equal(t, []int{root.ID}, fake.deletedAlbumIDs)
	require.True(t, faceRecognitionTestFaceExists(t, db, face.ID))

	fake.deletedAlbumIDs = nil
	fake.deleteFromDB = true
	require.NoError(t, CleanupDisabledFacesInAlbumTree(db, root.ID))
	require.Empty(t, fake.deletedAlbumIDs)
	require.True(t, faceRecognitionTestFaceExists(t, db, face.ID))

	require.NoError(t, db.Model(root).Update("face_recognition_mode", models.FaceRecognitionModeDisabled).Error)
	require.NoError(t, CleanupDisabledFacesInAlbumTree(db, root.ID))
	require.Equal(t, []int{root.ID}, fake.deletedAlbumIDs)
	require.False(t, faceRecognitionTestFaceExists(t, db, face.ID))
	require.False(t, faceRecognitionTestGroupExists(t, db, group.ID))
}

func TestBackfillFacesInAlbumTreeSkipsDisabledAndExistingMedia(t *testing.T) {
	fake := &fakeFaceDetector{}
	withGlobalFaceDetector(t, fake)
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/backfill/root", nil, models.FaceRecognitionModeEnabled)
	disabledChild := createFaceRecognitionTestAlbum(t, db, "disabled", "/lib/backfill/root/disabled", &root.ID, models.FaceRecognitionModeDisabled)
	enabledGrandchild := createFaceRecognitionTestAlbum(t, db, "enabled", "/lib/backfill/root/disabled/enabled", &disabledChild.ID, models.FaceRecognitionModeEnabled)
	outside := createFaceRecognitionTestAlbum(t, db, "outside", "/lib/backfill/outside", nil, models.FaceRecognitionModeEnabled)

	rootPhoto := createFaceRecognitionTestMedia(t, db, root.ID, "root-photo.jpg", models.MediaTypePhoto, true)
	createFaceRecognitionTestMedia(t, db, disabledChild.ID, "disabled-photo.jpg", models.MediaTypePhoto, true)
	grandchildPhoto := createFaceRecognitionTestMedia(t, db, enabledGrandchild.ID, "grandchild-photo.jpg", models.MediaTypePhoto, true)
	createFaceRecognitionTestMedia(t, db, root.ID, "root-video.mp4", models.MediaTypeVideo, true)
	createFaceRecognitionTestMedia(t, db, root.ID, "no-thumbnail.jpg", models.MediaTypePhoto, false)
	existingPhoto := createFaceRecognitionTestMedia(t, db, root.ID, "existing.jpg", models.MediaTypePhoto, true)
	createFaceRecognitionTestMedia(t, db, outside.ID, "outside.jpg", models.MediaTypePhoto, true)

	group := createFaceRecognitionTestGroup(t, db, "existing")
	createFaceRecognitionTestFace(t, db, existingPhoto.ID, group.ID)

	require.NoError(t, BackfillFacesForAlbums(db, []int{disabledChild.ID}))
	require.Empty(t, fake.detectedMediaIDs)

	require.NoError(t, BackfillFacesInAlbumTree(db, root.ID))
	require.Equal(t, []int{rootPhoto.ID, grandchildPhoto.ID}, fake.detectedMediaIDs)
}

func TestReconcileAlbumFaceRecognitionCleansDisabledAndBackfillsEnabled(t *testing.T) {
	fake := &fakeFaceDetector{deleteFromDB: true}
	withGlobalFaceDetector(t, fake)
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/reconcile/root", nil, models.FaceRecognitionModeDisabled)
	child := createFaceRecognitionTestAlbum(t, db, "child", "/lib/reconcile/root/child", &root.ID, models.FaceRecognitionModeEnabled)

	rootMedia := createFaceRecognitionTestMedia(t, db, root.ID, "root-face.jpg", models.MediaTypePhoto, true)
	childWithFace := createFaceRecognitionTestMedia(t, db, child.ID, "child-face.jpg", models.MediaTypePhoto, true)
	childWithoutFace := createFaceRecognitionTestMedia(t, db, child.ID, "child-new.jpg", models.MediaTypePhoto, true)

	rootGroup := createFaceRecognitionTestGroup(t, db, "root-group")
	childGroup := createFaceRecognitionTestGroup(t, db, "child-group")
	rootFace := createFaceRecognitionTestFace(t, db, rootMedia.ID, rootGroup.ID)
	childFace := createFaceRecognitionTestFace(t, db, childWithFace.ID, childGroup.ID)

	require.NoError(t, ReconcileAlbumFaceRecognition(db, root.ID))

	require.Equal(t, []int{root.ID}, fake.deletedAlbumIDs)
	require.Equal(t, []int{childWithoutFace.ID}, fake.detectedMediaIDs)
	require.False(t, faceRecognitionTestFaceExists(t, db, rootFace.ID))
	require.True(t, faceRecognitionTestFaceExists(t, db, childFace.ID))
	require.False(t, faceRecognitionTestGroupExists(t, db, rootGroup.ID))
	require.True(t, faceRecognitionTestGroupExists(t, db, childGroup.ID))
}

func TestReconcileAlbumFaceRecognitionWithNilDetectorOnlyCleansUp(t *testing.T) {
	withGlobalFaceDetector(t, nil)
	db := openFaceRecognitionTestDB(t)

	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/reconcile-nil/root", nil, models.FaceRecognitionModeDisabled)
	media := createFaceRecognitionTestMedia(t, db, root.ID, "photo.jpg", models.MediaTypePhoto, true)
	group := createFaceRecognitionTestGroup(t, db, "group")
	face := createFaceRecognitionTestFace(t, db, media.ID, group.ID)

	require.NoError(t, ReconcileAlbumFaceRecognition(db, root.ID))
	require.False(t, faceRecognitionTestFaceExists(t, db, face.ID))
	require.False(t, faceRecognitionTestGroupExists(t, db, group.ID))

	require.Error(t, ReconcileAlbumFaceRecognition(db, 999999))
}
