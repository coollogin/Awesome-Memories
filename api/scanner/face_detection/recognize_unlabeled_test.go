package face_detection

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestUpdateRecognizedImageFaceMovesFaceToMatchedGroup(t *testing.T) {
	db := openFaceRecognitionTestDB(t)
	root := createFaceRecognitionTestAlbum(t, db, "root", "/lib/recognize-unlabeled/root", nil, models.FaceRecognitionModeEnabled)
	media := createFaceRecognitionTestMedia(t, db, root.ID, "recognized.jpg", models.MediaTypePhoto, true)
	unlabeled := &models.FaceGroup{}
	require.NoError(t, db.Create(unlabeled).Error)
	matched := createFaceRecognitionTestGroup(t, db, "Matched person")
	face := createFaceRecognitionTestFace(t, db, media.ID, unlabeled.ID)

	updated, err := updateRecognizedImageFace(db, face.ID, int32(matched.ID))
	require.NoError(t, err)
	require.Equal(t, matched.ID, updated.FaceGroupID)

	var stored models.ImageFace
	require.NoError(t, db.First(&stored, face.ID).Error)
	require.Equal(t, matched.ID, stored.FaceGroupID)
}
