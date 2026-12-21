package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type Service struct {
	db    *gorm.DB
	codec MetadataCodec
}

func NewService(db *gorm.DB, codec MetadataCodec) *Service {
	if codec == nil {
		codec = ExifToolCodec{}
	}
	return &Service{db: db, codec: codec}
}

var sourceKinds = []SourceKind{
	SourceEmbeddedXMP,
	SourceEmbeddedIPTC,
	SourceEmbeddedEXIF,
	SourceSidecarXMP,
}

func (s *Service) SyncMedia(ctx context.Context, media *models.Media) error {
	if err := validateMediaForEdit(media); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	unlock := lockMedia(media.ID)
	defer unlock()

	return s.syncMediaLocked(ctx, media)
}

// SyncMediaIfChanged skips reading metadata sources and updating the database
// when the media file and its sidecar are unchanged since the last sync.
func (s *Service) SyncMediaIfChanged(ctx context.Context, media *models.Media) error {
	if err := validateMediaForEdit(media); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	unlock := lockMedia(media.ID)
	defer unlock()

	fingerprints, err := ReadSourceFingerprints(media.Path, nil)
	if err != nil {
		return fmt.Errorf("sync metadata for media %d (%q): %w", media.ID, media.Path, err)
	}

	var existing models.MediaMetadata
	err = s.db.WithContext(ctx).Where("media_id = ?", media.ID).First(&existing).Error
	if err == nil &&
		existing.LastImportedAt != nil &&
		existing.SyncStatus != models.MetadataSyncWriteFailed &&
		existing.MediaFingerprint == fingerprints.Media &&
		existing.SidecarFingerprint == fingerprints.Sidecar {
		return nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("load metadata state for media %d: %w", media.ID, err)
	}

	return s.syncMediaLockedWithFingerprints(ctx, media, &fingerprints)
}

func (s *Service) syncMediaLocked(ctx context.Context, media *models.Media) error {
	return s.syncMediaLockedWithFingerprints(ctx, media, nil)
}

func (s *Service) syncMediaLockedWithFingerprints(ctx context.Context, media *models.Media, fingerprints *SourceFingerprints) error {
	sources, err := s.codec.ReadSources(media.Path)
	if err != nil {
		return fmt.Errorf("sync metadata for media %d (%q): %w", media.ID, media.Path, err)
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.syncMediaTx(ctx, tx, media, sources); err != nil {
			return err
		}
		if fingerprints == nil {
			return nil
		}
		if err := tx.Model(&models.MediaMetadata{}).
			Where("media_id = ?", media.ID).
			Updates(map[string]any{
				"media_fingerprint":   fingerprints.Media,
				"sidecar_fingerprint": fingerprints.Sidecar,
			}).Error; err != nil {
			return fmt.Errorf("update metadata fingerprints for media %d: %w", media.ID, err)
		}
		return nil
	})
}

func (s *Service) syncMediaTx(ctx context.Context, tx *gorm.DB, media *models.Media, sources ImportSources) error {
	var existing models.MediaMetadata
	err := tx.Where("media_id = ?", media.ID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return importInitialMetadata(tx, media, sources, time.Now().UTC())
	}
	if err != nil {
		return fmt.Errorf("load metadata state for media %d: %w", media.ID, err)
	}
	if existing.LastImportedAt == nil {
		return importInitialMetadataMergingExisting(tx, media, sources, &existing, time.Now().UTC())
	}

	return syncExistingMetadata(tx, media, sources, &existing, time.Now().UTC())
}

