package resolvers

import (
	"context"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type hiddenResolverFaceDetector struct {
	reloadCount int
}

func (d *hiddenResolverFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error {
	d.reloadCount++
	return nil
}
func (d *hiddenResolverFaceDetector) DetectFaces(*gorm.DB, *models.Media) error {
	return nil
}
func (d *hiddenResolverFaceDetector) DeleteFacesForAlbums(*gorm.DB, []int) error {
	return nil
}
func (d *hiddenResolverFaceDetector) MergeCategories(int32, int32) {}
func (d *hiddenResolverFaceDetector) MergeImageFaces([]int, int32) {}
func (d *hiddenResolverFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	return nil, nil
}

func TestFaceGroupHiddenResolvers(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	detector := &hiddenResolverFaceDetector{}
	face_detection.GlobalFaceDetector = detector
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := test_utils.DatabaseTest(t)

	password := "1234"
	admin, err := models.RegisterUser(db, "hidden_admin", &password, true)
	require.NoError(t, err)
	adminCtx := auth.AddUserToContext(context.Background(), admin)

	album := models.Album{Title: "Trips", Path: "/lib/hidden-resolvers/trips"}
	require.NoError(t, db.Create(&album).Error)
	media := models.Media{
		Title:    "trip.jpg",
		Path:     "/lib/hidden-resolvers/trips/trip.jpg",
		AlbumID:  album.ID,
		DateShot: time.Now().UTC(),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)

	familyLabel := "Family"
	visibleGroup := models.FaceGroup{Label: &familyLabel}
	hiddenGroup := models.FaceGroup{Hidden: true}
	require.NoError(t, db.Create(&visibleGroup).Error)
	require.NoError(t, db.Create(&hiddenGroup).Error)

	visibleFace := models.ImageFace{FaceGroupID: visibleGroup.ID, MediaID: media.ID}
	hiddenFace := models.ImageFace{FaceGroupID: hiddenGroup.ID, MediaID: media.ID}
	require.NoError(t, db.Create(&visibleFace).Error)
	require.NoError(t, db.Create(&hiddenFace).Error)

	resolver := &Resolver{database: db}
	query := &queryResolver{Resolver: resolver}
	mutation := &mutationResolver{Resolver: resolver}
	mediaResolver := &mediaResolver{Resolver: resolver}

	faceGroups, err := query.MyFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, faceGroups, 1)
	require.Equal(t, visibleGroup.ID, faceGroups[0].ID)

	hiddenGroups, err := query.MyHiddenFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, hiddenGroups, 1)
	require.Equal(t, hiddenGroup.ID, hiddenGroups[0].ID)

	mediaFaces, err := mediaResolver.Faces(adminCtx, &media)
	require.NoError(t, err)
	require.Len(t, mediaFaces, 1)
	require.Equal(t, visibleFace.ID, mediaFaces[0].ID)

	hiddenResult, err := mutation.SetFaceGroupHidden(adminCtx, visibleGroup.ID, true)
	require.NoError(t, err)
	require.True(t, hiddenResult.Hidden)
	require.Equal(t, 1, detector.reloadCount)

	var stored models.FaceGroup
	require.NoError(t, db.First(&stored, visibleGroup.ID).Error)
	require.True(t, stored.Hidden)

	faceGroups, err = query.MyFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Empty(t, faceGroups)

	hiddenGroups, err = query.MyHiddenFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, hiddenGroups, 2)

	restoredResult, err := mutation.SetFaceGroupHidden(adminCtx, visibleGroup.ID, false)
	require.NoError(t, err)
	require.False(t, restoredResult.Hidden)
	require.Equal(t, 2, detector.reloadCount)

	faceGroups, err = query.MyFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, faceGroups, 1)
	require.Equal(t, visibleGroup.ID, faceGroups[0].ID)

	hiddenGroups, err = query.MyHiddenFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, hiddenGroups, 1)
	require.Equal(t, hiddenGroup.ID, hiddenGroups[0].ID)

	nonAdmin, err := models.RegisterUser(db, "hidden_non_admin", &password, false)
	require.NoError(t, err)
	nonAdminCtx := auth.AddUserToContext(context.Background(), nonAdmin)
	_, err = mutation.SetFaceGroupHidden(nonAdminCtx, visibleGroup.ID, true)
	require.Error(t, err)
	require.EqualError(t, err, "user must be admin")

	require.NoError(t, db.Model(nonAdmin).Association("Albums").Append(&album))
	_, err = mutation.SetFaceGroupHidden(nonAdminCtx, visibleGroup.ID, true)
	require.EqualError(t, err, "user must be admin")

	var storedVisible models.FaceGroup
	require.NoError(t, db.First(&storedVisible, visibleGroup.ID).Error)
	require.False(t, storedVisible.Hidden)
}
