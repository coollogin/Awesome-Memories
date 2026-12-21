package metadata

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

var (
	ErrRevisionConflict        = errors.New("metadata revision conflict")
	ErrDuplicateLangConflict   = errors.New("open duplicate_lang conflict blocks metadata edit")
	ErrLanguageRequired        = errors.New("language is required")
	ErrInvalidLanguage         = errors.New("invalid language tag")
	ErrDescriptionTextRequired = errors.New("description text is required")
	ErrDescriptionNotFound     = errors.New("description not found")
)

func LoadMetadataView(tx *gorm.DB, mediaID int) (*models.MetadataView, error) {
	view := &models.MetadataView{
		MediaID:      mediaID,
		SyncStatus:   string(models.MetadataSyncNotImported),
		Tags:         []models.MetadataTag{},
		Descriptions: []models.MetadataDescription{},
		Conflicts:    []models.MetadataConflict{},
	}

	var meta models.MediaMetadata
	err := tx.Where("media_id = ?", mediaID).First(&meta).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return view, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load metadata state for media %d: %w", mediaID, err)
	}

	view.Revision = meta.Revision
	view.SyncStatus = string(meta.SyncStatus)

	var tagRows []models.MediaMetadataTag
	if err := tx.Where("media_id = ?", mediaID).Order("position ASC, id ASC").Find(&tagRows).Error; err != nil {
		return nil, fmt.Errorf("load metadata tags for media %d: %w", mediaID, err)
	}
	for _, row := range tagRows {
		view.Tags = append(view.Tags, models.MetadataTag{
			Value:      row.Value,
			Origin:     row.Origin,
			ObservedAt: row.ObservedAt,
		})
	}

	var descRows []models.MediaMetadataDescription
	if err := tx.Where("media_id = ?", mediaID).Order("position ASC, id ASC").Find(&descRows).Error; err != nil {
		return nil, fmt.Errorf("load metadata descriptions for media %d: %w", mediaID, err)
	}
	for _, row := range descRows {
		view.Descriptions = append(view.Descriptions, models.MetadataDescription{
			Lang:       row.Lang,
			Text:       row.Text,
			Origin:     row.Origin,
			IsDefault:  row.Lang == LanguageDefault,
			ObservedAt: row.ObservedAt,
		})
	}

	var conflictRows []models.MediaMetadataConflict
	if err := tx.Where("media_id = ? AND resolved = ?", mediaID, false).Order("id ASC").Find(&conflictRows).Error; err != nil {
		return nil, fmt.Errorf("load metadata conflicts for media %d: %w", mediaID, err)
	}
	for _, row := range conflictRows {
		view.Conflicts = append(view.Conflicts, models.MetadataConflict{
			Field:  row.Field,
			Lang:   row.Lang,
			Reason: row.Reason,
		})
	}

	return view, nil
}

func loadEditableMetadata(tx *gorm.DB, mediaID int) (*models.MediaMetadata, bool, error) {
	var meta models.MediaMetadata
	err := tx.Where("media_id = ?", mediaID).First(&meta).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.MediaMetadata{
			MediaID:    mediaID,
			Revision:   0,
			SyncStatus: models.MetadataSyncNotImported,
		}, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("load metadata state for media %d: %w", mediaID, err)
	}
	return &meta, false, nil
}

func checkEditRevision(meta *models.MediaMetadata, expectedRevision int) error {
	if meta.Revision != expectedRevision {
		return ErrRevisionConflict
	}
	return nil
}

func nextEditSyncStatus(current models.MetadataSyncStatus) models.MetadataSyncStatus {
	switch current {
	case models.MetadataSyncWriteFailed, models.MetadataSyncConflict, models.MetadataSyncExternalChange:
		return current
	default:
		return models.MetadataSyncDBAhead
	}
}

