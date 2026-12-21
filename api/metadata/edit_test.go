package metadata_test

import (
	"errors"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestLoadMetadataViewEmptyAndFirstEdit(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	view, err := metadata.LoadMetadataView(db, media.ID)
	require.NoError(t, err)
	require.Equal(t, media.ID, view.MediaID)
	require.Equal(t, 0, view.Revision)
	require.Equal(t, string(models.MetadataSyncNotImported), view.SyncStatus)
	require.Empty(t, view.Tags)
	require.Empty(t, view.Descriptions)

	view, err = metadata.SetTagsTx(db, media, 7, 0, []string{" beta ", "alpha", "beta", "", "   "})
	require.NoError(t, err)
	require.Equal(t, 1, view.Revision)
	require.Equal(t, string(models.MetadataSyncDBAhead), view.SyncStatus)
	require.Len(t, view.Tags, 2)
	require.Equal(t, "beta", view.Tags[0].Value)
	require.Equal(t, "alpha", view.Tags[1].Value)
	require.Equal(t, metadata.OriginUserEdit, view.Tags[0].Origin)
	require.Empty(t, view.Descriptions)

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncDBAhead, meta.SyncStatus)
	require.True(t, meta.TagsInitialized)
	require.False(t, meta.DescriptionsInitialized)
	rows := loadMetadataTags(t, db, media.ID)
	require.Len(t, rows, 2)
	require.NotNil(t, rows[0].UpdatedByUserID)
	require.Equal(t, 7, *rows[0].UpdatedByUserID)
	require.Nil(t, rows[0].SourceModifiedAt)
	require.False(t, rows[0].ObservedAt.IsZero())

	_, err = metadata.SetTagsTx(db, media, 7, 0, []string{"stale"})
	require.ErrorIs(t, err, metadata.ErrRevisionConflict)
	rows = loadMetadataTags(t, db, media.ID)
	require.Len(t, rows, 2)
}

func TestEditTagsPreservesProvenance(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	modified := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	observed := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.MediaMetadata{
		MediaID: media.ID, Revision: 3, SyncStatus: models.MetadataSyncInSync,
		TagsInitialized: true, DescriptionsInitialized: true,
	}).Error)
	require.NoError(t, db.Create(&[]models.MediaMetadataTag{
		{MediaID: media.ID, Value: "alpha", Position: 0, Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: &modified, ObservedAt: observed, UpdatedByUserID: intPtr(2)},
		{MediaID: media.ID, Value: "beta", Position: 1, Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: &modified, ObservedAt: observed, UpdatedByUserID: intPtr(2)},
	}).Error)

	view, err := metadata.SetTagsTx(db, media, 9, 3, []string{"beta", " gamma ", "alpha", "alpha"})
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)
	require.Equal(t, string(models.MetadataSyncDBAhead), view.SyncStatus)
	require.Equal(t, []string{"beta", "gamma", "alpha"}, []string{view.Tags[0].Value, view.Tags[1].Value, view.Tags[2].Value})

	rows := loadMetadataTags(t, db, media.ID)
	require.Len(t, rows, 3)
	require.Equal(t, metadata.OriginEmbeddedXMP, rows[0].Origin)
	require.NotNil(t, rows[0].SourceModifiedAt)
	require.True(t, rows[0].SourceModifiedAt.Equal(modified))
	require.NotNil(t, rows[0].UpdatedByUserID)
	require.Equal(t, 2, *rows[0].UpdatedByUserID)
	require.Equal(t, metadata.OriginUserEdit, rows[1].Origin)
	require.Nil(t, rows[1].SourceModifiedAt)
	require.NotNil(t, rows[1].UpdatedByUserID)
	require.Equal(t, 9, *rows[1].UpdatedByUserID)
	require.Equal(t, metadata.OriginEmbeddedXMP, rows[2].Origin)
}

