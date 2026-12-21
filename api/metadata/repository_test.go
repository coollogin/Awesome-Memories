package metadata_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type stubMetadataCodec struct {
	sources metadata.ImportSources
	err     error
	reads   int
}

func (c *stubMetadataCodec) ReadSources(mediaPath string) (metadata.ImportSources, error) {
	c.reads++
	if c.err != nil {
		return metadata.ImportSources{}, c.err
	}
	return c.sources, nil
}

func newMetadataRepositoryTest(t *testing.T) (*gorm.DB, *models.Media) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "metadata.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, database.MigrateDatabase(db))

	album := models.Album{Title: "metadata test", Path: t.TempDir()}
	require.NoError(t, db.Create(&album).Error)

	media := models.Media{
		Title:    "photo.jpg",
		Path:     filepath.Join(album.Path, "photo.jpg"),
		AlbumID:  album.ID,
		DateShot: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC),
		Type:     models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)

	return db, &media
}

func stringPointer(value string) *string {
	return &value
}

func loadMetadataState(t *testing.T, db *gorm.DB, mediaID int) models.MediaMetadata {
	t.Helper()
	var meta models.MediaMetadata
	require.NoError(t, db.Where("media_id = ?", mediaID).First(&meta).Error)
	return meta
}

func loadMetadataTags(t *testing.T, db *gorm.DB, mediaID int) []models.MediaMetadataTag {
	t.Helper()
	var rows []models.MediaMetadataTag
	require.NoError(t, db.Where("media_id = ?", mediaID).Order("position ASC").Find(&rows).Error)
	return rows
}

func loadMetadataDescriptions(t *testing.T, db *gorm.DB, mediaID int) []models.MediaMetadataDescription {
	t.Helper()
	var rows []models.MediaMetadataDescription
	require.NoError(t, db.Where("media_id = ?", mediaID).Order("position ASC").Find(&rows).Error)
	return rows
}

func loadMetadataSources(t *testing.T, db *gorm.DB, mediaID int) map[metadata.SourceKind]models.MediaMetadataSource {
	t.Helper()
	var rows []models.MediaMetadataSource
	require.NoError(t, db.Where("media_id = ?", mediaID).Find(&rows).Error)
	result := make(map[metadata.SourceKind]models.MediaMetadataSource, len(rows))
	for _, row := range rows {
		result[metadata.SourceKind(row.Source)] = row
	}
	return result
}

func loadMetadataConflicts(t *testing.T, db *gorm.DB, mediaID int) []models.MediaMetadataConflict {
	t.Helper()
	var rows []models.MediaMetadataConflict
	require.NoError(t, db.Where("media_id = ?", mediaID).Order("id ASC").Find(&rows).Error)
	return rows
}

func decodeSourceSnapshot(t *testing.T, row models.MediaMetadataSource) metadata.SourceSnapshot {
	t.Helper()
	var snapshot metadata.SourceSnapshot
	require.NoError(t, json.Unmarshal([]byte(row.Snapshot), &snapshot))
	return snapshot
}

