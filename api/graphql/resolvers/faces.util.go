package resolvers

import (
	"errors"
	"fmt"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

const faceGroupIDIsQuestion = "face_group_id = ?"
const faceGroupIDsInQuestion = "face_group_id IN (?)"
const mediaAlbumIDInQuestion = "media.album_id IN (?)"
const imageFacesIDInQuestion = "image_faces.id IN (?)"

var ErrFaceDetectorNotInitialized = errors.New("face detector not initialized")

func faceGroupNotOwnedError() error {
	return fmt.Errorf("face group does not exist or is not owned by the user: %w", gorm.ErrRecordNotFound)
}

func userOwnedFaceGroup(db *gorm.DB, user *models.User, faceGroupID int) (*models.FaceGroup, error) {
	var faceGroup models.FaceGroup
	if err := db.First(&faceGroup, faceGroupID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, faceGroupNotOwnedError()
		}
		return nil, err
	}
	if user.Admin {
		return &faceGroup, nil
	}

	writeAlbumIDs, err := authorization.NewService(db).AccessibleAlbumIDs(user, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	if len(writeAlbumIDs) == 0 {
		return nil, faceGroupNotOwnedError()
	}

	var albumIDs []int
	if err := db.
		Table("image_faces").
		Joins("JOIN media ON media.id = image_faces.media_id").
		Where("image_faces.face_group_id = ?", faceGroupID).
		Pluck("media.album_id", &albumIDs).Error; err != nil {
		return nil, err
	}
	if len(albumIDs) == 0 {
		return nil, faceGroupNotOwnedError()
	}
	allowed := make(map[int]bool, len(writeAlbumIDs))
	for _, id := range writeAlbumIDs {
		allowed[id] = true
	}
	for _, id := range albumIDs {
		if !allowed[id] {
			return nil, faceGroupNotOwnedError()
		}
	}

	return &faceGroup, nil
}

func getUserOwnedImageFaces(tx *gorm.DB, user *models.User, imageFaceIDs []int) ([]*models.ImageFace, error) {

	if len(imageFaceIDs) == 0 {
		return nil, nil
	}

	query := tx.Model(&models.ImageFace{})

	if !user.Admin {
		writeAlbumIDs, err := authorization.NewService(tx).AccessibleAlbumIDs(user, authorization.PermissionWrite)
		if err != nil {
			return nil, err
		}
		if len(writeAlbumIDs) == 0 {
			return nil, nil
		}

		query = query.
			Joins("JOIN media ON media.id = image_faces.media_id").
			Where("media.album_id IN ?", writeAlbumIDs)
	}

	var userOwnedImageFaces []*models.ImageFace
	if err := query.
		Where(imageFacesIDInQuestion, imageFaceIDs).
		Find(&userOwnedImageFaces).Error; err != nil {
		return nil, err
	}

	return userOwnedImageFaces, nil
}

func hasDuplicateMediaInFaceGroupsUnion(db *gorm.DB, faceGroupIDs ...int) (bool, error) {

	duplicateMediaQuery := db.
		Table("image_faces").
		Select("media_id").
		Where("face_group_id IN ?", faceGroupIDs).
		Group("media_id").
		Having("COUNT(*) > 1")

	var count int64
	if err := db.
		Table("(?) AS duplicate_media", duplicateMediaQuery).
		Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}

func doesFaceGroupContainImages(db *gorm.DB, faceGroupID int, imageFaceIDs []int) (bool, error) {
	duplicateMediaQuery := db.
		Table("image_faces AS candidate").
		Select("candidate.media_id").
		Where(
			"(candidate.face_group_id = ? AND candidate.id NOT IN ?) OR candidate.id IN ?",
			faceGroupID,
			imageFaceIDs,
			imageFaceIDs,
		).
		Group("candidate.media_id").
		Having("COUNT(*) > 1")

	var count int64
	if err := db.
		Table("(?) AS duplicate_media", duplicateMediaQuery).
		Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}

func deleteEmptyFaceGroups(sourceFaceGroups []*models.FaceGroup, tx *gorm.DB) error {
	for _, faceGroup := range sourceFaceGroups {
		var count int64
		if err := tx.Model(&models.ImageFace{}).Where(faceGroupIDIsQuestion, faceGroup.ID).Count(&count).Error; err != nil {
			return err
		}

		if count == 0 {
			if err := tx.Delete(&faceGroup).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func deleteFaceGroups(sourceFaceGroups []*models.FaceGroup, tx *gorm.DB) error {
	for _, faceGroup := range sourceFaceGroups {
		if err := tx.Delete(&faceGroup).Error; err != nil {
			return fmt.Errorf("Delete FaceGroup(%d) error: %w", faceGroup.ID, err)
		}
	}
	return nil
}