func importInitialMetadataMergingExisting(tx *gorm.DB, media *models.Media, sources ImportSources, meta *models.MediaMetadata, now time.Time) error {
	result := ResolveInitialImport(sources)

	canonicalChanged := false
	if !meta.TagsInitialized {
		var existingTags int64
		if err := tx.Model(&models.MediaMetadataTag{}).Where("media_id = ?", media.ID).Count(&existingTags).Error; err != nil {
			return fmt.Errorf("count metadata tags for media %d: %w", media.ID, err)
		}
		if err := tx.Where("media_id = ?", media.ID).Delete(&models.MediaMetadataTag{}).Error; err != nil {
			return fmt.Errorf("clear metadata tags for media %d: %w", media.ID, err)
		}
		if len(result.Tags) > 0 {
			rows := make([]models.MediaMetadataTag, 0, len(result.Tags))
			for i, tag := range result.Tags {
				rows = append(rows, models.MediaMetadataTag{
					MediaID:          media.ID,
					Value:            tag.Value,
					Position:         i,
					Origin:           tag.Origin,
					SourceModifiedAt: cloneTime(tag.SourceModifiedAt),
					ObservedAt:       now,
				})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return fmt.Errorf("create metadata tags for media %d: %w", media.ID, err)
			}
		}
		if existingTags > 0 || len(result.Tags) > 0 {
			canonicalChanged = true
		}
		meta.TagsInitialized = meta.TagsInitialized || result.TagsInitialized
	}

	var existingDescriptions []models.MediaMetadataDescription
	if err := tx.Where("media_id = ?", media.ID).Order("position ASC, id ASC").Find(&existingDescriptions).Error; err != nil {
		return fmt.Errorf("load metadata descriptions for media %d: %w", media.ID, err)
	}
	existingLangs := make(map[string]struct{}, len(existingDescriptions))
	nextPosition := 0
	for _, row := range existingDescriptions {
		existingLangs[row.Lang] = struct{}{}
		if row.Position >= nextPosition {
			nextPosition = row.Position + 1
		}
	}
	for _, desc := range result.Descriptions {
		if _, exists := existingLangs[desc.Lang]; exists {
			continue
		}
		row := models.MediaMetadataDescription{
			MediaID:          media.ID,
			Lang:             desc.Lang,
			Text:             desc.Text,
			Position:         nextPosition,
			Origin:           desc.Origin,
			SourceModifiedAt: cloneTime(desc.SourceModifiedAt),
			ObservedAt:       now,
		}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("create metadata description for media %d: %w", media.ID, err)
		}
		existingLangs[desc.Lang] = struct{}{}
		existingDescriptions = append(existingDescriptions, row)
		nextPosition++
		canonicalChanged = true
	}
	meta.DescriptionsInitialized = meta.DescriptionsInitialized || result.DescriptionsInitialized

	for _, kind := range sourceKinds {
		snapshot := result.Baselines[kind]
		snapshot.Source = kind
		if err := upsertSourceBaseline(tx, media.ID, kind, snapshot, now); err != nil {
			return err
		}
	}

	existingConflicts, err := loadConflicts(tx, media.ID)
	if err != nil {
		return err
	}
	existingKeys := make(map[string]struct{}, len(existingConflicts))
	for _, conflict := range existingConflicts {
		existingKeys[conflictDedupKey(conflict.Field, conflict.Lang, conflict.Reason, conflict.Candidates)] = struct{}{}
	}
	if err := persistConflicts(tx, media.ID, result.Conflicts, existingKeys, now); err != nil {
		return err
	}

	updates := map[string]any{
		"tags_initialized":         meta.TagsInitialized,
		"descriptions_initialized": meta.DescriptionsInitialized,
		"last_imported_at":         now,
		"last_checked_at":          now,
	}
	if canonicalChanged {
		updates["revision"] = meta.Revision + 1
		meta.Revision++
	}
	if err := tx.Model(meta).Updates(updates).Error; err != nil {
		return fmt.Errorf("update metadata state for media %d: %w", media.ID, err)
	}

	if len(existingDescriptions) > 0 {
		if err := refreshCompatibilityDescription(tx, media); err != nil {
			return err
		}
	}

	return syncExistingMetadata(tx, media, sources, meta, now)
}

