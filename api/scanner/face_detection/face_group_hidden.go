package face_detection

import (
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

func loadVisibleFaceSamples(db *gorm.DB) ([]*models.ImageFace, error) {
	var imageFaces []*models.ImageFace
	err := db.Model(&models.ImageFace{}).
		Joins("JOIN face_groups ON face_groups.id = image_faces.face_group_id").
		Where("face_groups.hidden = ?", false).
		Find(&imageFaces).Error
	return imageFaces, err
}

func unlabeledFaceGroupsForAlbums(tx *gorm.DB, albumIDs []int) ([]*models.FaceGroup, error) {
	if len(albumIDs) == 0 {
		return []*models.FaceGroup{}, nil
	}

	var unlabeledFaceGroups []*models.FaceGroup
	err := tx.
		Joins("JOIN image_faces ON image_faces.face_group_id = face_groups.id").
		Joins("JOIN media ON image_faces.media_id = media.id").
		Where("face_groups.label IS NULL").
		Where("face_groups.hidden = ?", false).
		Where("media.album_id IN ?", albumIDs).
		Group("face_groups.id").
		Find(&unlabeledFaceGroups).Error

	return unlabeledFaceGroups, err
}
