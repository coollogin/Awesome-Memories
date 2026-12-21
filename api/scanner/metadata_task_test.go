package scanner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
)

func writeScannerSidecar(t *testing.T, path string, tags []string, descriptions [][2]string, metadataDate string) {
	t.Helper()

	var builder strings.Builder
	builder.WriteString(`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description rdf:about=""
      xmlns:dc="http://purl.org/dc/elements/1.1/"
      xmlns:xmp="http://ns.adobe.com/xap/1.0/"`)
	if metadataDate != "" {
		fmt.Fprintf(&builder, ` xmp:MetadataDate="%s"`, metadataDate)
	}
	builder.WriteString(">\n")
	if len(tags) > 0 {
		builder.WriteString("      <dc:subject><rdf:Bag>\n")
		for _, tag := range tags {
			fmt.Fprintf(&builder, "        <rdf:li>%s</rdf:li>\n", tag)
		}
		builder.WriteString("      </rdf:Bag></dc:subject>\n")
	}
	if len(descriptions) > 0 {
		builder.WriteString("      <dc:description><rdf:Alt>\n")
		for _, desc := range descriptions {
			fmt.Fprintf(&builder, `        <rdf:li xml:lang="%s">%s</rdf:li>`+"\n", desc[0], desc[1])
		}
		builder.WriteString("      </rdf:Alt></dc:description>\n")
	}
	builder.WriteString(`    </rdf:Description>
  </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`)

	require.NoError(t, os.WriteFile(path, []byte(builder.String()), 0o600))
}

func TestMetadataTaskScannerImportAndRescan(t *testing.T) {
	test_utils.FilesystemTest(t)
	db := test_utils.DatabaseTest(t)

	dir := t.TempDir()
	photoPath := filepath.Join(dir, "photo.jpg")
	fixture, err := os.ReadFile("externaltools/exiftool/test_data/no_exif.jpg")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(photoPath, fixture, 0o600))

	sidecarPath := photoPath + ".xmp"
	writeScannerSidecar(t, sidecarPath,
		[]string{"alpha", "beta"},
		[][2]string{
			{metadata.LanguageDefault, "Default text"},
			{"ru", "Русский текст"},
		},
		"2026-12-16T09:00:00Z",
	)

	password := "1234"
	user, err := models.RegisterUser(db, "metadata_scanner_user", &password, true)
	require.NoError(t, err)
	album, err := scanner.NewRootAlbum(db, dir, user)
	require.NoError(t, err)

	scanAlbum := func() {
		albumCache := scanner_cache.MakeAlbumCache()
		albumCache.InsertAlbumIgnore(album.Path, nil)
		ctx := scanner_task.NewTaskContext(context.Background(), db, album, albumCache)
		require.NoError(t, scanner.ScanAlbum(ctx))
	}

	scanAlbum()

	var media models.Media
	require.NoError(t, db.Where("path_hash = ?", models.MD5Hash(photoPath)).First(&media).Error)

	var meta models.MediaMetadata
	require.NoError(t, db.Where("media_id = ?", media.ID).First(&meta).Error)
	require.Equal(t, models.MetadataSyncInSync, meta.SyncStatus)

	var tags []models.MediaMetadataTag
	require.NoError(t, db.Where("media_id = ?", media.ID).Order("position ASC").Find(&tags).Error)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Value)
	require.Equal(t, "beta", tags[1].Value)

	var descriptions []models.MediaMetadataDescription
	require.NoError(t, db.Where("media_id = ?", media.ID).Order("position ASC").Find(&descriptions).Error)
	require.Len(t, descriptions, 2)
	require.Equal(t, metadata.LanguageDefault, descriptions[0].Lang)
	require.Equal(t, "Default text", descriptions[0].Text)
	require.Equal(t, "ru", descriptions[1].Lang)
	require.Equal(t, "Русский текст", descriptions[1].Text)

	var sourceRows []models.MediaMetadataSource
	require.NoError(t, db.Where("media_id = ?", media.ID).Find(&sourceRows).Error)
	require.Len(t, sourceRows, 4)
	var sidecarBefore models.MediaMetadataSource
	for _, row := range sourceRows {
		if row.Source == models.MetadataSourceSidecarXMP {
			sidecarBefore = row
		}
	}
	require.NotEmpty(t, sidecarBefore.Fingerprint)
	require.True(t, sidecarBefore.Present)

	require.NotNil(t, media.ExifID)
	var exifRow models.MediaEXIF
	require.NoError(t, db.First(&exifRow, *media.ExifID).Error)
	require.NotNil(t, exifRow.Description)
	require.Equal(t, "Default text", *exifRow.Description)

	writeScannerSidecar(t, sidecarPath,
		[]string{"gamma"},
		[][2]string{{metadata.LanguageDefault, "Changed text"}},
		"2026-12-16T10:00:00Z",
	)
	scanAlbum()

	require.NoError(t, db.Where("media_id = ?", media.ID).First(&meta).Error)
	require.Equal(t, models.MetadataSyncExternalChange, meta.SyncStatus)

	require.NoError(t, db.Where("media_id = ?", media.ID).Order("position ASC").Find(&tags).Error)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Value)
	require.Equal(t, "beta", tags[1].Value)
	require.NoError(t, db.Where("media_id = ?", media.ID).Order("position ASC").Find(&descriptions).Error)
	require.Len(t, descriptions, 2)
	require.Equal(t, "Default text", descriptions[0].Text)
	require.Equal(t, "Русский текст", descriptions[1].Text)

	var conflicts []models.MediaMetadataConflict
	require.NoError(t, db.Where("media_id = ?", media.ID).Find(&conflicts).Error)
	require.Len(t, conflicts, 3)
	conflictKeys := make(map[string]bool, len(conflicts))
	for _, conflict := range conflicts {
		require.Equal(t, metadata.ConflictReasonExternalChange, conflict.Reason)
		require.False(t, conflict.Resolved)
		conflictKeys[conflict.Field+"\x00"+conflict.Lang] = true
	}
	require.True(t, conflictKeys[metadata.ConflictFieldTags+"\x00"])
	require.True(t, conflictKeys[metadata.ConflictFieldDescription+"\x00x-default"])
	require.True(t, conflictKeys[metadata.ConflictFieldDescription+"\x00ru"])

	var sidecarAfter models.MediaMetadataSource
	require.NoError(t, db.Where("media_id = ? AND source = ?", media.ID, models.MetadataSourceSidecarXMP).First(&sidecarAfter).Error)
	require.Equal(t, sidecarBefore.Fingerprint, sidecarAfter.Fingerprint)
	require.Equal(t, sidecarBefore.Snapshot, sidecarAfter.Snapshot)

	scanAlbum()

	require.NoError(t, db.Where("media_id = ?", media.ID).First(&meta).Error)
	require.Equal(t, models.MetadataSyncExternalChange, meta.SyncStatus)
	require.NoError(t, db.Where("media_id = ?", media.ID).Find(&conflicts).Error)
	require.Len(t, conflicts, 3)
	require.NoError(t, db.Where("media_id = ?", media.ID).Order("position ASC").Find(&tags).Error)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Value)
	require.Equal(t, "beta", tags[1].Value)
}