func TestServiceSyncMediaInitialImportPersistsStateAndCompatibility(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	exifRow := models.MediaEXIF{
		Description: stringPointer("Legacy EXIF description"),
		Camera:      stringPointer("Test Camera"),
	}
	require.NoError(t, db.Create(&exifRow).Error)
	require.NoError(t, db.Model(media).Update("exif_id", exifRow.ID).Error)
	media.ExifID = &exifRow.ID

	date := mustTime(t, "2026-12-16T09:00:00Z")
	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"alpha", "beta"},
		[]metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default text"},
			{Lang: "ru", Text: "Русский текст"},
		},
		date,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncInSync, meta.SyncStatus)
	require.Equal(t, 1, meta.Revision)
	require.True(t, meta.TagsInitialized)
	require.True(t, meta.DescriptionsInitialized)
	require.NotNil(t, meta.LastImportedAt)
	require.NotNil(t, meta.LastCheckedAt)
	require.Nil(t, meta.LastWrittenAt)

	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Value)
	require.Equal(t, "beta", tags[1].Value)
	require.Equal(t, metadata.OriginEmbeddedXMP, tags[0].Origin)
	require.NotNil(t, tags[0].SourceModifiedAt)
	require.True(t, tags[0].SourceModifiedAt.Equal(*date))
	require.False(t, tags[0].ObservedAt.IsZero())

	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 2)
	require.Equal(t, metadata.LanguageDefault, descriptions[0].Lang)
	require.Equal(t, "Default text", descriptions[0].Text)
	require.Equal(t, "ru", descriptions[1].Lang)
	require.Equal(t, "Русский текст", descriptions[1].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, descriptions[0].Origin)
	require.NotNil(t, descriptions[0].SourceModifiedAt)
	require.True(t, descriptions[0].SourceModifiedAt.Equal(*date))

	sources := loadMetadataSources(t, db, media.ID)
	require.Len(t, sources, 4)
	embeddedRow := sources[metadata.SourceEmbeddedXMP]
	require.True(t, embeddedRow.Present)
	require.Equal(t, embedded.Snapshot().Fingerprint(), embeddedRow.Fingerprint)
	require.NotNil(t, embeddedRow.MetadataDate)
	require.True(t, embeddedRow.MetadataDate.Equal(*date))
	embeddedSnapshot := decodeSourceSnapshot(t, embeddedRow)
	require.Equal(t, metadata.SourceEmbeddedXMP, embeddedSnapshot.Source)
	require.Equal(t, []string{"alpha", "beta"}, embeddedSnapshot.Tags)
	require.Equal(t, []metadata.Description{
		{Lang: metadata.LanguageDefault, Text: "Default text"},
		{Lang: "ru", Text: "Русский текст"},
	}, embeddedSnapshot.Descriptions)
	require.NotNil(t, embeddedSnapshot.MetadataDate)
	require.True(t, embeddedSnapshot.MetadataDate.Equal(*date))

	for _, kind := range []metadata.SourceKind{
		metadata.SourceEmbeddedIPTC,
		metadata.SourceEmbeddedEXIF,
		metadata.SourceSidecarXMP,
	} {
		row, ok := sources[kind]
		require.True(t, ok, "missing source %s", kind)
		require.False(t, row.Present)
		require.NotEmpty(t, row.Fingerprint)
		require.NotEmpty(t, row.Snapshot)
		snapshot := decodeSourceSnapshot(t, row)
		require.Equal(t, kind, snapshot.Source)
		require.False(t, snapshot.Present)
	}

	require.Empty(t, loadMetadataConflicts(t, db, media.ID))

	var updatedExif models.MediaEXIF
	require.NoError(t, db.First(&updatedExif, exifRow.ID).Error)
	require.NotNil(t, updatedExif.Description)
	require.Equal(t, "Default text", *updatedExif.Description)
	require.NotNil(t, updatedExif.Camera)
	require.Equal(t, "Test Camera", *updatedExif.Camera)
}

func TestServiceSyncMediaInitialCompatibilityUsesFirstDescriptionWithoutDefault(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		nil,
		[]metadata.Description{
			{Lang: "ru", Text: "Русский текст"},
			{Lang: "en", Text: "English text"},
		},
		nil,
	)
	service := metadata.NewService(db, &stubMetadataCodec{
		sources: metadata.ImportSources{EmbeddedXMP: embedded},
	})

	require.NoError(t, service.SyncMedia(context.Background(), media))

	require.NotNil(t, media.ExifID)
	var refreshedMedia models.Media
	require.NoError(t, db.First(&refreshedMedia, media.ID).Error)
	require.NotNil(t, refreshedMedia.ExifID)
	var exifRow models.MediaEXIF
	require.NoError(t, db.First(&exifRow, *refreshedMedia.ExifID).Error)
	require.NotNil(t, exifRow.Description)
	require.Equal(t, "Русский текст", *exifRow.Description)
}