func importInitialMetadata(tx *gorm.DB, media *models.Media, sources ImportSources, now time.Time) error {
	result := ResolveInitialImport(sources)

	status := models.MetadataSyncInSync
	for _, conflict := range result.Conflicts {
		if !conflict.Resolved {
			status = models.MetadataSyncConflict
			break
		}
	}

	meta := models.MediaMetadata{
		MediaID:                 media.ID,
		Revision:                1,
		SyncStatus:              status,
		TagsInitialized:         result.TagsInitialized,
		DescriptionsInitialized: result.DescriptionsInitialized,
		LastImportedAt:          &now,
		LastCheckedAt:           &now,
	}
	if err := tx.Create(&meta).Error; err != nil {
		return fmt.Errorf("create metadata record for media %d: %w", media.ID, err)
	}

	if len(result.Tags) > 0 {
		rows := make([]models.MediaMetadataTag, 0, len(result.Tags))
		for i, tag := range result.Tags {
			rows = append(rows, models.MediaMetadataTag{
				MediaID:          media.ID,
				Value:            tag.Value,
				Position:         i,
				Origin:           tag.Origin,
				SourceModifiedAt: cloneTime(tag.SourceModifiedAt),
				ObservedAt:       now,
			})
		}
		if err := tx.Create(&rows).Error; err != nil {
			return fmt.Errorf("create metadata tags for media %d: %w", media.ID, err)
		}
	}

	if len(result.Descriptions) > 0 {
		rows := make([]models.MediaMetadataDescription, 0, len(result.Descriptions))
		for i, desc := range result.Descriptions {
			rows = append(rows, models.MediaMetadataDescription{
				MediaID:          media.ID,
				Lang:             desc.Lang,
				Text:             desc.Text,
				Position:         i,
				Origin:           desc.Origin,
				SourceModifiedAt: cloneTime(desc.SourceModifiedAt),
				ObservedAt:       now,
			})
		}
		if err := tx.Create(&rows).Error; err != nil {
			return fmt.Errorf("create metadata descriptions for media %d: %w", media.ID, err)
		}
	}

	for _, kind := range sourceKinds {
		snapshot := result.Baselines[kind]
		snapshot.Source = kind
		if err := createSourceBaseline(tx, media.ID, snapshot, now); err != nil {
			return err
		}
	}

	existingConflicts := map[string]struct{}{}
	if err := persistConflicts(tx, media.ID, result.Conflicts, existingConflicts, now); err != nil {
		return err
	}

	if text, ok := compatibilityDescription(result.Descriptions); ok {
		if err := updateCompatibilityDescription(tx, media, text); err != nil {
			return err
		}
	}

	return nil
}

func syncExistingMetadata(tx *gorm.DB, media *models.Media, sources ImportSources, meta *models.MediaMetadata, now time.Time) error {
	tags, descriptions, err := loadCanonicalMetadata(tx, media.ID)
	if err != nil {
		return err
	}

	baselines, err := loadSourceBaselines(tx, media.ID)
	if err != nil {
		return err
	}

	conflicts, err := loadConflicts(tx, media.ID)
	if err != nil {
		return err
	}

	existingKeys := make(map[string]struct{}, len(conflicts))
	hasOpenConflicts := false
	for _, conflict := range conflicts {
		if conflict.Resolved {
			continue
		}
		if conflict.Reason != ConflictReasonExternalChange {
			hasOpenConflicts = true
		}
		existingKeys[conflictDedupKey(conflict.Field, conflict.Lang, conflict.Reason, conflict.Candidates)] = struct{}{}
	}

	result := EvaluateSync(SyncInput{
		Current:   sources,
		Baselines: baselines,
		Canonical: CanonicalMetadata{
			Tags:         tags,
			Descriptions: descriptions,
		},
		WriteFailed:      meta.SyncStatus == models.MetadataSyncWriteFailed,
		HasOpenConflicts: hasOpenConflicts,
	})

	if err := tx.Model(meta).Updates(map[string]any{
		"sync_status":     models.MetadataSyncStatus(result.Status),
		"last_checked_at": now,
	}).Error; err != nil {
		return fmt.Errorf("update metadata sync status for media %d: %w", media.ID, err)
	}

	for kind, snapshot := range result.BaselineUpdates {
		if !result.RefreshBaselines[kind] {
			continue
		}
		if err := upsertSourceBaseline(tx, media.ID, kind, snapshot, now); err != nil {
			return err
		}
	}

	if err := persistConflicts(tx, media.ID, result.Conflicts, existingKeys, now); err != nil {
		return err
	}

	return nil
}

