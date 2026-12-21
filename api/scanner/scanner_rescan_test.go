package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/media_type"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/photoview/photoview/api/scanner/scanner_tasks"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRescanScannerTest(t *testing.T) (*gorm.DB, *models.Album, string) {
	t.Helper()

	test_utils.FilesystemTest(t)
	db := test_utils.DatabaseTest(t)

	dir := t.TempDir()
	photoPath := filepath.Join(dir, "photo.jpg")
	fixture, err := os.ReadFile("externaltools/exiftool/test_data/no_exif.jpg")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(photoPath, fixture, 0o600))

	password := "1234"
	user, err := models.RegisterUser(db, "rescan_user", &password, true)
	require.NoError(t, err)
	album, err := NewRootAlbum(db, dir, user)
	require.NoError(t, err)

	return db, album, photoPath
}

func newRescanTaskContext(t *testing.T, db *gorm.DB, album *models.Album) scanner_task.TaskContext {
	t.Helper()
	cache := scanner_cache.MakeAlbumCache()
	cache.InsertAlbumIgnore(album.Path, nil)
	ctx := scanner_task.NewTaskContext(context.Background(), db, album, cache)
	ctx, err := scanner_tasks.Tasks.BeforeScanAlbum(ctx)
	require.NoError(t, err)
	return ctx
}

func TestFindMediaForAlbumSkipsUnchangedMediaAndRepairsMissingCache(t *testing.T) {
	db, album, _ := setupRescanScannerTest(t)

	require.NoError(t, ScanAlbum(newRescanTaskContext(t, db, album)))

	entries, err := findMediaForAlbum(newRescanTaskContext(t, db, album))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, entries[0].skipProcessing)

	thumbnail := mediaURLByPurpose(entries[0].media, models.PhotoThumbnail)
	require.NotNil(t, thumbnail)
	thumbnailPath, err := thumbnail.CachedPath()
	require.NoError(t, err)
	require.FileExists(t, thumbnailPath)

	require.NoError(t, os.Remove(thumbnailPath))
	entries, err = findMediaForAlbum(newRescanTaskContext(t, db, album))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.False(t, entries[0].skipProcessing)

	require.NoError(t, ScanAlbum(newRescanTaskContext(t, db, album)))
	require.FileExists(t, thumbnailPath)

	entries, err = findMediaForAlbum(newRescanTaskContext(t, db, album))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, entries[0].skipProcessing)
}

func TestFindMediaForAlbumDoesNotSkipModifiedMedia(t *testing.T) {
	db, album, photoPath := setupRescanScannerTest(t)

	require.NoError(t, ScanAlbum(newRescanTaskContext(t, db, album)))

	entries, err := findMediaForAlbum(newRescanTaskContext(t, db, album))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, entries[0].skipProcessing)

	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(photoPath, future, future))

	entries, err = findMediaForAlbum(newRescanTaskContext(t, db, album))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.False(t, entries[0].skipProcessing)
}

func TestFindMediaForAlbumReportsCheckingFileProgress(t *testing.T) {
	db, album, _ := setupRescanScannerTest(t)
	require.NoError(t, os.Mkdir(filepath.Join(album.Path, "nested"), 0o700))

	progress := scanner_task.NewScanProgress()
	ctx := scanner_task.WithScanProgress(newRescanTaskContext(t, db, album), progress)

	entries, err := findMediaForAlbum(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, scanner_task.ScanProgressSnapshot{
		Phase:     scanner_task.ScanFilePhaseChecking,
		Completed: 1,
		Total:     1,
	}, progress.Snapshot())
}

func TestScanAlbumReportsProcessingFileProgress(t *testing.T) {
	db, album, _ := setupRescanScannerTest(t)

	progress := scanner_task.NewScanProgress()
	ctx := scanner_task.WithScanProgress(newRescanTaskContext(t, db, album), progress)

	require.NoError(t, ScanAlbum(ctx))
	require.Equal(t, scanner_task.ScanProgressSnapshot{
		Phase:     scanner_task.ScanFilePhaseProcessing,
		Completed: 1,
		Total:     1,
	}, progress.Snapshot())
}