func TestServiceSyncMediaInitialConflictPersistsRows(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	exifRow := models.MediaEXIF{Description: stringPointer("Existing EXIF description")}
	require.NoError(t, db.Create(&exifRow).Error)
	require.NoError(t, db.Model(media).Update("exif_id", exifRow.ID).Error)
	media.ExifID = &exifRow.ID

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"embedded-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Embedded text"}},
		nil,
	)
	sidecar := xmpSource(metadata.SourceSidecarXMP, true,
		[]string{"sidecar-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Sidecar text"}},
		nil,
	)
	service := metadata.NewService(db, &stubMetadataCodec{
		sources: metadata.ImportSources{EmbeddedXMP: embedded, SidecarXMP: sidecar},
	})

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncConflict, meta.SyncStatus)
	require.True(t, meta.TagsInitialized)
	require.True(t, meta.DescriptionsInitialized)
	require.Empty(t, loadMetadataTags(t, db, media.ID))
	require.Empty(t, loadMetadataDescriptions(t, db, media.ID))

	conflicts := loadMetadataConflicts(t, db, media.ID)
	require.Len(t, conflicts, 2)
	for _, conflict := range conflicts {
		require.Equal(t, metadata.ConflictReasonDifferingValues, conflict.Reason)
		require.False(t, conflict.Resolved)
		var candidates []metadata.ConflictCandidate
		require.NoError(t, json.Unmarshal([]byte(conflict.Candidates), &candidates))
		require.Len(t, candidates, 2)
	}
	require.Equal(t, metadata.ConflictFieldTags, conflicts[0].Field)
	require.Equal(t, metadata.ConflictFieldDescription, conflicts[1].Field)
	require.Equal(t, metadata.LanguageDefault, conflicts[1].Lang)

	var preservedExif models.MediaEXIF
	require.NoError(t, db.First(&preservedExif, exifRow.ID).Error)
	require.NotNil(t, preservedExif.Description)
	require.Equal(t, "Existing EXIF description", *preservedExif.Description)
}

func TestServiceSyncMediaInitialResolvedConflictIsPersistedResolved(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"old-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old text"}},
		mustTime(t, "2026-12-16T09:00:00Z"),
	)
	sidecar := xmpSource(metadata.SourceSidecarXMP, true,
		[]string{"new-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New text"}},
		mustTime(t, "2026-12-16T10:00:00Z"),
	)
	service := metadata.NewService(db, &stubMetadataCodec{
		sources: metadata.ImportSources{EmbeddedXMP: embedded, SidecarXMP: sidecar},
	})

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncInSync, meta.SyncStatus)

	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "new-tag", tags[0].Value)
	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 1)
	require.Equal(t, "New text", descriptions[0].Text)

	conflicts := loadMetadataConflicts(t, db, media.ID)
	require.Len(t, conflicts, 2)
	for _, conflict := range conflicts {
		require.True(t, conflict.Resolved)
		require.Equal(t, metadata.ResolutionRuleMetadataDateNewer, conflict.ResolutionRule)
		require.NotNil(t, conflict.ResolvedAt)
	}
}

func TestServiceSyncMediaRescanExternalChangePreservesCanonicalAndDeduplicates(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	baseDate := mustTime(t, "2026-12-16T09:00:00Z")
	currentDate := mustTime(t, "2026-12-16T10:00:00Z")
	baselineSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"old"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
		baseDate,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: baselineSource}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	initialMeta := loadMetadataState(t, db, media.ID)
	initialSources := loadMetadataSources(t, db, media.ID)
	initialBaseline := initialSources[metadata.SourceEmbeddedXMP]

	codec.sources = metadata.ImportSources{
		EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"new"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}},
			currentDate,
		),
	}
	require.NoError(t, service.SyncMedia(context.Background(), media))

	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "old", tags[0].Value)
	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 1)
	require.Equal(t, "Old", descriptions[0].Text)

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncExternalChange, meta.SyncStatus)
	require.NotNil(t, meta.LastImportedAt)
	require.True(t, meta.LastImportedAt.Equal(*initialMeta.LastImportedAt))
	require.NotNil(t, meta.LastCheckedAt)
	require.Nil(t, meta.LastWrittenAt)

	sources := loadMetadataSources(t, db, media.ID)
	baselineAfter := sources[metadata.SourceEmbeddedXMP]
	require.Equal(t, initialBaseline.Fingerprint, baselineAfter.Fingerprint)
	require.Equal(t, initialBaseline.Snapshot, baselineAfter.Snapshot)
	require.NotNil(t, baselineAfter.MetadataDate)
	require.True(t, baselineAfter.MetadataDate.Equal(*baseDate))

	conflicts := loadMetadataConflicts(t, db, media.ID)
	require.Len(t, conflicts, 2)
	byField := map[string]models.MediaMetadataConflict{}
	for _, conflict := range conflicts {
		require.Equal(t, metadata.ConflictReasonExternalChange, conflict.Reason)
		require.False(t, conflict.Resolved)
		byField[conflict.Field] = conflict
	}
	var tagCandidates []metadata.ConflictCandidate
	require.NoError(t, json.Unmarshal([]byte(byField[metadata.ConflictFieldTags].Candidates), &tagCandidates))
	require.Len(t, tagCandidates, 1)
	require.Equal(t, metadata.SourceEmbeddedXMP, tagCandidates[0].Source)
	require.Equal(t, []string{"new"}, tagCandidates[0].Tags)
	require.NotNil(t, tagCandidates[0].MetadataDate)
	require.True(t, tagCandidates[0].MetadataDate.Equal(*currentDate))

	var descriptionCandidates []metadata.ConflictCandidate
	require.NoError(t, json.Unmarshal([]byte(byField[metadata.ConflictFieldDescription].Candidates), &descriptionCandidates))
	require.Len(t, descriptionCandidates, 1)
	require.Equal(t, "New", descriptionCandidates[0].Text)
	require.Equal(t, metadata.LanguageDefault, descriptionCandidates[0].Lang)

	require.NoError(t, service.SyncMedia(context.Background(), media))
	require.Equal(t, models.MetadataSyncExternalChange, loadMetadataState(t, db, media.ID).SyncStatus)
	require.Len(t, loadMetadataConflicts(t, db, media.ID), 2)
	require.Equal(t, []string{"old"}, []string{loadMetadataTags(t, db, media.ID)[0].Value})
	require.Equal(t, "Old", loadMetadataDescriptions(t, db, media.ID)[0].Text)
}

