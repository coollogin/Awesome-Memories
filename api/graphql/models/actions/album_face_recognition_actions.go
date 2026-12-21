package actions

import (
	"errors"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"gorm.io/gorm"
)

var ErrInvalidFaceRecognitionMode = errors.New("invalid face recognition mode")

func SetAlbumFaceRecognitionMode(db *gorm.DB, actor *models.User, albumID int, mode models.FaceRecognitionMode) (*models.Album, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if !mode.IsValid() {
		return nil, ErrInvalidFaceRecognitionMode
	}

	var album models.Album
	if err := db.First(&album, albumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("album not found")
		}
		return nil, err
	}

	previousMode := album.FaceRecognitionMode.Normalized()
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&album).Update("face_recognition_mode", mode).Error; err != nil {
			return err
		}
		return authorization.AuditRecorder{DB: db}.Record(
			tx,
			actor,
			"album.face_recognition.set",
			"album",
			&albumID,
			"success",
			map[string]any{
				"before_mode": string(previousMode),
				"mode":        string(mode),
			},
		)
	})
	if err != nil {
		return nil, err
	}

	if err := face_detection.CleanupDisabledFacesInAlbumTree(db, albumID); err != nil {
		return nil, err
	}

	if err := db.First(&album, albumID).Error; err != nil {
		return nil, err
	}
	return &album, nil
}
