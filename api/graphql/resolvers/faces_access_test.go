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

type accessFaceDetector struct {
	recognizeCalls int
}

func (d *accessFaceDetector) ReloadFacesFromDatabase(*gorm.DB) error { return nil }
func (d *accessFaceDetector) DetectFaces(*gorm.DB, *models.Media) error {
	return nil
}
func (d *accessFaceDetector) DeleteFacesForAlbums(*gorm.DB, []int) error { return nil }
func (d *accessFaceDetector) MergeCategories(int32, int32)               {}
func (d *accessFaceDetector) MergeImageFaces([]int, int32)               {}
func (d *accessFaceDetector) RecognizeUnlabeledFaces(*gorm.DB, *models.User) ([]*models.ImageFace, error) {
	d.recognizeCalls++
	return nil, nil
}

func TestNonAdminPeopleAccess(t *testing.T) {
	previous := face_detection.GlobalFaceDetector
	detector := &accessFaceDetector{}
	face_detection.GlobalFaceDetector = detector
	t.Cleanup(func() { face_detection.GlobalFaceDetector = previous })

	db := test_utils.DatabaseTest(t)
	password := "1234"
	admin, err := models.RegisterUser(db, "people_access_admin", &password, true)
	require.NoError(t, err)
	reader, err := models.RegisterUser(db, "people_access_reader", &password, false)
	require.NoError(t, err)
	adminCtx := auth.AddUserToContext(context.Background(), admin)
	readerCtx := auth.AddUserToContext(context.Background(), reader)

	openAlbum := models.Album{Title: "Open", Path: "/lib/people-access/open"}
	closedAlbum := models.Album{Title: "Closed", Path: "/lib/people-access/closed"}
	require.NoError(t, db.Create(&openAlbum).Error)
	require.NoError(t, db.Create(&closedAlbum).Error)
	require.NoError(t, db.Model(reader).Association("Albums").Append(&openAlbum))

	openMedia := models.Media{
		Title: "open.jpg", Path: "/lib/people-access/open/open.jpg",
		AlbumID: openAlbum.ID, DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	closedMedia := models.Media{
		Title: "closed.jpg", Path: "/lib/people-access/closed/closed.jpg",
		AlbumID: closedAlbum.ID, DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&openMedia).Error)
	require.NoError(t, db.Create(&closedMedia).Error)

	namedLabel := "Alice"
	hiddenLabel := "Hidden Alice"
	closedLabel := "Closed Person"
	namedOpen := models.FaceGroup{Label: &namedLabel}
	unlabeledOpen := models.FaceGroup{}
	hiddenOpen := models.FaceGroup{Label: &hiddenLabel, Hidden: true}
	namedClosed := models.FaceGroup{Label: &closedLabel}
	require.NoError(t, db.Create(&namedOpen).Error)
	require.NoError(t, db.Create(&unlabeledOpen).Error)
	require.NoError(t, db.Create(&hiddenOpen).Error)
	require.NoError(t, db.Create(&namedClosed).Error)

	namedOpenFace := models.ImageFace{FaceGroupID: namedOpen.ID, MediaID: openMedia.ID}
	unlabeledOpenFace := models.ImageFace{FaceGroupID: unlabeledOpen.ID, MediaID: openMedia.ID}
	hiddenOpenFace := models.ImageFace{FaceGroupID: hiddenOpen.ID, MediaID: openMedia.ID}
	namedClosedFace := models.ImageFace{FaceGroupID: namedClosed.ID, MediaID: closedMedia.ID}
	require.NoError(t, db.Create(&namedOpenFace).Error)
	require.NoError(t, db.Create(&unlabeledOpenFace).Error)
	require.NoError(t, db.Create(&hiddenOpenFace).Error)
	require.NoError(t, db.Create(&namedClosedFace).Error)

	resolver := &Resolver{database: db}
	query := &queryResolver{Resolver: resolver}
	mutation := &mutationResolver{Resolver: resolver}
	mediaResolver := &mediaResolver{Resolver: resolver}

	groups, err := query.MyFaceGroups(readerCtx, nil)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, namedOpen.ID, groups[0].ID)

	groups, err = query.MyFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	adminGroupIDs := make([]int, 0, len(groups))
	for _, group := range groups {
		adminGroupIDs = append(adminGroupIDs, group.ID)
	}
	require.ElementsMatch(t, []int{namedOpen.ID, unlabeledOpen.ID, namedClosed.ID}, adminGroupIDs)

	hiddenGroups, err := query.MyHiddenFaceGroups(readerCtx, nil)
	require.NoError(t, err)
	require.Empty(t, hiddenGroups)

	hiddenGroups, err = query.MyHiddenFaceGroups(adminCtx, nil)
	require.NoError(t, err)
	require.Len(t, hiddenGroups, 1)
	require.Equal(t, hiddenOpen.ID, hiddenGroups[0].ID)

	_, err = query.FaceGroup(readerCtx, unlabeledOpen.ID)
	require.EqualError(t, err, "forbidden")
	_, err = query.FaceGroup(readerCtx, hiddenOpen.ID)
	require.EqualError(t, err, "forbidden")
	_, err = query.FaceGroup(readerCtx, namedClosed.ID)
	require.EqualError(t, err, "forbidden")
	allowedGroup, err := query.FaceGroup(readerCtx, namedOpen.ID)
	require.NoError(t, err)
	require.Equal(t, namedOpen.ID, allowedGroup.ID)

	for _, groupID := range []int{unlabeledOpen.ID, hiddenOpen.ID, namedClosed.ID} {
		adminGroup, err := query.FaceGroup(adminCtx, groupID)
		require.NoError(t, err)
		require.Equal(t, groupID, adminGroup.ID)
	}

	readerFaces, err := mediaResolver.Faces(readerCtx, &openMedia)
	require.NoError(t, err)
	require.Len(t, readerFaces, 1)
	require.Equal(t, namedOpenFace.ID, readerFaces[0].ID)

	adminFaces, err := mediaResolver.Faces(adminCtx, &openMedia)
	require.NoError(t, err)
	adminFaceIDs := make([]int, 0, len(adminFaces))
	for _, face := range adminFaces {
		adminFaceIDs = append(adminFaceIDs, face.ID)
	}
	require.ElementsMatch(t, []int{namedOpenFace.ID, unlabeledOpenFace.ID}, adminFaceIDs)

	newLabel := "Changed"
	_, err = mutation.SetFaceGroupLabel(readerCtx, namedOpen.ID, &newLabel)
	require.EqualError(t, err, "user must be admin")
	var storedNamed models.FaceGroup
	require.NoError(t, db.First(&storedNamed, namedOpen.ID).Error)
	require.NotNil(t, storedNamed.Label)
	require.Equal(t, namedLabel, *storedNamed.Label)

	_, err = mutation.SetFaceGroupHidden(readerCtx, namedOpen.ID, true)
	require.EqualError(t, err, "user must be admin")
	var storedVisible models.FaceGroup
	require.NoError(t, db.First(&storedVisible, namedOpen.ID).Error)
	require.False(t, storedVisible.Hidden)

	_, err = mutation.CombineFaceGroups(readerCtx, namedOpen.ID, []int{unlabeledOpen.ID})
	require.EqualError(t, err, "user must be admin")
	var storedUnlabeledFace models.ImageFace
	require.NoError(t, db.First(&storedUnlabeledFace, unlabeledOpenFace.ID).Error)
	require.Equal(t, unlabeledOpen.ID, storedUnlabeledFace.FaceGroupID)

	_, err = mutation.MoveImageFaces(readerCtx, []int{unlabeledOpenFace.ID}, namedOpen.ID)
	require.EqualError(t, err, "user must be admin")
	require.NoError(t, db.First(&storedUnlabeledFace, unlabeledOpenFace.ID).Error)
	require.Equal(t, unlabeledOpen.ID, storedUnlabeledFace.FaceGroupID)

	_, err = mutation.DetachImageFaces(readerCtx, []int{namedOpenFace.ID})
	require.EqualError(t, err, "user must be admin")
	var storedNamedFace models.ImageFace
	require.NoError(t, db.First(&storedNamedFace, namedOpenFace.ID).Error)
	require.Equal(t, namedOpen.ID, storedNamedFace.FaceGroupID)

	_, err = mutation.RecognizeUnlabeledFaces(readerCtx)
	require.EqualError(t, err, "user must be admin")
	require.Equal(t, 0, detector.recognizeCalls)

	_, err = mutation.RecognizeUnlabeledFaces(adminCtx)
	require.NoError(t, err)
	require.Equal(t, 1, detector.recognizeCalls)
}
