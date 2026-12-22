package face_detection

import (
	"errors"
	"sync"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

var albumFaceMaintenanceMutex sync.Mutex

func albumSubtreeIDs(db *gorm.DB, albumID int) ([]int, error) {
	albums, err := models.GetChildrenFromAlbums(db, nil, []int{albumID})
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(albums))
	for _, album := range albums {
		ids = append(ids, album.ID)
	}
	if len(ids) == 0 {
		return nil, errors.New("album not found")
	}
	return ids, nil
}

// CleanupFacesForAlbums removes face rows belonging to media in the given albums,
// deletes face groups that became empty, and reloads the detector samples.
func CleanupFacesForAlbums(db *gorm.DB, albumIDs []int) error {
	if len(albumIDs) == 0 {
		return nil
	}
	if GlobalFaceDetector != nil {
		return GlobalFaceDetector.DeleteFacesForAlbums(db, albumIDs)
	}
	return deleteFacesForAlbumsDB(db, albumIDs)
}

func deleteFacesForAlbumsDB(db *gorm.DB, albumIDs []int) error {
	if len(albumIDs) == 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		mediaIDs := tx.Model(&models.Media{}).Select("id").Where("album_id IN ?", albumIDs)
		if err := tx.Where("media_id IN (?)", mediaIDs).Delete(&models.ImageFace{}).Error; err != nil {
			return err
		}
		if err := models.ClearInvalidFaceGroupAvatars(tx); err != nil {
			return err
		}
		return tx.Where("NOT EXISTS (SELECT 1 FROM image_faces WHERE image_faces.face_group_id = face_groups.id)").
			Delete(&models.FaceGroup{}).Error
	})
}

func partitionAlbumFaceRecognition(db *gorm.DB, albumID int) (enabledIDs, disabledIDs []int, err error) {
	ids, err := albumSubtreeIDs(db, albumID)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		resolution, err := ResolveAlbumFaceRecognition(db, id)
		if err != nil {
			return nil, nil, err
		}
		if resolution.Mode == models.FaceRecognitionModeDisabled {
			disabledIDs = append(disabledIDs, id)
		} else {
			enabledIDs = append(enabledIDs, id)
		}
	}
	return enabledIDs, disabledIDs, nil
}

// CleanupDisabledFacesInAlbumTree removes faces from albums in the subtree whose
// effective face recognition mode is disabled.
func CleanupDisabledFacesInAlbumTree(db *gorm.DB, albumID int) error {
	_, disabledIDs, err := partitionAlbumFaceRecognition(db, albumID)
	if err != nil {
		return err
	}
	return CleanupFacesForAlbums(db, disabledIDs)
}

// BackfillFacesForAlbums detects faces for existing photo media without face rows
// in the given albums.
func BackfillFacesForAlbums(db *gorm.DB, albumIDs []int) error {
	if GlobalFaceDetector == nil || len(albumIDs) == 0 {
		return nil
	}

	var mediaList []*models.Media
	err := db.Model(&models.Media{}).
		Where("media.album_id IN ?", albumIDs).
		Where("media.type = ?", models.MediaTypePhoto).
		Where("NOT EXISTS (SELECT 1 FROM image_faces WHERE image_faces.media_id = media.id)").
		Where("EXISTS (SELECT 1 FROM media_urls WHERE media_urls.media_id = media.id AND media_urls.purpose = ?)", models.PhotoThumbnail).
		Order("media.id ASC").
		Find(&mediaList).Error
	if err != nil {
		return err
	}

	var errs []error
	for _, media := range mediaList {
		enabled, err := IsFaceRecognitionEnabledForAlbum(db, media.AlbumID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !enabled {
			continue
		}
		if err := GlobalFaceDetector.DetectFaces(db, media); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func BackfillFacesInAlbumTree(db *gorm.DB, albumID int) error {
	enabledIDs, _, err := partitionAlbumFaceRecognition(db, albumID)
	if err != nil {
		return err
	}
	return BackfillFacesForAlbums(db, enabledIDs)
}

// ReconcileAlbumFaceRecognition synchronizes stored faces with the effective
// face recognition settings for an album and its descendants.
func ReconcileAlbumFaceRecognition(db *gorm.DB, albumID int) error {
	albumFaceMaintenanceMutex.Lock()
	defer albumFaceMaintenanceMutex.Unlock()

	enabledIDs, disabledIDs, err := partitionAlbumFaceRecognition(db, albumID)
	if err != nil {
		return err
	}
	if err := CleanupFacesForAlbums(db, disabledIDs); err != nil {
		return err
	}
	if GlobalFaceDetector == nil {
		return nil
	}
	return BackfillFacesForAlbums(db, enabledIDs)
}