func persistMetadataState(tx *gorm.DB, meta *models.MediaMetadata, isNew bool, tagsInitialized, descriptionsInitialized bool) error {
	status := nextEditSyncStatus(meta.SyncStatus)
	if isNew {
		meta.Revision = 1
		meta.SyncStatus = status
		meta.TagsInitialized = tagsInitialized
		meta.DescriptionsInitialized = descriptionsInitialized
		if err := tx.Create(meta).Error; err != nil {
			return fmt.Errorf("create metadata state for media %d: %w", meta.MediaID, err)
		}
		return nil
	}

	nextRevision := meta.Revision + 1
	result := tx.Model(&models.MediaMetadata{}).
		Where("media_id = ? AND revision = ?", meta.MediaID, meta.Revision).
		Updates(map[string]any{
			"revision":                 nextRevision,
			"sync_status":              status,
			"tags_initialized":         tagsInitialized,
			"descriptions_initialized": descriptionsInitialized,
		})
	if result.Error != nil {
		return fmt.Errorf("update metadata state for media %d: %w", meta.MediaID, result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrRevisionConflict
	}
	return nil
}

func validateMediaForEdit(media *models.Media) error {
	if media == nil {
		return errors.New("sync metadata: media is nil")
	}
	if media.ID == 0 {
		return errors.New("sync metadata: media ID is zero")
	}
	return nil
}

func normalizeUserLanguage(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrLanguageRequired
	}
	canonical, diagnostic := canonicalLanguage(trimmed)
	if diagnostic != "" {
		return "", fmt.Errorf("%w: %q", ErrInvalidLanguage, raw)
	}
	return canonical, nil
}

func hasOpenDuplicateLang(tx *gorm.DB, mediaID int, lang string) (bool, error) {
	var count int64
	err := tx.Model(&models.MediaMetadataConflict{}).
		Where("media_id = ? AND field = ? AND lang = ? AND reason = ? AND resolved = ?",
			mediaID, ConflictFieldDescription, lang, ConflictReasonDuplicateLang, false).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("check duplicate language conflict for media %d: %w", mediaID, err)
	}
	return count > 0, nil
}

func normalizeUserTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	result := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	return result
}

func SetTagsTx(tx *gorm.DB, media *models.Media, actorUserID, expectedRevision int, tags []string) (*models.MetadataView, error) {
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
	}

	meta, isNew, err := loadEditableMetadata(tx, media.ID)
	if err != nil {
		return nil, err
	}
	if err := checkEditRevision(meta, expectedRevision); err != nil {
		return nil, err
	}

	normalized := normalizeUserTags(tags)
	if err := persistMetadataState(tx, meta, isNew, true, meta.DescriptionsInitialized); err != nil {
		return nil, err
	}

	var oldRows []models.MediaMetadataTag
	if err := tx.Where("media_id = ?", media.ID).Find(&oldRows).Error; err != nil {
		return nil, fmt.Errorf("load metadata tags for media %d: %w", media.ID, err)
	}
	oldByValue := make(map[string]models.MediaMetadataTag, len(oldRows))
	for _, row := range oldRows {
		if _, exists := oldByValue[row.Value]; !exists {
			oldByValue[row.Value] = row
		}
	}
	if err := tx.Where("media_id = ?", media.ID).Delete(&models.MediaMetadataTag{}).Error; err != nil {
		return nil, fmt.Errorf("delete metadata tags for media %d: %w", media.ID, err)
	}

	now := time.Now().UTC()
	for position, value := range normalized {
		row := models.MediaMetadataTag{
			MediaID:    media.ID,
			Value:      value,
			Position:   position,
			Origin:     OriginUserEdit,
			ObservedAt: now,
		}
		actorID := actorUserID
		row.UpdatedByUserID = &actorID
		if old, exists := oldByValue[value]; exists {
			row.Origin = old.Origin
			row.ObservedAt = old.ObservedAt
			if old.SourceModifiedAt != nil {
				v := *old.SourceModifiedAt
				row.SourceModifiedAt = &v
			}
			if old.UpdatedByUserID != nil {
				v := *old.UpdatedByUserID
				row.UpdatedByUserID = &v
			}
		}
		if err := tx.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("create metadata tag for media %d: %w", media.ID, err)
		}
	}

	return LoadMetadataView(tx, media.ID)
}