func TestEditDescriptionsPointOperations(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	exifRow := models.MediaEXIF{Description: stringPointer("Legacy")}
	require.NoError(t, db.Create(&exifRow).Error)
	require.NoError(t, db.Model(media).Update("exif_id", exifRow.ID).Error)
	media.ExifID = &exifRow.ID

	observed := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	modified := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.MediaMetadata{
		MediaID: media.ID, Revision: 1, SyncStatus: models.MetadataSyncInSync,
		TagsInitialized: true, DescriptionsInitialized: true,
	}).Error)
	require.NoError(t, db.Create(&[]models.MediaMetadataDescription{
		{MediaID: media.ID, Lang: "x-default", Text: "Default", Position: 0, Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: &modified, ObservedAt: observed},
		{MediaID: media.ID, Lang: "ru", Text: "Русский", Position: 1, Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: &modified, ObservedAt: observed},
		{MediaID: media.ID, Lang: "en", Text: "English", Position: 2, Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: &modified, ObservedAt: observed},
	}).Error)

	view, err := metadata.SetDescriptionTx(db, media, 5, 1, "RU", "Новый русский")
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Equal(t, "x-default", view.Descriptions[0].Lang)
	require.Equal(t, "Default", view.Descriptions[0].Text)
	require.Equal(t, "ru", view.Descriptions[1].Lang)
	require.Equal(t, "Новый русский", view.Descriptions[1].Text)
	require.Equal(t, metadata.OriginUserEdit, view.Descriptions[1].Origin)
	require.Equal(t, "en", view.Descriptions[2].Lang)
	require.Equal(t, "English", view.Descriptions[2].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, view.Descriptions[2].Origin)

	rows := loadMetadataDescriptions(t, db, media.ID)
	require.Equal(t, metadata.OriginUserEdit, rows[1].Origin)
	require.Nil(t, rows[1].SourceModifiedAt)
	require.NotNil(t, rows[1].UpdatedByUserID)
	require.Equal(t, 5, *rows[1].UpdatedByUserID)
	require.NotNil(t, rows[2].SourceModifiedAt)

	var reloadedExif models.MediaEXIF
	require.NoError(t, db.First(&reloadedExif, exifRow.ID).Error)
	require.NotNil(t, reloadedExif.Description)
	require.Equal(t, "Default", *reloadedExif.Description)

	view, err = metadata.DeleteDescriptionTx(db, media, 5, 2, "x-default")
	require.NoError(t, err)
	require.Equal(t, 3, view.Revision)
	require.Len(t, view.Descriptions, 2)
	require.Equal(t, "ru", view.Descriptions[0].Lang)
	require.NoError(t, db.First(&reloadedExif, exifRow.ID).Error)
	require.NotNil(t, reloadedExif.Description)
	require.Equal(t, "Новый русский", *reloadedExif.Description)

	view, err = metadata.SetDescriptionTx(db, media, 5, 3, "de", "Deutsch")
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)
	require.Len(t, view.Descriptions, 3)
	require.Equal(t, "de", view.Descriptions[2].Lang)

	_, err = metadata.DeleteDescriptionTx(db, media, 5, 4, "ru")
	require.NoError(t, err)
	_, err = metadata.DeleteDescriptionTx(db, media, 5, 5, "en")
	require.NoError(t, err)
	view, err = metadata.DeleteDescriptionTx(db, media, 5, 6, "de")
	require.NoError(t, err)
	require.Equal(t, 7, view.Revision)
	require.Empty(t, view.Descriptions)
	require.NoError(t, db.First(&reloadedExif, exifRow.ID).Error)
	require.Nil(t, reloadedExif.Description)
}

func TestSetDefaultDescriptionCopiesAndKeepsOriginal(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	exifRow := models.MediaEXIF{}
	require.NoError(t, db.Create(&exifRow).Error)
	require.NoError(t, db.Model(media).Update("exif_id", exifRow.ID).Error)
	media.ExifID = &exifRow.ID
	observed := time.Now().UTC()
	require.NoError(t, db.Create(&models.MediaMetadata{MediaID: media.ID, Revision: 1, SyncStatus: models.MetadataSyncInSync}).Error)
	require.NoError(t, db.Create(&[]models.MediaMetadataDescription{
		{MediaID: media.ID, Lang: "ru", Text: "Русский", Position: 0, Origin: metadata.OriginEmbeddedXMP, ObservedAt: observed},
		{MediaID: media.ID, Lang: "en", Text: "English", Position: 1, Origin: metadata.OriginEmbeddedXMP, ObservedAt: observed},
	}).Error)

	view, err := metadata.SetDefaultDescriptionTx(db, media, 4, 1, "ru")
	require.NoError(t, err)
	require.Equal(t, 2, view.Revision)
	require.Len(t, view.Descriptions, 3)
	require.Equal(t, "x-default", view.Descriptions[2].Lang)
	require.Equal(t, "Русский", view.Descriptions[2].Text)
	require.Equal(t, metadata.OriginUserEdit, view.Descriptions[2].Origin)
	require.True(t, view.Descriptions[2].IsDefault)
	require.Equal(t, "ru", view.Descriptions[0].Lang)
	require.Equal(t, "Русский", view.Descriptions[0].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, view.Descriptions[0].Origin)
	var exif models.MediaEXIF
	require.NoError(t, db.First(&exif, exifRow.ID).Error)
	require.NotNil(t, exif.Description)
	require.Equal(t, "Русский", *exif.Description)

	_, err = metadata.SetDefaultDescriptionTx(db, media, 4, 2, "fr")
	require.ErrorIs(t, err, metadata.ErrDescriptionNotFound)
	_, err = metadata.SetDescriptionTx(db, media, 4, 2, "bad tag!", "text")
	require.ErrorIs(t, err, metadata.ErrInvalidLanguage)
	_, err = metadata.SetDescriptionTx(db, media, 4, 2, " ", "text")
	require.ErrorIs(t, err, metadata.ErrLanguageRequired)
	_, err = metadata.SetDescriptionTx(db, media, 4, 2, "de", "   ")
	require.ErrorIs(t, err, metadata.ErrDescriptionTextRequired)
	_, err = metadata.DeleteDescriptionTx(db, media, 4, 2, "de")
	require.ErrorIs(t, err, metadata.ErrDescriptionNotFound)
}

