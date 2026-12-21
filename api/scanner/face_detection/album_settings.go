package face_detection

import (
	"errors"
	"fmt"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type AlbumFaceRecognition struct {
	Mode             models.FaceRecognitionMode
	SourceAlbumID    *int
	SourceAlbumTitle string
}

func ResolveAlbumFaceRecognition(db *gorm.DB, albumID int) (AlbumFaceRecognition, error) {
	visited := make(map[int]bool)
	currentID := albumID

	for {
		if visited[currentID] {
			return AlbumFaceRecognition{Mode: models.FaceRecognitionModeEnabled}, nil
		}
		visited[currentID] = true

		var album models.Album
		if err := db.Select("id", "title", "parent_album_id", "face_recognition_mode").
			First(&album, currentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return AlbumFaceRecognition{}, fmt.Errorf("album not found")
			}
			return AlbumFaceRecognition{}, err
		}

		switch album.FaceRecognitionMode.Normalized() {
		case models.FaceRecognitionModeEnabled:
			sourceID := album.ID
			return AlbumFaceRecognition{
				Mode:             models.FaceRecognitionModeEnabled,
				SourceAlbumID:    &sourceID,
				SourceAlbumTitle: album.Title,
			}, nil
		case models.FaceRecognitionModeDisabled:
			sourceID := album.ID
			return AlbumFaceRecognition{
				Mode:             models.FaceRecognitionModeDisabled,
				SourceAlbumID:    &sourceID,
				SourceAlbumTitle: album.Title,
			}, nil
		}

		if album.ParentAlbumID == nil {
			return AlbumFaceRecognition{Mode: models.FaceRecognitionModeEnabled}, nil
		}
		currentID = *album.ParentAlbumID
	}
}

func IsFaceRecognitionEnabledForAlbum(db *gorm.DB, albumID int) (bool, error) {
	resolution, err := ResolveAlbumFaceRecognition(db, albumID)
	if err != nil {
		return false, err
	}
	return resolution.Mode == models.FaceRecognitionModeEnabled, nil
}