func SetDescriptionTx(tx *gorm.DB, media *models.Media, actorUserID, expectedRevision int, rawLang, text string) (*models.MetadataView, error) {
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
	}
	lang, err := normalizeUserLanguage(rawLang)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, ErrDescriptionTextRequired
	}

	meta, isNew, err := loadEditableMetadata(tx, media.ID)
	if err != nil {
		return nil, err
	}
	if err := checkEditRevision(meta, expectedRevision); err != nil {
		return nil, err
	}
	blocked, err := hasOpenDuplicateLang(tx, media.ID, lang)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrDuplicateLangConflict
	}

	var existing models.MediaMetadataDescription
	findErr := tx.Where("media_id = ? AND lang = ?", media.ID, lang).First(&existing).Error
	found := findErr == nil
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("load metadata description for media %d: %w", media.ID, findErr)
	}

	if err := persistMetadataState(tx, meta, isNew, meta.TagsInitialized, true); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	actorID := actorUserID
	if found {
		if err := tx.Model(&models.MediaMetadataDescription{}).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"text":               text,
				"origin":             OriginUserEdit,
				"source_modified_at": nil,
				"observed_at":        now,
				"updated_by_user_id": &actorID,
			}).Error; err != nil {
			return nil, fmt.Errorf("update metadata description for media %d: %w", media.ID, err)
		}
	} else {
		position, err := nextDescriptionPosition(tx, media.ID)
		if err != nil {
			return nil, err
		}
		row := models.MediaMetadataDescription{
			MediaID:         media.ID,
			Lang:            lang,
			Text:            text,
			Position:        position,
			Origin:          OriginUserEdit,
			ObservedAt:      now,
			UpdatedByUserID: &actorID,
		}
		if err := tx.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("create metadata description for media %d: %w", media.ID, err)
		}
	}

	if err := refreshCompatibilityDescription(tx, media); err != nil {
		return nil, err
	}
	return LoadMetadataView(tx, media.ID)
}

func DeleteDescriptionTx(tx *gorm.DB, media *models.Media, actorUserID, expectedRevision int, rawLang string) (*models.MetadataView, error) {
	_ = actorUserID
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
	}
	lang, err := normalizeUserLanguage(rawLang)
	if err != nil {
		return nil, err
	}

	meta, isNew, err := loadEditableMetadata(tx, media.ID)
	if err != nil {
		return nil, err
	}
	if err := checkEditRevision(meta, expectedRevision); err != nil {
		return nil, err
	}
	blocked, err := hasOpenDuplicateLang(tx, media.ID, lang)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrDuplicateLangConflict
	}

	var existing models.MediaMetadataDescription
	findErr := tx.Where("media_id = ? AND lang = ?", media.ID, lang).First(&existing).Error
	if errors.Is(findErr, gorm.ErrRecordNotFound) {
		return nil, ErrDescriptionNotFound
	}
	if findErr != nil {
		return nil, fmt.Errorf("load metadata description for media %d: %w", media.ID, findErr)
	}

	if err := persistMetadataState(tx, meta, isNew, meta.TagsInitialized, true); err != nil {
		return nil, err
	}
	if err := tx.Delete(&models.MediaMetadataDescription{}, existing.ID).Error; err != nil {
		return nil, fmt.Errorf("delete metadata description for media %d: %w", media.ID, err)
	}
	if err := refreshCompatibilityDescription(tx, media); err != nil {
		return nil, err
	}
	return LoadMetadataView(tx, media.ID)
}