func TestServiceSyncMediaRescanDBAheadPreservesCanonical(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"source"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Source"}},
		nil,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	initialSources := loadMetadataSources(t, db, media.ID)
	require.NoError(t, db.Model(&models.MediaMetadataTag{}).
		Where("media_id = ?", media.ID).
		Update("value", "user-edited").Error)

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncDBAhead, meta.SyncStatus)
	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "user-edited", tags[0].Value)
	baselineAfter := loadMetadataSources(t, db, media.ID)[metadata.SourceEmbeddedXMP]
	require.Equal(t, initialSources[metadata.SourceEmbeddedXMP].Fingerprint, baselineAfter.Fingerprint)
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))
}

func TestServiceSyncMediaRescanBothChangedConflict(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"baseline"},
		nil,
		nil,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	require.NoError(t, db.Model(&models.MediaMetadataTag{}).
		Where("media_id = ?", media.ID).
		Update("value", "canonical").Error)
	codec.sources = metadata.ImportSources{
		EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"external"},
			nil,
			nil,
		),
	}

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncConflict, meta.SyncStatus)
	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "canonical", tags[0].Value)

	conflicts := loadMetadataConflicts(t, db, media.ID)
	require.Len(t, conflicts, 1)
	require.Equal(t, metadata.ConflictReasonBothChanged, conflicts[0].Reason)
	require.False(t, conflicts[0].Resolved)
	var candidates []metadata.ConflictCandidate
	require.NoError(t, json.Unmarshal([]byte(conflicts[0].Candidates), &candidates))
	require.Len(t, candidates, 2)
	require.Equal(t, []string{"external"}, candidates[0].Tags)
	require.True(t, candidates[1].Canonical)
	require.Equal(t, []string{"canonical"}, candidates[1].Tags)
}

func TestServiceSyncMediaRescanSidecarRemovalBlocksFallback(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	sidecar := xmpSource(metadata.SourceSidecarXMP, true,
		[]string{"side-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Side desc"}},
		mustTime(t, "2026-12-16T09:00:00Z"),
	)
	iptc := iptcTagsSource("iptc-fallback")
	exif := exifDescriptionSource("EXIF fallback")
	codec := &stubMetadataCodec{sources: metadata.ImportSources{
		SidecarXMP:   sidecar,
		EmbeddedIPTC: iptc,
		EmbeddedEXIF: exif,
	}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	codec.sources = metadata.ImportSources{
		EmbeddedIPTC: iptc,
		EmbeddedEXIF: exif,
	}
	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncExternalChange, meta.SyncStatus)
	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "side-tag", tags[0].Value)
	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 1)
	require.Equal(t, "Side desc", descriptions[0].Text)

	conflicts := loadMetadataConflicts(t, db, media.ID)
	require.Len(t, conflicts, 2)
	for _, conflict := range conflicts {
		require.Equal(t, metadata.ConflictReasonExternalChange, conflict.Reason)
		require.False(t, conflict.Resolved)
	}
}