func loadCanonicalMetadata(tx *gorm.DB, mediaID int) ([]string, []Description, error) {
	var tagRows []models.MediaMetadataTag
	if err := tx.Where("media_id = ?", mediaID).Order("position ASC").Find(&tagRows).Error; err != nil {
		return nil, nil, fmt.Errorf("load metadata tags for media %d: %w", mediaID, err)
	}
	tags := make([]string, 0, len(tagRows))
	for _, row := range tagRows {
		tags = append(tags, row.Value)
	}

	var descriptionRows []models.MediaMetadataDescription
	if err := tx.Where("media_id = ?", mediaID).Order("position ASC").Find(&descriptionRows).Error; err != nil {
		return nil, nil, fmt.Errorf("load metadata descriptions for media %d: %w", mediaID, err)
	}
	descriptions := make([]Description, 0, len(descriptionRows))
	for _, row := range descriptionRows {
		descriptions = append(descriptions, Description{Lang: row.Lang, Text: row.Text})
	}

	return tags, descriptions, nil
}

func loadSourceBaselines(tx *gorm.DB, mediaID int) (map[SourceKind]SourceSnapshot, error) {
	var rows []models.MediaMetadataSource
	if err := tx.Where("media_id = ?", mediaID).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load metadata sources for media %d: %w", mediaID, err)
	}

	baselines := make(map[SourceKind]SourceSnapshot, len(rows))
	for _, row := range rows {
		kind := SourceKind(row.Source)
		var snapshot SourceSnapshot
		if strings.TrimSpace(row.Snapshot) != "" {
			if err := json.Unmarshal([]byte(row.Snapshot), &snapshot); err != nil {
				return nil, fmt.Errorf("decode metadata baseline %q for media %d: %w", row.Source, mediaID, err)
			}
		} else {
			snapshot = SourceSnapshot{
				Source:       kind,
				Present:      row.Present,
				MetadataDate: cloneTime(row.MetadataDate),
			}
		}
		snapshot.Source = kind
		baselines[kind] = snapshot
	}
	return baselines, nil
}

func loadConflicts(tx *gorm.DB, mediaID int) ([]models.MediaMetadataConflict, error) {
	var rows []models.MediaMetadataConflict
	if err := tx.Where("media_id = ?", mediaID).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load metadata conflicts for media %d: %w", mediaID, err)
	}
	return rows, nil
}

func createSourceBaseline(tx *gorm.DB, mediaID int, snapshot SourceSnapshot, now time.Time) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("encode metadata baseline %q for media %d: %w", snapshot.Source, mediaID, err)
	}

	row := models.MediaMetadataSource{
		MediaID:      mediaID,
		Source:       models.MetadataSourceKind(snapshot.Source),
		Present:      snapshot.Present,
		Fingerprint:  snapshot.Fingerprint(),
		Snapshot:     string(data),
		MetadataDate: cloneTime(snapshot.MetadataDate),
		ObservedAt:   now,
	}
	if err := tx.Create(&row).Error; err != nil {
		return fmt.Errorf("create metadata baseline %q for media %d: %w", snapshot.Source, mediaID, err)
	}
	return nil
}