func SetDefaultDescriptionTx(tx *gorm.DB, media *models.Media, actorUserID, expectedRevision int, rawLang string) (*models.MetadataView, error) {
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
	}
	sourceLang, err := normalizeUserLanguage(rawLang)
	if err != nil {
		return nil, err
	}

	meta, isNew, err := loadEditableMetadata(tx, media.ID)
	if err != nil {
		return nil, err
	}
	if err := checkEditRevision(meta, expectedRevision); err != nil {
		return nil, err
	}

	var source models.MediaMetadataDescription
	findErr := tx.Where("media_id = ? AND lang = ?", media.ID, sourceLang).First(&source).Error
	if errors.Is(findErr, gorm.ErrRecordNotFound) {
		return nil, ErrDescriptionNotFound
	}
	if findErr != nil {
		return nil, fmt.Errorf("load metadata description for media %d: %w", media.ID, findErr)
	}

	blocked, err := hasOpenDuplicateLang(tx, media.ID, LanguageDefault)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrDuplicateLangConflict
	}
	if sourceLang != LanguageDefault {
		blocked, err = hasOpenDuplicateLang(tx, media.ID, sourceLang)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, ErrDuplicateLangConflict
		}
	}

	if err := persistMetadataState(tx, meta, isNew, meta.TagsInitialized, true); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	actorID := actorUserID
	var existingDefault models.MediaMetadataDescription
	defaultErr := tx.Where("media_id = ? AND lang = ?", media.ID, LanguageDefault).First(&existingDefault).Error
	switch {
	case defaultErr == nil:
		if err := tx.Model(&models.MediaMetadataDescription{}).
			Where("id = ?", existingDefault.ID).
			Updates(map[string]any{
				"text":               source.Text,
				"origin":             OriginUserEdit,
				"source_modified_at": nil,
				"observed_at":        now,
				"updated_by_user_id": &actorID,
			}).Error; err != nil {
			return nil, fmt.Errorf("update default metadata description for media %d: %w", media.ID, err)
		}
	case errors.Is(defaultErr, gorm.ErrRecordNotFound):
		position, err := nextDescriptionPosition(tx, media.ID)
		if err != nil {
			return nil, err
		}
		row := models.MediaMetadataDescription{
			MediaID:         media.ID,
			Lang:            LanguageDefault,
			Text:            source.Text,
			Position:        position,
			Origin:          OriginUserEdit,
			ObservedAt:      now,
			UpdatedByUserID: &actorID,
		}
		if err := tx.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("create default metadata description for media %d: %w", media.ID, err)
		}
	default:
		return nil, fmt.Errorf("load default metadata description for media %d: %w", media.ID, defaultErr)
	}

	if err := refreshCompatibilityDescription(tx, media); err != nil {
		return nil, err
	}
	return LoadMetadataView(tx, media.ID)
}

func nextDescriptionPosition(tx *gorm.DB, mediaID int) (int, error) {
	var maxPosition int
	if err := tx.Model(&models.MediaMetadataDescription{}).
		Where("media_id = ?", mediaID).
		Select("COALESCE(MAX(position), -1)").
		Scan(&maxPosition).Error; err != nil {
		return 0, fmt.Errorf("load metadata description position for media %d: %w", mediaID, err)
	}
	return maxPosition + 1, nil
}

func refreshCompatibilityDescription(tx *gorm.DB, media *models.Media) error {
	var rows []models.MediaMetadataDescription
	if err := tx.Where("media_id = ?", media.ID).Order("position ASC, id ASC").Find(&rows).Error; err != nil {
		return fmt.Errorf("load metadata descriptions for compatibility for media %d: %w", media.ID, err)
	}
	if len(rows) == 0 {
		return clearCompatibilityDescription(tx, media)
	}
	text := rows[0].Text
	for _, row := range rows {
		if row.Lang == LanguageDefault {
			text = row.Text
			break
		}
	}
	return updateCompatibilityDescription(tx, media, text)
}

func clearCompatibilityDescription(tx *gorm.DB, media *models.Media) error {
	if media.ExifID == nil {
		return nil
	}
	if err := tx.Model(&models.MediaEXIF{}).
		Where("id = ?", *media.ExifID).
		Update("description", nil).Error; err != nil {
		return fmt.Errorf("clear compatibility description for media %d: %w", media.ID, err)
	}
	return nil
}
