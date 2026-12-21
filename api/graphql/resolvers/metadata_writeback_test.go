package resolvers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/externaltools/exif"
	"github.com/photoview/photoview/api/test_utils"
	"github.com/stretchr/testify/require"
)

func TestMediaMetadataWriteBackResolverAuthorizationAndErrors(t *testing.T) {
	f := setupMetadataResolverFixtures(t)

	_, err := f.query.MediaMetadataWriteBackPlan(context.Background(), f.media.ID, 0)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	_, err = f.mutation.ExecuteMediaMetadataWriteBack(context.Background(), f.media.ID, 0, "fp", false)
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	for _, actor := range []*models.User{f.reader, f.denied} {
		ctx := metadataTestContext(actor)
		_, err = f.query.MediaMetadataWriteBackPlan(ctx, f.media.ID, 0)
		require.EqualError(t, err, "forbidden")
		_, err = f.mutation.ExecuteMediaMetadataWriteBack(ctx, f.media.ID, 0, "fp", false)
		require.EqualError(t, err, "forbidden")
	}

	writerCtx := metadataTestContext(f.writer)
	plan, err := f.query.MediaMetadataWriteBackPlan(writerCtx, f.media.ID, 0)
	require.NoError(t, err)
	require.NotNil(t, plan)
	require.Equal(t, f.media.ID, plan.MediaID)
	require.Equal(t, 0, plan.Revision)
	require.False(t, plan.CanExecute)
	require.NotEmpty(t, plan.Fingerprint)
	require.Len(t, plan.Blockers, 1)
	require.Equal(t, "not_imported", plan.Blockers[0].Code)

	formatted := fmt.Sprintf("%+v", plan)
	require.NotContains(t, formatted, f.media.Path)
	require.NotContains(t, formatted, ".xmp")

	_, err = f.mutation.ExecuteMediaMetadataWriteBack(writerCtx, f.media.ID, 0, "wrong-fingerprint", false)
	require.ErrorIs(t, err, metadata.ErrWriteBackPlanStale)
	require.ErrorContains(t, err, "metadata write-back plan is stale")

	_, err = f.mutation.ExecuteMediaMetadataWriteBack(writerCtx, f.media.ID, 0, plan.Fingerprint, false)
	require.ErrorIs(t, err, metadata.ErrWriteBackBlocked)
	require.ErrorContains(t, err, "metadata write-back blocked: ")

	_, err = f.query.MediaMetadataWriteBackPlan(writerCtx, 999999, 0)
	require.EqualError(t, err, "media not found")
	_, err = f.mutation.ExecuteMediaMetadataWriteBack(writerCtx, 999999, 0, "fp", false)
	require.EqualError(t, err, "media not found")
}

func TestMapWriteBackErrorHidesPathsAndPreservesClientErrors(t *testing.T) {
	require.NoError(t, mapWriteBackError(nil))

	clientErrors := []error{
		metadata.ErrRevisionConflict,
		metadata.ErrWriteBackPlanStale,
		fmt.Errorf("%w: Metadata has not been imported for this media", metadata.ErrWriteBackBlocked),
		metadata.ErrExternalOverwriteRequired,
		metadata.ErrWriteBackCodecUnsupported,
		errors.New("unauthorized"),
		auth.ErrUnauthorized,
		errors.New("forbidden"),
		errors.New("media not found"),
	}
	for _, clientError := range clientErrors {
		mapped := mapWriteBackError(clientError)
		require.EqualError(t, mapped, clientError.Error())
	}

	pathErrors := []error{
		fmt.Errorf("metadata write-back verification failed: unrelated fields changed in %q", "/secret/photos/IMG_0001.jpg"),
		fmt.Errorf("stat embedded target: %w", &os.PathError{Op: "stat", Path: "/secret/photos/IMG_0002.jpg", Err: os.ErrPermission}),
		fmt.Errorf("backup failed for /secret/backups/manifest.json: %w", os.ErrPermission),
	}
	for _, pathError := range pathErrors {
		mapped := mapWriteBackError(pathError)
		require.EqualError(t, mapped, "metadata write-back failed")
		require.NotContains(t, mapped.Error(), "/secret")
		require.NotContains(t, mapped.Error(), "IMG_000")
		require.NotContains(t, mapped.Error(), "manifest.json")
	}
}

func requireWriteBackExifTool(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("exiftool"); err != nil {
		t.Skipf("exiftool binary is not available: %v", err)
	}
	cleanup, err := exif.Initialize()
	if err != nil {
		t.Skipf("exiftool initialization failed: %v", err)
	}
	t.Cleanup(cleanup)
}