func TestServiceSyncMediaRescanConvergenceRefreshesBaseline(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	baseDate := mustTime(t, "2026-12-16T09:00:00Z")
	currentDate := mustTime(t, "2026-12-16T10:00:00Z")
	baselineSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"old"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
		baseDate,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: baselineSource}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	require.NoError(t, db.Model(&models.MediaMetadataTag{}).
		Where("media_id = ?", media.ID).
		Update("value", "new").Error)
	require.NoError(t, db.Model(&models.MediaMetadataDescription{}).
		Where("media_id = ? AND lang = ?", media.ID, metadata.LanguageDefault).
		Update("text", "New").Error)

	currentSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"new"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}},
		currentDate,
	)
	codec.sources = metadata.ImportSources{EmbeddedXMP: currentSource}
	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncInSync, meta.SyncStatus)
	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "new", tags[0].Value)

	baselineRow := loadMetadataSources(t, db, media.ID)[metadata.SourceEmbeddedXMP]
	require.Equal(t, currentSource.Snapshot().Fingerprint(), baselineRow.Fingerprint)
	require.NotNil(t, baselineRow.MetadataDate)
	require.True(t, baselineRow.MetadataDate.Equal(*currentDate))
	snapshot := decodeSourceSnapshot(t, baselineRow)
	require.Equal(t, []string{"new"}, snapshot.Tags)
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}}, snapshot.Descriptions)
	require.NotNil(t, snapshot.MetadataDate)
	require.True(t, snapshot.MetadataDate.Equal(*currentDate))
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))
}

func TestServiceSyncMediaAfterPreImportTagEditImportsUntouchedMetadata(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	_, err := metadata.SetTagsTx(db, media, 7, 0, []string{"user-tag"})
	require.NoError(t, err)

	date := mustTime(t, "2026-12-16T09:00:00Z")
	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"alpha", "beta"},
		[]metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default text"},
			{Lang: "ru", Text: "Русский текст"},
		},
		date,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncDBAhead, meta.SyncStatus)
	require.NotNil(t, meta.LastImportedAt)
	require.NotNil(t, meta.LastCheckedAt)
	require.True(t, meta.TagsInitialized)
	require.True(t, meta.DescriptionsInitialized)
	require.Equal(t, 2, meta.Revision)

	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "user-tag", tags[0].Value)
	require.Equal(t, metadata.OriginUserEdit, tags[0].Origin)

	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 2)
	require.Equal(t, metadata.LanguageDefault, descriptions[0].Lang)
	require.Equal(t, "Default text", descriptions[0].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, descriptions[0].Origin)
	require.Equal(t, "ru", descriptions[1].Lang)
	require.Equal(t, "Русский текст", descriptions[1].Text)
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))

	sources := loadMetadataSources(t, db, media.ID)
	require.Len(t, sources, 4)
	require.Equal(t, embedded.Snapshot().Fingerprint(), sources[metadata.SourceEmbeddedXMP].Fingerprint)

	require.NotNil(t, media.ExifID)
	var exif models.MediaEXIF
	require.NoError(t, db.First(&exif, *media.ExifID).Error)
	require.NotNil(t, exif.Description)
	require.Equal(t, "Default text", *exif.Description)

	require.NoError(t, service.SyncMedia(context.Background(), media))
	meta = loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncDBAhead, meta.SyncStatus)
	require.Equal(t, 2, meta.Revision)
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))
	tags = loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 1)
	require.Equal(t, "user-tag", tags[0].Value)
	require.Len(t, loadMetadataDescriptions(t, db, media.ID), 2)
}

func TestServiceSyncMediaAfterPreImportDescriptionEditPreservesEditAndImportsOtherFields(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	_, err := metadata.SetDescriptionTx(db, media, 5, 0, "ru", "Мой русский")
	require.NoError(t, err)

	date := mustTime(t, "2026-12-16T09:00:00Z")
	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"alpha", "beta"},
		[]metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default text"},
			{Lang: "ru", Text: "Файл русский"},
			{Lang: "en", Text: "English text"},
		},
		date,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)

	require.NoError(t, service.SyncMedia(context.Background(), media))

	meta := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncDBAhead, meta.SyncStatus)
	require.NotNil(t, meta.LastImportedAt)
	require.True(t, meta.TagsInitialized)
	require.True(t, meta.DescriptionsInitialized)

	tags := loadMetadataTags(t, db, media.ID)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Value)
	require.Equal(t, "beta", tags[1].Value)
	require.Equal(t, metadata.OriginEmbeddedXMP, tags[0].Origin)

	descriptions := loadMetadataDescriptions(t, db, media.ID)
	require.Len(t, descriptions, 3)
	byLang := make(map[string]models.MediaMetadataDescription, len(descriptions))
	for _, row := range descriptions {
		byLang[row.Lang] = row
	}
	require.Equal(t, "Default text", byLang[metadata.LanguageDefault].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, byLang[metadata.LanguageDefault].Origin)
	require.Equal(t, "Мой русский", byLang["ru"].Text)
	require.Equal(t, metadata.OriginUserEdit, byLang["ru"].Origin)
	require.Equal(t, "English text", byLang["en"].Text)
	require.Equal(t, metadata.OriginEmbeddedXMP, byLang["en"].Origin)
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))

	require.NotNil(t, media.ExifID)
	var exif models.MediaEXIF
	require.NoError(t, db.First(&exif, *media.ExifID).Error)
	require.NotNil(t, exif.Description)
	require.Equal(t, "Default text", *exif.Description)

	require.NoError(t, service.SyncMedia(context.Background(), media))
	require.Empty(t, loadMetadataConflicts(t, db, media.ID))
	require.Len(t, loadMetadataDescriptions(t, db, media.ID), 3)
	require.Equal(t, models.MetadataSyncDBAhead, loadMetadataState(t, db, media.ID).SyncStatus)
}

