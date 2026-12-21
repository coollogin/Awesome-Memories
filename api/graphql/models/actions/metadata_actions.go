package actions

import (
	"context"
	"errors"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"gorm.io/gorm"
)

var newMetadataWriteBackService = func(db *gorm.DB) *metadata.Service {
	return metadata.NewService(db, metadata.ExifToolCodec{})
}

func loadMediaForMetadata(db *gorm.DB, actor *models.User, mediaID int, permission authorization.Permission) (*models.Media, error) {
	if actor == nil {
		return nil, errors.New("unauthorized")
	}
	var media models.Media
	if err := db.First(&media, mediaID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("media not found")
		}
		return nil, err
	}
	allowed, err := authorization.NewService(db).CanMedia(actor, &media, permission)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}
	return &media, nil
}

func GetMediaMetadata(db *gorm.DB, actor *models.User, mediaID int) (*models.MetadataView, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionRead)
	if err != nil {
		return nil, err
	}
	return metadata.LoadMetadataView(db, media.ID)
}

func PlanMediaWriteBack(db *gorm.DB, actor *models.User, mediaID, expectedRevision int) (*metadata.WriteBackPlan, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	return newMetadataWriteBackService(db).PlanWriteBack(context.Background(), media, expectedRevision)
}

func ExecuteMediaWriteBack(db *gorm.DB, actor *models.User, mediaID, expectedRevision int, fingerprint string, overwriteExternal bool) (*metadata.WriteBackResult, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	return newMetadataWriteBackService(db).ExecuteWriteBack(context.Background(), media, actor.ID, expectedRevision, fingerprint, overwriteExternal)
}

func recordMetadataEditAudit(tx *gorm.DB, actor *models.User, media *models.Media, action string, details map[string]any) error {
	recorder := authorization.AuditRecorder{DB: tx}
	if err := recorder.Record(tx, actor, action, "media", &media.ID, "success", details); err != nil {
		return err
	}
	return recorder.RecordAdminBypass(tx, actor, "media", &media.ID, action)
}

func SetMediaTags(db *gorm.DB, actor *models.User, mediaID, expectedRevision int, tags []string) (*models.MetadataView, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	var view *models.MetadataView
	err = db.Transaction(func(tx *gorm.DB) error {
		view, err = metadata.SetTagsTx(tx, media, actor.ID, expectedRevision, tags)
		if err != nil {
			return err
		}
		return recordMetadataEditAudit(tx, actor, media, "metadata.tags.set", map[string]any{
			"media_id":  media.ID,
			"revision":  view.Revision,
			"tag_count": len(view.Tags),
		})
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func SetMediaDescription(db *gorm.DB, actor *models.User, mediaID, expectedRevision int, lang, text string) (*models.MetadataView, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	var view *models.MetadataView
	err = db.Transaction(func(tx *gorm.DB) error {
		view, err = metadata.SetDescriptionTx(tx, media, actor.ID, expectedRevision, lang, text)
		if err != nil {
			return err
		}
		return recordMetadataEditAudit(tx, actor, media, "metadata.description.set", map[string]any{
			"media_id": media.ID,
			"revision": view.Revision,
			"lang":     lang,
		})
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func DeleteMediaDescription(db *gorm.DB, actor *models.User, mediaID, expectedRevision int, lang string) (*models.MetadataView, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	var view *models.MetadataView
	err = db.Transaction(func(tx *gorm.DB) error {
		view, err = metadata.DeleteDescriptionTx(tx, media, actor.ID, expectedRevision, lang)
		if err != nil {
			return err
		}
		return recordMetadataEditAudit(tx, actor, media, "metadata.description.delete", map[string]any{
			"media_id": media.ID,
			"revision": view.Revision,
			"lang":     lang,
		})
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func SetMediaDefaultDescription(db *gorm.DB, actor *models.User, mediaID, expectedRevision int, lang string) (*models.MetadataView, error) {
	media, err := loadMediaForMetadata(db, actor, mediaID, authorization.PermissionWrite)
	if err != nil {
		return nil, err
	}
	var view *models.MetadataView
	err = db.Transaction(func(tx *gorm.DB) error {
		view, err = metadata.SetDefaultDescriptionTx(tx, media, actor.ID, expectedRevision, lang)
		if err != nil {
			return err
		}
		return recordMetadataEditAudit(tx, actor, media, "metadata.description.set_default", map[string]any{
			"media_id": media.ID,
			"revision": view.Revision,
			"lang":     lang,
		})
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}
