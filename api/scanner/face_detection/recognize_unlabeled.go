package face_detection

import (
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

func updateRecognizedImageFace(tx *gorm.DB, imageFaceID int, faceGroupID int32) (*models.ImageFace, error) {
	var imageFace models.ImageFace
	if err := tx.First(&imageFace, imageFaceID).Error; err != nil {
		return nil, err
	}

	if err := tx.Model(&imageFace).Update("face_group_id", int(faceGroupID)).Error; err != nil {
		return nil, err
	}
	imageFace.FaceGroupID = int(faceGroupID)

	return &imageFace, nil
}