func TestScanAlbumFileProgressCoversSkippedUnchangedMedia(t *testing.T) {
	db, album, _ := setupRescanScannerTest(t)
	require.NoError(t, ScanAlbum(newRescanTaskContext(t, db, album)))

	progress := scanner_task.NewScanProgress()
	ctx := scanner_task.WithScanProgress(newRescanTaskContext(t, db, album), progress)

	require.NoError(t, ScanAlbum(ctx))
	require.Equal(t, scanner_task.ScanProgressSnapshot{
		Phase:     scanner_task.ScanFilePhaseProcessing,
		Completed: 1,
		Total:     1,
	}, progress.Snapshot())
}

func TestStoredMediaTypeInfersTypes(t *testing.T) {
	tests := []struct {
		name     string
		media    *models.Media
		expected media_type.MediaType
	}{
		{
			name: "photo original content type",
			media: &models.Media{
				Type: models.MediaTypePhoto,
				MediaURL: []models.MediaURL{
					{Purpose: models.MediaOriginal, ContentType: "image/jpeg"},
				},
			},
			expected: media_type.TypeJPEG,
		},
		{
			name: "web video original content type",
			media: &models.Media{
				Type: models.MediaTypeVideo,
				MediaURL: []models.MediaURL{
					{Purpose: models.MediaOriginal, ContentType: "video/mp4"},
					{Purpose: models.VideoWeb, ContentType: "video/mp4"},
				},
			},
			expected: media_type.TypeMP4,
		},
		{
			name: "non-web video without original",
			media: &models.Media{
				Type: models.MediaTypeVideo,
				MediaURL: []models.MediaURL{
					{Purpose: models.VideoWeb, ContentType: "video/mp4"},
				},
			},
			expected: media_type.TypeVideo,
		},
		{
			name: "photo without original",
			media: &models.Media{
				Type:     models.MediaTypePhoto,
				MediaURL: []models.MediaURL{{Purpose: models.PhotoThumbnail, ContentType: "image/jpeg"}},
			},
			expected: media_type.TypeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, storedMediaType(tt.media))
		})
	}
}

func TestMetadataSourcesMatchFingerprintsAndLegacyFallback(t *testing.T) {
	mediaPath := filepath.Join(t.TempDir(), "photo.jpg")
	require.NoError(t, os.WriteFile(mediaPath, []byte("photo bytes"), 0o600))
	info, err := os.Stat(mediaPath)
	require.NoError(t, err)
	fingerprints, err := metadata.ReadSourceFingerprints(mediaPath, info)
	require.NoError(t, err)

	checkedAt := time.Now().Add(time.Minute)
	importedAt := checkedAt
	sidecarAbsent := false
	state := &existingMediaState{
		media:    &models.Media{Path: mediaPath},
		metadata: &models.MediaMetadata{},
	}

	state.metadata.LastImportedAt = &importedAt
	state.metadata.LastCheckedAt = &checkedAt
	state.metadata.SyncStatus = models.MetadataSyncInSync
	state.metadata.MediaFingerprint = fingerprints.Media
	state.metadata.SidecarFingerprint = fingerprints.Sidecar
	require.True(t, metadataSourcesMatch(state, fingerprints, info))

	state.metadata.SyncStatus = models.MetadataSyncWriteFailed
	require.False(t, metadataSourcesMatch(state, fingerprints, info))
	state.metadata.SyncStatus = models.MetadataSyncInSync

	changedSidecar := fingerprints
	changedSidecar.Sidecar = "changed"
	changedSidecar.SidecarPresent = true
	require.False(t, metadataSourcesMatch(state, changedSidecar, info))

	state.metadata.MediaFingerprint = ""
	state.metadata.SidecarFingerprint = ""
	state.sidecarPresent = &sidecarAbsent
	require.True(t, metadataSourcesMatch(state, fingerprints, info))

	future := time.Now().Add(2 * time.Hour)
	require.NoError(t, os.Chtimes(mediaPath, future, future))
	infoAfterEdit, err := os.Stat(mediaPath)
	require.NoError(t, err)
	require.False(t, metadataSourcesMatch(state, fingerprints, infoAfterEdit))

	sidecarPresent := true
	state.sidecarPresent = &sidecarPresent
	require.False(t, metadataSourcesMatch(state, fingerprints, info))
}