func TestServiceSyncMediaIfChangedSkipsUnchangedSources(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)
	require.NoError(t, os.WriteFile(media.Path, []byte("photo bytes"), 0o600))

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Text"}},
		nil,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)

	require.NoError(t, service.SyncMediaIfChanged(context.Background(), media))
	require.Equal(t, 1, codec.reads)
	meta := loadMetadataState(t, db, media.ID)
	require.NotEmpty(t, meta.MediaFingerprint)
	require.Empty(t, meta.SidecarFingerprint)

	oldChecked := mustTime(t, "2026-01-01T00:00:00Z")
	require.NoError(t, db.Model(&models.MediaMetadata{}).
		Where("media_id = ?", media.ID).
		Update("last_checked_at", oldChecked).Error)

	require.NoError(t, service.SyncMediaIfChanged(context.Background(), media))
	require.Equal(t, 1, codec.reads)
	meta = loadMetadataState(t, db, media.ID)
	require.NotNil(t, meta.LastCheckedAt)
	require.True(t, meta.LastCheckedAt.Equal(*oldChecked))

	require.NoError(t, os.WriteFile(media.Path+".xmp", []byte("<x:xmpmeta/>"), 0o600))
	require.NoError(t, service.SyncMediaIfChanged(context.Background(), media))
	require.Equal(t, 2, codec.reads)
	meta = loadMetadataState(t, db, media.ID)
	require.NotEmpty(t, meta.SidecarFingerprint)
	require.True(t, meta.LastCheckedAt.After(*oldChecked))
}

func TestServiceSyncMediaCodecErrorLeavesStateUntouched(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Text"}},
		nil,
	)
	codec := &stubMetadataCodec{sources: metadata.ImportSources{EmbeddedXMP: embedded}}
	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	beforeMeta := loadMetadataState(t, db, media.ID)
	beforeSources := loadMetadataSources(t, db, media.ID)

	codec.err = errors.New("malformed sidecar")
	err := service.SyncMedia(context.Background(), media)
	require.Error(t, err)
	require.ErrorContains(t, err, "malformed sidecar")

	afterMeta := loadMetadataState(t, db, media.ID)
	require.NotNil(t, beforeMeta.LastCheckedAt)
	require.Equal(t, beforeMeta.SyncStatus, afterMeta.SyncStatus)
	require.True(t, beforeMeta.LastCheckedAt.Equal(*afterMeta.LastCheckedAt))
	require.Equal(t, beforeSources[metadata.SourceEmbeddedXMP].Fingerprint,
		loadMetadataSources(t, db, media.ID)[metadata.SourceEmbeddedXMP].Fingerprint)
	require.Equal(t, []string{"tag"}, []string{loadMetadataTags(t, db, media.ID)[0].Value})
}

func TestServiceSyncMediaCodecErrorDoesNotCreateInitialState(t *testing.T) {
	db, media := newMetadataRepositoryTest(t)

	service := metadata.NewService(db, &stubMetadataCodec{err: errors.New("malformed embedded XMP")})
	err := service.SyncMedia(context.Background(), media)
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&models.MediaMetadata{}).Where("media_id = ?", media.ID).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&models.MediaMetadataTag{}).Where("media_id = ?", media.ID).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&models.MediaMetadataSource{}).Where("media_id = ?", media.ID).Count(&count).Error)
	require.Zero(t, count)
}
