package face_detection

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestVisibleFaceSamplesExcludeHiddenGroups(t *testing.T) {
	db := openFaceRecognitionTestDB(t)
	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/hidden-samples/root", nil, models.FaceRecognitionModeEnabled)
	media := createFaceRecognitionTestMedia(t, db, root.ID, "samples.jpg", models.MediaTypePhoto, true)

	visibleGroup := &models.FaceGroup{Label: stringPointer("Family")}
	hiddenLabel := "Stranger"
	hiddenGroup := &models.FaceGroup{Label: &hiddenLabel, Hidden: true}
	require.NoError(t, db.Create(visibleGroup).Error)
	require.NoError(t, db.Create(hiddenGroup).Error)

	visibleFace := createFaceRecognitionTestFace(t, db, media.ID, visibleGroup.ID)
	createFaceRecognitionTestFace(t, db, media.ID, hiddenGroup.ID)

	faces, err := loadVisibleFaceSamples(db)
	require.NoError(t, err)
	require.Len(t, faces, 1)
	require.Equal(t, visibleFace.ID, faces[0].ID)
}

func TestUnlabeledFaceGroupsForAlbumsExcludeHiddenGroups(t *testing.T) {
	db := openFaceRecognitionTestDB(t)
	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/hidden-unlabeled/root", nil, models.FaceRecognitionModeEnabled)
	media := createFaceRecognitionTestMedia(t, db, root.ID, "unlabeled.jpg", models.MediaTypePhoto, true)

	visibleGroup := &models.FaceGroup{}
	hiddenGroup := &models.FaceGroup{Hidden: true}
	labeledLabel := "Family"
	labeledGroup := &models.FaceGroup{Label: &labeledLabel}
	require.NoError(t, db.Create(visibleGroup).Error)
	require.NoError(t, db.Create(hiddenGroup).Error)
	require.NoError(t, db.Create(labeledGroup).Error)

	createFaceRecognitionTestFace(t, db, media.ID, visibleGroup.ID)
	createFaceRecognitionTestFace(t, db, media.ID, hiddenGroup.ID)
	createFaceRecognitionTestFace(t, db, media.ID, labeledGroup.ID)

	groups, err := unlabeledFaceGroupsForAlbums(db, []int{root.ID})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, visibleGroup.ID, groups[0].ID)
}

func stringPointer(value string) *string {
	return &value
}