func TestMediaMetadataWriteBackResolverWithExifTool(t *testing.T) {
	requireWriteBackExifTool(t)

	fixture, err := os.ReadFile(test_utils.PathFromAPIRoot("scanner", "externaltools", "exiftool", "test_data", "no_exif.jpg"))
	require.NoError(t, err)

	f := setupMetadataResolverFixtures(t)
	dir := t.TempDir()
	mediaPath := filepath.Join(dir, "photo.jpg")
	require.NoError(t, os.WriteFile(mediaPath, fixture, 0o600))
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", filepath.Join(dir, "metadata-backups"))
	require.NoError(t, f.db.Model(&models.Media{}).Where("id = ?", f.media.ID).Update("path", mediaPath).Error)
	f.media.Path = mediaPath

	service := metadata.NewService(f.db, metadata.ExifToolCodec{})
	require.NoError(t, service.SyncMedia(context.Background(), &f.media))

	writerCtx := metadataTestContext(f.writer)
	view, err := f.query.MediaMetadata(writerCtx, f.media.ID)
	require.NoError(t, err)
	view, err = f.mutation.SetMediaTags(writerCtx, f.media.ID, []string{"tag-one", "тег-два"}, view.Revision)
	require.NoError(t, err)
	view, err = f.mutation.SetMediaDescription(writerCtx, f.media.ID, "x-default", "Default description", view.Revision)
	require.NoError(t, err)
	view, err = f.mutation.SetMediaDescription(writerCtx, f.media.ID, "ru", "Русское описание", view.Revision)
	require.NoError(t, err)
	rev := view.Revision
	require.Equal(t, string(models.MetadataSyncDBAhead), view.SyncStatus)

	plan, err := f.query.MediaMetadataWriteBackPlan(writerCtx, f.media.ID, rev)
	require.NoError(t, err)
	require.NotNil(t, plan)
	require.True(t, plan.CanExecute)
	require.Equal(t, f.media.ID, plan.MediaID)
	require.Equal(t, rev, plan.Revision)
	require.NotEmpty(t, plan.Fingerprint)
	require.False(t, plan.RequiresExternalOverwrite)
	require.NotEmpty(t, plan.Diff)
	require.Empty(t, plan.Blockers)

	actionsByKind := map[string]string{}
	for _, target := range plan.Targets {
		actionsByKind[target.Kind] = target.Action
	}
	require.Equal(t, "update", actionsByKind["embedded"])
	require.NotContains(t, actionsByKind, "sidecar")

	formattedPlan := fmt.Sprintf("%+v", plan)
	require.NotContains(t, formattedPlan, mediaPath)
	require.NotContains(t, formattedPlan, mediaPath+".xmp")
	require.NotContains(t, formattedPlan, dir)

	result, err := f.mutation.ExecuteMediaMetadataWriteBack(writerCtx, f.media.ID, rev, plan.Fingerprint, false)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "succeeded", result.Status)
	require.NotEmpty(t, result.LedgerID)
	ledgerID, err := strconv.ParseUint(result.LedgerID, 10, 64)
	require.NoError(t, err)
	require.NotZero(t, ledgerID)
	manifestInfo, err := os.Stat(result.ManifestPath)
	require.NoError(t, err)
	require.True(t, manifestInfo.Mode().IsRegular())
	require.NotNil(t, result.Metadata)
	require.Equal(t, f.media.ID, result.Metadata.MediaID)
	require.Equal(t, rev, result.Metadata.Revision)
	require.Equal(t, string(models.MetadataSyncInSync), result.Metadata.SyncStatus)

	tags := make([]string, 0, len(result.Metadata.Tags))
	for _, tag := range result.Metadata.Tags {
		tags = append(tags, tag.Value)
	}
	require.ElementsMatch(t, []string{"tag-one", "тег-два"}, tags)

	descriptions := map[string]string{}
	for _, desc := range result.Metadata.Descriptions {
		descriptions[desc.Lang] = desc.Text
	}
	require.Equal(t, "Default description", descriptions["x-default"])
	require.Equal(t, "Русское описание", descriptions["ru"])

	sources, err := (metadata.ExifToolCodec{}).ReadSources(mediaPath)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"tag-one", "тег-два"}, sources.EmbeddedXMP.Tags)
	require.Empty(t, sources.SidecarXMP.Tags)
	require.ElementsMatch(t, []string{"tag-one", "тег-два"}, sources.EmbeddedIPTC.Tags)
	require.ElementsMatch(t, []metadata.Description{
		{Lang: "x-default", Text: "Default description"},
		{Lang: "ru", Text: "Русское описание"},
	}, sources.EmbeddedXMP.Descriptions)
	require.Empty(t, sources.SidecarXMP.Descriptions)
	require.Equal(t, "Default description", sources.EmbeddedEXIF.Descriptions[0].Text)
	require.Nil(t, sources.EmbeddedXMP.MetadataDate)
	require.Nil(t, sources.SidecarXMP.MetadataDate)
	require.NoFileExists(t, mediaPath+".xmp")

	var events []models.AuditEvent
	require.NoError(t, f.db.Where("action = ? AND target_type = ? AND target_id = ?", "metadata.write_back", "media", f.media.ID).Find(&events).Error)
	require.Len(t, events, 1)
	require.Equal(t, "success", events[0].Result)
	require.NotNil(t, events[0].ActorUserID)
	require.Equal(t, f.writer.ID, *events[0].ActorUserID)
	require.True(t, strings.Contains(events[0].Details, "media_id"))

	blockerFile := filepath.Join(dir, "backup-path-is-a-file")
	require.NoError(t, os.WriteFile(blockerFile, []byte("not a directory"), 0o600))
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", filepath.Join(blockerFile, "backups"))

	secondPlan, err := f.query.MediaMetadataWriteBackPlan(writerCtx, f.media.ID, rev)
	require.NoError(t, err)
	require.True(t, secondPlan.CanExecute)

	_, err = f.mutation.ExecuteMediaMetadataWriteBack(writerCtx, f.media.ID, rev, secondPlan.Fingerprint, false)
	require.EqualError(t, err, "metadata write-back failed")
	require.NotContains(t, err.Error(), dir)
	require.NotContains(t, err.Error(), blockerFile)
	require.NotContains(t, err.Error(), mediaPath)
	require.NotContains(t, err.Error(), ".xmp")
}