func upsertSourceBaseline(tx *gorm.DB, mediaID int, kind SourceKind, snapshot SourceSnapshot, now time.Time) error {
	snapshot.Source = kind
	data, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("encode metadata baseline %q for media %d: %w", kind, mediaID, err)
	}

	fields := map[string]any{
		"present":       snapshot.Present,
		"fingerprint":   snapshot.Fingerprint(),
		"snapshot":      string(data),
		"metadata_date": cloneTime(snapshot.MetadataDate),
		"observed_at":   now,
	}

	var row models.MediaMetadataSource
	err = tx.Where("media_id = ? AND source = ?", mediaID, string(kind)).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = models.MediaMetadataSource{
			MediaID:      mediaID,
			Source:       models.MetadataSourceKind(kind),
			Present:      snapshot.Present,
			Fingerprint:  snapshot.Fingerprint(),
			Snapshot:     string(data),
			MetadataDate: cloneTime(snapshot.MetadataDate),
			ObservedAt:   now,
		}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("create metadata baseline %q for media %d: %w", kind, mediaID, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("load metadata baseline %q for media %d: %w", kind, mediaID, err)
	}

	if err := tx.Model(&row).Updates(fields).Error; err != nil {
		return fmt.Errorf("update metadata baseline %q for media %d: %w", kind, mediaID, err)
	}
	return nil
}

func persistConflicts(tx *gorm.DB, mediaID int, conflicts []ResolvedConflict, existing map[string]struct{}, now time.Time) error {
	for _, conflict := range conflicts {
		candidatesJSON, err := marshalCandidates(conflict.Candidates)
		if err != nil {
			return fmt.Errorf("encode metadata conflict candidates for media %d: %w", mediaID, err)
		}

		key := conflictDedupKey(conflict.Field, conflict.Lang, conflict.Reason, candidatesJSON)
		if _, exists := existing[key]; exists {
			continue
		}

		row := models.MediaMetadataConflict{
			MediaID:        mediaID,
			Field:          conflict.Field,
			Lang:           conflict.Lang,
			Reason:         conflict.Reason,
			ResolutionRule: conflict.ResolutionRule,
			Candidates:     candidatesJSON,
			Resolved:       conflict.Resolved,
		}
		if conflict.Resolved {
			resolvedAt := now
			row.ResolvedAt = &resolvedAt
		}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("create metadata conflict for media %d: %w", mediaID, err)
		}
		existing[key] = struct{}{}
	}
	return nil
}

func marshalCandidates(candidates []ConflictCandidate) (string, error) {
	if candidates == nil {
		candidates = []ConflictCandidate{}
	}
	data, err := json.Marshal(candidates)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func conflictDedupKey(field, lang, reason, candidates string) string {
	return field + "\x00" + lang + "\x00" + reason + "\x00" + candidates
}

func compatibilityDescription(descriptions []ResolvedDescription) (string, bool) {
	if len(descriptions) == 0 {
		return "", false
	}
	for _, desc := range descriptions {
		if desc.Lang == LanguageDefault {
			return desc.Text, true
		}
	}
	return descriptions[0].Text, true
}

func updateCompatibilityDescription(tx *gorm.DB, media *models.Media, text string) error {
	if media.ExifID != nil {
		var exifRow models.MediaEXIF
		err := tx.First(&exifRow, *media.ExifID).Error
		if err == nil {
			if err := tx.Model(&exifRow).Update("description", text).Error; err != nil {
				return fmt.Errorf("update compatibility description for media %d: %w", media.ID, err)
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("load media EXIF record for media %d: %w", media.ID, err)
		}
	}

	exifRow := models.MediaEXIF{Description: &text}
	if err := tx.Create(&exifRow).Error; err != nil {
		return fmt.Errorf("create compatibility EXIF description for media %d: %w", media.ID, err)
	}
	if err := tx.Model(media).Update("exif_id", exifRow.ID).Error; err != nil {
		return fmt.Errorf("link compatibility EXIF description for media %d: %w", media.ID, err)
	}
	media.ExifID = &exifRow.ID
	return nil
}