func TestDuplicateLangBlocksOnlyAffectedVariantAndPreservesStatus(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	observed := time.Now().UTC()
	require.NoError(t, db.Create(&models.MediaMetadata{MediaID: media.ID, Revision: 2, SyncStatus: models.MetadataSyncConflict}).Error)
	require.NoError(t, db.Create(&[]models.MediaMetadataDescription{
		{MediaID: media.ID, Lang: "en", Text: "English", Position: 0, Origin: metadata.OriginEmbeddedXMP, ObservedAt: observed},
		{MediaID: media.ID, Lang: "x-default", Text: "Default", Position: 1, Origin: metadata.OriginEmbeddedXMP, ObservedAt: observed},
	}).Error)
	require.NoError(t, db.Create(&models.MediaMetadataConflict{
		MediaID: media.ID, Field: metadata.ConflictFieldDescription, Lang: "ru",
		Reason: metadata.ConflictReasonDuplicateLang, Candidates: "[]",
	}).Error)

	_, err := metadata.SetDescriptionTx(db, media, 1, 2, "ru", "Текст")
	require.ErrorIs(t, err, metadata.ErrDuplicateLangConflict)
	_, err = metadata.DeleteDescriptionTx(db, media, 1, 2, "ru")
	require.ErrorIs(t, err, metadata.ErrDuplicateLangConflict)

	view, err := metadata.SetDescriptionTx(db, media, 1, 2, "en", "Updated English")
	require.NoError(t, err)
	require.Equal(t, 3, view.Revision)
	require.Equal(t, string(models.MetadataSyncConflict), view.SyncStatus)
	require.Len(t, view.Conflicts, 1)

	view, err = metadata.SetTagsTx(db, media, 1, 3, []string{"tag"})
	require.NoError(t, err)
	require.Equal(t, 4, view.Revision)
	require.Equal(t, string(models.MetadataSyncConflict), view.SyncStatus)

	// Once resolved, the same language is editable again.
	require.NoError(t, db.Model(&models.MediaMetadataConflict{}).
		Where("media_id = ? AND lang = ?", media.ID, "ru").
		Update("resolved", true).Error)
	view, err = metadata.SetDescriptionTx(db, media, 1, 4, "ru", "Текст")
	require.NoError(t, err)
	require.Equal(t, 5, view.Revision)
	require.Len(t, view.Conflicts, 0)
}

func TestEditPreservesExternalChangeAndWriteFailed(t *testing.T) {
	for _, status := range []models.MetadataSyncStatus{models.MetadataSyncExternalChange, models.MetadataSyncWriteFailed} {
		t.Run(string(status), func(t *testing.T) {
			db, media := newMetadataRepositoryTest(t)
			require.NoError(t, db.Create(&models.MediaMetadata{MediaID: media.ID, Revision: 1, SyncStatus: status}).Error)
			view, err := metadata.SetDescriptionTx(db, media, 3, 1, "en", "Text")
			require.NoError(t, err)
			require.Equal(t, string(status), view.SyncStatus)
		})
	}
}

func TestEditFunctionsRollbackInsideTransaction(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	sentinel := errors.New("abort")
	err := db.Transaction(func(tx *gorm.DB) error {
		_, err := metadata.SetDescriptionTx(tx, media, 3, 0, "en", "Text")
		require.NoError(t, err)
		return sentinel
	})
	require.ErrorIs(t, err, sentinel)
	var count int64
	require.NoError(t, db.Model(&models.MediaMetadata{}).Where("media_id = ?", media.ID).Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func intPtr(v int) *int { return &v }
