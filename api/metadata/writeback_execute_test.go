package metadata_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type testWriteBackManifest struct {
	Version     int                          `json:"version"`
	MediaID     int                          `json:"media_id"`
	WritebackID uint                         `json:"writeback_id"`
	CreatedAt   string                       `json:"created_at"`
	Files       []testWriteBackManifestEntry `json:"files"`
}

type testWriteBackManifestEntry struct {
	Role         string `json:"role"`
	OriginalPath string `json:"original_path"`
	BackupFile   string `json:"backup_file"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Existed      bool   `json:"existed"`
	Mode         uint32 `json:"mode"`
}

type testLedgerTarget struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	Path   string `json:"path"`
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func createExecuteUser(t *testing.T, db *gorm.DB, admin bool) *models.User {
	t.Helper()
	user := &models.User{Username: fmt.Sprintf("metadata-writer-%d", time.Now().UnixNano()), Admin: admin}
	require.NoError(t, db.Create(user).Error)
	return user
}

func setupExecuteFixture(t *testing.T) (*gorm.DB, *models.Media, *fakeWriteCodec, int, *models.User) {
	t.Helper()
	db, media := newMetadataRepositoryTest(t)
	codec := &fakeWriteCodec{}
	writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
		Kind:      "embedded",
		Preserved: "keep",
		Tags:      []string{"old"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Old"},
		},
		IPTC:          []string{"old"},
		EXIF:          "Old",
		IPTCSupported: true,
	})
	writeFakeEnvelopeFile(t, media.Path+".xmp", fakeEnvelope{
		Kind:      "sidecar",
		Preserved: "side-keep",
		Tags:      []string{"old"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Old"},
		},
	})
	require.NoError(t, os.Chmod(media.Path, 0o600))
	require.NoError(t, os.Chmod(media.Path+".xmp", 0o640))

	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))
	rev := loadMetadataState(t, db, media.ID).Revision

	_, err := metadata.SetTagsTx(db, media, 1, rev, []string{"TOP-SECRET-TAG-MARKER", "alpha"})
	require.NoError(t, err)
	rev++
	_, err = metadata.SetDescriptionTx(db, media, 1, rev, metadata.LanguageDefault, "SECRET-DESC-MARKER")
	require.NoError(t, err)
	rev++
	_, err = metadata.SetDescriptionTx(db, media, 1, rev, "ru", "Русский")
	require.NoError(t, err)
	rev++
	require.Equal(t, rev, loadMetadataState(t, db, media.ID).Revision)

	actor := createExecuteUser(t, db, true)
	return db, media, codec, rev, actor
}

func loadWriteBackLedger(t *testing.T, db *gorm.DB, id uint) models.MediaMetadataWriteback {
	t.Helper()
	var row models.MediaMetadataWriteback
	require.NoError(t, db.First(&row, id).Error)
	return row
}

func listWriteBacks(t *testing.T, db *gorm.DB, mediaID int) []models.MediaMetadataWriteback {
	t.Helper()
	var rows []models.MediaMetadataWriteback
	require.NoError(t, db.Where("media_id = ?", mediaID).Order("id ASC").Find(&rows).Error)
	return rows
}

func latestWriteBack(t *testing.T, db *gorm.DB, mediaID int) models.MediaMetadataWriteback {
	t.Helper()
	rows := listWriteBacks(t, db, mediaID)
	require.NotEmpty(t, rows)
	return rows[len(rows)-1]
}

func readWriteBackManifest(t *testing.T, path string) testWriteBackManifest {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var manifest testWriteBackManifest
	require.NoError(t, json.Unmarshal(data, &manifest))
	return manifest
}

func manifestEntryByRole(t *testing.T, manifest testWriteBackManifest, role string) testWriteBackManifestEntry {
	t.Helper()
	for _, entry := range manifest.Files {
		if entry.Role == role {
			return entry
		}
	}
	t.Fatalf("manifest has no entry for role %q", role)
	return testWriteBackManifestEntry{}
}

func assertNoWriteBackTemps(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		require.NotContains(t, entry.Name(), ".amwrite-", "leftover temp file %q", entry.Name())
		require.NotContains(t, entry.Name(), ".amrollback-", "leftover rollback temp file %q", entry.Name())
	}
}

func auditEventsFor(t *testing.T, db *gorm.DB, action string, mediaID int) []models.AuditEvent {
	t.Helper()
	var events []models.AuditEvent
	require.NoError(t, db.Where("action = ? AND target_type = ?", action, "media").Order("id ASC").Find(&events).Error)
	filtered := make([]models.AuditEvent, 0, len(events))
	for _, event := range events {
		if event.TargetID != nil && *event.TargetID == mediaID {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func auditDetailsMap(t *testing.T, event models.AuditEvent) map[string]any {
	t.Helper()
	var details map[string]any
	require.NoError(t, json.Unmarshal([]byte(event.Details), &details))
	return details
}

func assertNoPathKeys(t *testing.T, value any) {
	t.Helper()
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			require.NotContains(t, strings.ToLower(key), "path")
			assertNoPathKeys(t, nested)
		}
	case []any:
		for _, nested := range typed {
			assertNoPathKeys(t, nested)
		}
	}
}

func runMetadataWriteBackAuditChecks(t *testing.T, db *gorm.DB, mediaID int, expectedResult, expectedStatus string) models.AuditEvent {
	t.Helper()
	events := auditEventsFor(t, db, "metadata.write_back", mediaID)
	require.NotEmpty(t, events)
	event := events[len(events)-1]
	require.Equal(t, expectedResult, event.Result)
	details := auditDetailsMap(t, event)
	require.Equal(t, float64(mediaID), details["media_id"])
	require.Equal(t, expectedStatus, details["status"])
	require.NotEmpty(t, details["writeback_id"])
	require.Contains(t, details, "revision")
	require.Contains(t, details, "targets")
	require.NotContains(t, details, "sidecar_created")
	require.Contains(t, details, "overwritten_external")
	assertNoPathKeys(t, details)
	require.NotContains(t, event.Details, "TOP-SECRET-TAG-MARKER")
	require.NotContains(t, event.Details, "SECRET-DESC-MARKER")
	require.NotContains(t, event.Details, "Русский")
	return event
}

func TestExecuteWriteBackSuccessBackupFinalizeAudit(t *testing.T) {
	db, media, codec, rev, actor := setupExecuteFixture(t)
	backupRoot := t.TempDir()
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
	mediaPath := media.Path
	sidecarPath := media.Path + ".xmp"

	originalMedia, err := os.ReadFile(mediaPath)
	require.NoError(t, err)
	originalSidecar, err := os.ReadFile(sidecarPath)
	require.NoError(t, err)

	service := metadata.NewService(db, codec)
	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	require.True(t, plan.CanExecute)
	require.False(t, plan.RequiresExternalOverwrite)

	result, err := service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "succeeded", result.Status)
	require.NotZero(t, result.LedgerID)
	require.NotEmpty(t, result.ManifestPath)
	require.NotNil(t, result.Metadata)
	require.Equal(t, rev, result.Metadata.Revision)
	require.Equal(t, "in_sync", result.Metadata.SyncStatus)
	require.Equal(t, rev, loadMetadataState(t, db, media.ID).Revision)

	ledger := loadWriteBackLedger(t, db, result.LedgerID)
	require.Equal(t, "succeeded", ledger.Status)
	require.Equal(t, rev, ledger.Revision)
	require.Equal(t, plan.Fingerprint, ledger.Fingerprint)
	require.NotNil(t, ledger.UserID)
	require.Equal(t, actor.ID, *ledger.UserID)
	require.False(t, ledger.OverwriteExternal)
	require.NotZero(t, ledger.StartedAt)
	require.NotNil(t, ledger.FinishedAt)
	require.Empty(t, ledger.Error)
	require.Empty(t, ledger.RollbackError)
	require.Equal(t, filepath.Join(ledger.BackupDir, "manifest.json"), ledger.ManifestPath)
	require.True(t, strings.HasPrefix(ledger.BackupDir, filepath.Join(backupRoot, fmt.Sprintf("media-%d", media.ID))))
	require.FileExists(t, ledger.ManifestPath)

	var ledgerTargets []testLedgerTarget
	require.NoError(t, json.Unmarshal([]byte(ledger.Targets), &ledgerTargets))
	require.Equal(t, []testLedgerTarget{
		{Kind: "embedded", Action: "update", Path: mediaPath},
		{Kind: "sidecar", Action: "update", Path: sidecarPath},
	}, ledgerTargets)

	manifest := readWriteBackManifest(t, ledger.ManifestPath)
	require.Equal(t, 1, manifest.Version)
	require.Equal(t, media.ID, manifest.MediaID)
	require.Equal(t, result.LedgerID, manifest.WritebackID)
	_, err = time.Parse(time.RFC3339, manifest.CreatedAt)
	require.NoError(t, err)
	require.Len(t, manifest.Files, 2)

	mediaInfo, err := os.Stat(mediaPath)
	require.NoError(t, err)
	sidecarInfo, err := os.Stat(sidecarPath)
	require.NoError(t, err)

	embeddedEntry := manifestEntryByRole(t, manifest, "embedded")
	require.Equal(t, mediaPath, embeddedEntry.OriginalPath)
	require.True(t, embeddedEntry.Existed)
	require.Equal(t, sha256Hex(originalMedia), embeddedEntry.SHA256)
	require.Equal(t, int64(len(originalMedia)), embeddedEntry.Size)
	require.Equal(t, uint32(0o600), embeddedEntry.Mode)
	require.Equal(t, "embedded"+filepath.Ext(mediaPath), embeddedEntry.BackupFile)
	embeddedBackup, err := os.ReadFile(filepath.Join(ledger.BackupDir, embeddedEntry.BackupFile))
	require.NoError(t, err)
	require.Equal(t, originalMedia, embeddedBackup)
	require.Equal(t, embeddedEntry.SHA256, sha256Hex(embeddedBackup))

	sidecarEntry := manifestEntryByRole(t, manifest, "sidecar")
	require.Equal(t, sidecarPath, sidecarEntry.OriginalPath)
	require.True(t, sidecarEntry.Existed)
	require.Equal(t, "sidecar.xmp", sidecarEntry.BackupFile)
	require.Equal(t, sha256Hex(originalSidecar), sidecarEntry.SHA256)
	require.Equal(t, int64(len(originalSidecar)), sidecarEntry.Size)
	require.Equal(t, uint32(0o640), sidecarEntry.Mode)
	sidecarBackup, err := os.ReadFile(filepath.Join(ledger.BackupDir, sidecarEntry.BackupFile))
	require.NoError(t, err)
	require.Equal(t, originalSidecar, sidecarBackup)

	require.Equal(t, 2, len(codec.writeCalls()))
	require.True(t, strings.HasSuffix(codec.writeCalls()[0], ".xmp"), "sidecar must be written first: %v", codec.writeCalls())
	require.True(t, strings.HasSuffix(codec.writeCalls()[1], ".jpg"), "embedded must be written second: %v", codec.writeCalls())

	require.Equal(t, 0o600, int(mediaInfo.Mode().Perm()))
	require.Equal(t, 0o640, int(sidecarInfo.Mode().Perm()))

	sources, err := codec.ReadSources(mediaPath)
	require.NoError(t, err)
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sources.EmbeddedXMP.Tags)
	require.Equal(t, []metadata.Description{
		{Lang: metadata.LanguageDefault, Text: "SECRET-DESC-MARKER"},
		{Lang: "ru", Text: "Русский"},
	}, sources.EmbeddedXMP.Descriptions)
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sources.EmbeddedIPTC.Tags)
	require.Equal(t, "SECRET-DESC-MARKER", sources.EmbeddedEXIF.Descriptions[0].Text)
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sources.SidecarXMP.Tags)
	require.Equal(t, sources.EmbeddedXMP.Descriptions, sources.SidecarXMP.Descriptions)
	require.Empty(t, sources.EmbeddedXMP.Duplicates)
	require.Empty(t, sources.SidecarXMP.Duplicates)

	embeddedEnvelope := readFakeEnvelopeFile(t, mediaPath)
	require.Equal(t, "keep", embeddedEnvelope.Preserved)
	rawSidecar, err := os.ReadFile(sidecarPath)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(strings.TrimSpace(string(rawSidecar)), "<?xml"))
	require.Contains(t, string(rawSidecar), "side-keep")

	baselines := loadMetadataSources(t, db, media.ID)
	for _, kind := range []metadata.SourceKind{
		metadata.SourceEmbeddedXMP,
		metadata.SourceEmbeddedIPTC,
		metadata.SourceEmbeddedEXIF,
		metadata.SourceSidecarXMP,
	} {
		row, ok := baselines[kind]
		require.True(t, ok, "missing baseline %s", kind)
		require.False(t, row.ObservedAt.IsZero(), "baseline %s observed_at not set", kind)
	}
	embeddedXMPBaseline := decodeSourceSnapshot(t, baselines[metadata.SourceEmbeddedXMP])
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, embeddedXMPBaseline.Tags)
	require.Len(t, embeddedXMPBaseline.Descriptions, 2)
	iptcBaseline := decodeSourceSnapshot(t, baselines[metadata.SourceEmbeddedIPTC])
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, iptcBaseline.Tags)
	exifBaseline := decodeSourceSnapshot(t, baselines[metadata.SourceEmbeddedEXIF])
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "SECRET-DESC-MARKER"}}, exifBaseline.Descriptions)
	sidecarBaseline := decodeSourceSnapshot(t, baselines[metadata.SourceSidecarXMP])
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sidecarBaseline.Tags)
	require.Len(t, sidecarBaseline.Descriptions, 2)

	state := loadMetadataState(t, db, media.ID)
	require.NotNil(t, state.LastWrittenAt)
	require.NotNil(t, state.LastCheckedAt)
	require.Equal(t, rev, state.Revision)
	require.Equal(t, models.MetadataSyncInSync, state.SyncStatus)

	audit := runMetadataWriteBackAuditChecks(t, db, media.ID, "success", "succeeded")
	require.Equal(t, actor.ID, *audit.ActorUserID)
	details := auditDetailsMap(t, audit)
	require.Equal(t, float64(result.LedgerID), details["writeback_id"])
	require.Equal(t, float64(rev), details["revision"])
	require.Equal(t, false, details["overwritten_external"])
	targets, ok := details["targets"].([]any)
	require.True(t, ok)
	require.Len(t, targets, 2)
	for _, rawTarget := range targets {
		target, ok := rawTarget.(map[string]any)
		require.True(t, ok)
		require.NotEmpty(t, target["kind"])
		require.NotEmpty(t, target["action"])
	}

	bypassEvents := auditEventsFor(t, db, "admin.bypass", media.ID)
	require.NotEmpty(t, bypassEvents)
	bypass := bypassEvents[len(bypassEvents)-1]
	require.Equal(t, actor.ID, *bypass.ActorUserID)
	bypassDetails := auditDetailsMap(t, bypass)
	require.Equal(t, "metadata.write_back", bypassDetails["operation"])

	assertNoWriteBackTemps(t, filepath.Dir(mediaPath))
	assertNoWriteBackTemps(t, ledger.BackupDir)
}

func TestExecuteWriteBackExternalConfirmation(t *testing.T) {
	t.Run("external overwrite confirmation and conflict resolution", func(t *testing.T) {
		db, media := newMetadataRepositoryTest(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		codec := &fakeWriteCodec{}
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"alpha"}, IPTC: []string{"alpha"}, IPTCSupported: true,
		})
		writeFakeEnvelopeFile(t, media.Path+".xmp", fakeEnvelope{
			Kind: "sidecar", Preserved: "side-keep", Tags: []string{"alpha"},
		})
		service := metadata.NewService(db, codec)
		require.NoError(t, service.SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision
		actor := createExecuteUser(t, db, true)

		externalEnvelope := readFakeEnvelopeFile(t, media.Path)
		externalEnvelope.Tags = []string{"beta"}
		externalEnvelope.IPTC = []string{"beta"}
		writeFakeEnvelopeFile(t, media.Path, externalEnvelope)
		require.NoError(t, db.Create(&models.MediaMetadataConflict{
			MediaID:    media.ID,
			Field:      metadata.ConflictFieldTags,
			Reason:     metadata.ConflictReasonExternalChange,
			Candidates: `[{"source":"embedded_xmp","tags":["beta"]}]`,
			Resolved:   false,
		}).Error)
		externalBytes, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		sidecarBytes, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)

		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.True(t, plan.RequiresExternalOverwrite)

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorIs(t, err, metadata.ErrExternalOverwriteRequired)
		require.Empty(t, listWriteBacks(t, db, media.ID))
		bytesAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, externalBytes, bytesAfter)
		sidecarAfter, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		require.Equal(t, sidecarBytes, sidecarAfter)

		result, err := service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, true)
		require.NoError(t, err)
		require.Equal(t, "succeeded", result.Status)
		require.Equal(t, "in_sync", result.Metadata.SyncStatus)

		ledger := loadWriteBackLedger(t, db, result.LedgerID)
		require.True(t, ledger.OverwriteExternal)

		conflicts := loadMetadataConflicts(t, db, media.ID)
		require.Len(t, conflicts, 1)
		require.True(t, conflicts[0].Resolved)
		require.Equal(t, metadata.ResolutionRuleExplicitWriteBack, conflicts[0].ResolutionRule)
		require.NotNil(t, conflicts[0].ResolvedByUserID)
		require.Equal(t, actor.ID, *conflicts[0].ResolvedByUserID)
		require.NotNil(t, conflicts[0].ResolvedAt)

		sources, err := codec.ReadSources(media.Path)
		require.NoError(t, err)
		require.Equal(t, []string{"alpha"}, sources.EmbeddedXMP.Tags)
		require.Equal(t, []string{"alpha"}, sources.SidecarXMP.Tags)
		require.Equal(t, models.MetadataSyncInSync, loadMetadataState(t, db, media.ID).SyncStatus)

		audit := runMetadataWriteBackAuditChecks(t, db, media.ID, "success", "succeeded")
		require.Equal(t, true, auditDetailsMap(t, audit)["overwritten_external"])
	})

	t.Run("write-back updates embedded file without creating sidecar", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		actor := createExecuteUser(t, db, false)
		service := metadata.NewService(db, codec)

		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.Equal(t, []metadata.WriteBackTarget{
			{Kind: "embedded", Path: media.Path, Action: "update"},
		}, plan.Targets)

		result, err := service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.NoError(t, err)
		require.Equal(t, "succeeded", result.Status)
		require.NoFileExists(t, media.Path+".xmp")

		ledger := loadWriteBackLedger(t, db, result.LedgerID)
		manifest := readWriteBackManifest(t, ledger.ManifestPath)
		require.Len(t, manifest.Files, 1)
		embeddedEntry := manifestEntryByRole(t, manifest, "embedded")
		require.Equal(t, media.Path, embeddedEntry.OriginalPath)
		require.True(t, embeddedEntry.Existed)
		require.NotEmpty(t, embeddedEntry.BackupFile)

		sources, err := codec.ReadSources(media.Path)
		require.NoError(t, err)
		require.Equal(t, []string{"alpha", "beta"}, sources.EmbeddedXMP.Tags)
		require.Empty(t, sources.SidecarXMP.Tags)
		require.Equal(t, models.MetadataSyncInSync, loadMetadataState(t, db, media.ID).SyncStatus)

		audit := runMetadataWriteBackAuditChecks(t, db, media.ID, "success", "succeeded")
		require.NotContains(t, auditDetailsMap(t, audit), "sidecar_created")
		require.Empty(t, auditEventsFor(t, db, "admin.bypass", media.ID))
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
	})

}

func TestExecuteWriteBackStaleRevisionAndFingerprint(t *testing.T) {
	t.Run("wrong fingerprint leaves files and ledger untouched", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		actor := createExecuteUser(t, db, false)
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
		service := metadata.NewService(db, codec)
		mediaBefore, err := os.ReadFile(media.Path)
		require.NoError(t, err)

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, "not-the-fingerprint", false)
		require.ErrorIs(t, err, metadata.ErrWriteBackPlanStale)
		require.Empty(t, listWriteBacks(t, db, media.ID))
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, mediaBefore, mediaAfter)
		require.NoFileExists(t, media.Path+".xmp")
	})

	t.Run("file change between plan and execute is stale", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		actor := createExecuteUser(t, db, false)
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		env := readFakeEnvelopeFile(t, media.Path)
		env.Preserved = "changed-after-plan"
		writeFakeEnvelopeFile(t, media.Path, env)
		mediaBefore, err := os.ReadFile(media.Path)
		require.NoError(t, err)

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorIs(t, err, metadata.ErrWriteBackPlanStale)
		require.Empty(t, listWriteBacks(t, db, media.ID))
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, mediaBefore, mediaAfter)
		require.NoFileExists(t, media.Path+".xmp")
	})

	t.Run("revision change between plan and execute conflicts", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		actor := createExecuteUser(t, db, false)
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		_, err = metadata.SetTagsTx(db, media, actor.ID, rev, []string{"alpha", "beta", "gamma"})
		require.NoError(t, err)
		mediaBefore, err := os.ReadFile(media.Path)
		require.NoError(t, err)

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorIs(t, err, metadata.ErrRevisionConflict)
		require.Empty(t, listWriteBacks(t, db, media.ID))
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, mediaBefore, mediaAfter)
		require.NoFileExists(t, media.Path+".xmp")
	})
}

func TestExecuteWriteBackRollsBackOnFailures(t *testing.T) {
	t.Run("embedded write failure restores originals", func(t *testing.T) {
		db, media, codec, rev, actor := setupExecuteFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		mediaPath := media.Path
		sidecarPath := media.Path + ".xmp"
		originalMedia, err := os.ReadFile(mediaPath)
		require.NoError(t, err)
		originalSidecar, err := os.ReadFile(sidecarPath)
		require.NoError(t, err)

		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		codec.onWrite = func(path string, target metadata.WriteTargetKind) error {
			if target == metadata.WriteTargetEmbedded {
				return errors.New("embedded write boom")
			}
			return nil
		}

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorContains(t, err, "embedded write boom")

		ledger := latestWriteBack(t, db, media.ID)
		require.Equal(t, "rolled_back", ledger.Status)
		require.Empty(t, ledger.RollbackError)
		require.Contains(t, ledger.Error, "embedded write boom")
		require.NotNil(t, ledger.FinishedAt)
		require.FileExists(t, ledger.ManifestPath)

		mediaAfter, err := os.ReadFile(mediaPath)
		require.NoError(t, err)
		require.Equal(t, originalMedia, mediaAfter)
		sidecarAfter, err := os.ReadFile(sidecarPath)
		require.NoError(t, err)
		require.Equal(t, originalSidecar, sidecarAfter)
		require.NotEqual(t, models.MetadataSyncWriteFailed, loadMetadataState(t, db, media.ID).SyncStatus)
		require.Equal(t, models.MetadataSyncDBAhead, loadMetadataState(t, db, media.ID).SyncStatus)
		assertNoWriteBackTemps(t, filepath.Dir(mediaPath))
		runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rolled_back")
	})

	t.Run("missing sidecar stays absent on failure", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		actor := createExecuteUser(t, db, false)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		originalMedia, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		codec.onWrite = func(path string, target metadata.WriteTargetKind) error {
			if target == metadata.WriteTargetEmbedded {
				return errors.New("embedded failed without sidecar")
			}
			return nil
		}

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorContains(t, err, "embedded failed without sidecar")

		ledger := latestWriteBack(t, db, media.ID)
		require.Equal(t, "rolled_back", ledger.Status)
		require.Empty(t, ledger.RollbackError)
		require.Contains(t, ledger.Error, "embedded failed without sidecar")
		require.FileExists(t, ledger.ManifestPath)
		require.NoFileExists(t, media.Path+".xmp")
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, originalMedia, mediaAfter)
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
		runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rolled_back")
	})

	t.Run("verification failure restores originals", func(t *testing.T) {
		db, media, codec, rev, actor := setupExecuteFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		originalMedia, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		originalSidecar, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		codec.onWriteSuccess = func(path string, target metadata.WriteTargetKind) {
			if target == metadata.WriteTargetEmbedded {
				env := readFakeEnvelopeFile(t, path)
				env.Tags = []string{"tampered"}
				writeFakeEnvelopeFile(t, path, env)
			}
		}

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.Error(t, err)
		require.Contains(t, strings.ToLower(err.Error()), "verification")

		ledger := latestWriteBack(t, db, media.ID)
		require.Equal(t, "rolled_back", ledger.Status)
		require.Empty(t, ledger.RollbackError)
		require.NotEmpty(t, ledger.Error)
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, originalMedia, mediaAfter)
		sidecarAfter, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		require.Equal(t, originalSidecar, sidecarAfter)
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
		runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rolled_back")
	})

	t.Run("finalize revision conflict restores files and preserves concurrent revision", func(t *testing.T) {
		db, media, codec, rev, actor := setupExecuteFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		originalMedia, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		originalSidecar, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		service := metadata.NewService(db, codec)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		codec.onWriteSuccess = func(path string, target metadata.WriteTargetKind) {
			if target == metadata.WriteTargetEmbedded {
				require.NoError(t, db.Model(&models.MediaMetadata{}).
					Where("media_id = ?", media.ID).
					UpdateColumn("revision", gorm.Expr("revision + 1")).Error)
			}
		}

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorIs(t, err, metadata.ErrRevisionConflict)

		ledger := latestWriteBack(t, db, media.ID)
		require.Equal(t, "rolled_back", ledger.Status)
		require.Empty(t, ledger.RollbackError)
		require.Contains(t, ledger.Error, metadata.ErrRevisionConflict.Error())
		state := loadMetadataState(t, db, media.ID)
		require.Equal(t, rev+1, state.Revision)
		require.Equal(t, models.MetadataSyncDBAhead, state.SyncStatus)
		require.NotEqual(t, models.MetadataSyncWriteFailed, state.SyncStatus)
		mediaAfter, err := os.ReadFile(media.Path)
		require.NoError(t, err)
		require.Equal(t, originalMedia, mediaAfter)
		sidecarAfter, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		require.Equal(t, originalSidecar, sidecarAfter)
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
		runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rolled_back")
	})
}

func TestExecuteWriteBackBackupFailureLeavesOriginals(t *testing.T) {
	db, media, codec, rev, _ := setupDiffFixture(t)
	actor := createExecuteUser(t, db, false)
	blockerFile := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(blockerFile, []byte("x"), 0o600))
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", blockerFile)
	originalMedia, err := os.ReadFile(media.Path)
	require.NoError(t, err)
	beforeState := loadMetadataState(t, db, media.ID)

	service := metadata.NewService(db, codec)
	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	require.True(t, plan.CanExecute)

	_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
	require.Error(t, err)

	ledger := latestWriteBack(t, db, media.ID)
	require.Equal(t, "failed", ledger.Status)
	require.NotEmpty(t, ledger.Error)
	require.Empty(t, ledger.RollbackError)
	require.NotNil(t, ledger.FinishedAt)
	require.Empty(t, ledger.ManifestPath)
	mediaAfter, err := os.ReadFile(media.Path)
	require.NoError(t, err)
	require.Equal(t, originalMedia, mediaAfter)
	require.NoFileExists(t, media.Path+".xmp")
	afterState := loadMetadataState(t, db, media.ID)
	require.Equal(t, beforeState.SyncStatus, afterState.SyncStatus)
	require.Equal(t, beforeState.Revision, afterState.Revision)
	require.Equal(t, beforeState.LastWrittenAt, afterState.LastWrittenAt)
	runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "failed")
}

func TestExecuteWriteBackRollbackFailedSetsWriteFailed(t *testing.T) {
	db, media, codec, rev, actor := setupExecuteFixture(t)
	backupRoot := t.TempDir()
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
	originalMedia, err := os.ReadFile(media.Path)
	require.NoError(t, err)
	service := metadata.NewService(db, codec)
	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	codec.onWrite = func(path string, target metadata.WriteTargetKind) error {
		if target != metadata.WriteTargetEmbedded {
			return nil
		}
		walkErr := filepath.WalkDir(backupRoot, func(currentPath string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if strings.HasPrefix(entry.Name(), "embedded") {
				return os.Remove(currentPath)
			}
			return nil
		})
		require.NoError(t, walkErr)
		return errors.New("embedded write failed after backup deletion")
	}

	_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
	require.ErrorContains(t, err, "embedded write failed after backup deletion")

	ledger := latestWriteBack(t, db, media.ID)
	require.Equal(t, "rollback_failed", ledger.Status)
	require.NotEmpty(t, ledger.RollbackError)
	require.Contains(t, ledger.Error, "embedded write failed after backup deletion")
	require.NotNil(t, ledger.FinishedAt)
	require.NotEmpty(t, ledger.BackupDir)
	require.NotEmpty(t, ledger.ManifestPath)
	require.FileExists(t, ledger.ManifestPath)
	require.Equal(t, models.MetadataSyncWriteFailed, loadMetadataState(t, db, media.ID).SyncStatus)
	mediaAfter, err := os.ReadFile(media.Path)
	require.NoError(t, err)
	require.Equal(t, originalMedia, mediaAfter)
	assertNoWriteBackTemps(t, filepath.Dir(media.Path))
	runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rollback_failed")
}

type failingFinalReadCodec struct {
	*fakeWriteCodec
	failOnCall int
	calls      int
}

func (c *failingFinalReadCodec) ReadSources(mediaPath string) (metadata.ImportSources, error) {
	c.calls++
	if c.calls == c.failOnCall {
		return metadata.ImportSources{}, errors.New("final read failed after sidecar write")
	}
	return c.fakeWriteCodec.ReadSources(mediaPath)
}

func TestExecuteWriteBackSkipPNGWebPAndEmptyValues(t *testing.T) {
	t.Run("unsupported embedded without sidecar is blocked", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		newPath := renameWriteBackMedia(t, db, media, ".cr3")
		writeFakeEnvelopeFile(t, newPath, fakeEnvelope{
			Kind: "embedded", Preserved: "raw-keep", Tags: []string{}, IPTCSupported: true,
		})
		actor := createExecuteUser(t, db, false)
		service := metadata.NewService(db, codec)
		require.NoError(t, service.SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision
		_, err := metadata.SetTagsTx(db, media, actor.ID, rev, []string{"alpha"})
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision

		embeddedBefore, err := os.ReadFile(newPath)
		require.NoError(t, err)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "embedded_write_skipped", plan.Blockers[0].Code)

		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorIs(t, err, metadata.ErrWriteBackBlocked)
		require.Empty(t, listWriteBacks(t, db, media.ID))
		require.NoFileExists(t, newPath+".xmp")
		embeddedAfter, err := os.ReadFile(newPath)
		require.NoError(t, err)
		require.Equal(t, embeddedBefore, embeddedAfter)
		assertNoWriteBackTemps(t, filepath.Dir(newPath))
	})

	t.Run("failure after existing sidecar update restores sidecar and leaves embedded untouched", func(t *testing.T) {
		db, media, baseCodec := newWriteBackFixture(t)
		backupRoot := t.TempDir()
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", backupRoot)
		newPath := renameWriteBackMedia(t, db, media, ".cr3")
		writeFakeEnvelopeFile(t, newPath, fakeEnvelope{
			Kind: "embedded", Preserved: "raw-keep", Tags: []string{}, IPTCSupported: true,
		})
		writeFakeEnvelopeFile(t, newPath+".xmp", fakeEnvelope{
			Kind: "sidecar", Preserved: "side-keep", Tags: []string{},
		})
		actor := createExecuteUser(t, db, false)
		codec := &failingFinalReadCodec{fakeWriteCodec: baseCodec}
		service := metadata.NewService(db, codec)
		require.NoError(t, service.SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision
		_, err := metadata.SetTagsTx(db, media, actor.ID, rev, []string{"alpha"})
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision

		embeddedBefore, err := os.ReadFile(newPath)
		require.NoError(t, err)
		sidecarBefore, err := os.ReadFile(newPath + ".xmp")
		require.NoError(t, err)
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)

		codec.failOnCall = codec.calls + 2
		_, err = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.ErrorContains(t, err, "final read failed after sidecar write")

		ledger := latestWriteBack(t, db, media.ID)
		require.Equal(t, "rolled_back", ledger.Status)
		require.Empty(t, ledger.RollbackError)
		sidecarAfter, err := os.ReadFile(newPath + ".xmp")
		require.NoError(t, err)
		require.Equal(t, sidecarBefore, sidecarAfter)
		embeddedAfter, err := os.ReadFile(newPath)
		require.NoError(t, err)
		require.Equal(t, embeddedBefore, embeddedAfter)
		assertNoWriteBackTemps(t, filepath.Dir(newPath))
		runMetadataWriteBackAuditChecks(t, db, media.ID, "failure", "rolled_back")
	})

	t.Run("png writes without IPTC and verification accepts absent IPTC", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
		renameWriteBackMedia(t, db, media, ".png")
		actor := createExecuteUser(t, db, false)
		service := metadata.NewService(db, codec)
		require.NoError(t, service.SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision
		_, err := metadata.SetTagsTx(db, media, actor.ID, rev, []string{"tag"})
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision

		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.Len(t, plan.Warnings, 1)
		require.Equal(t, "embedded_iptc_skipped", plan.Warnings[0].Code)

		result, err := service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.NoError(t, err)
		require.Equal(t, "succeeded", result.Status)
		require.Equal(t, "in_sync", result.Metadata.SyncStatus)

		embeddedEnvelope := readFakeEnvelopeFile(t, media.Path)
		require.Equal(t, []string{"tag"}, embeddedEnvelope.Tags)
		require.Empty(t, embeddedEnvelope.IPTC)
		sources, err := codec.ReadSources(media.Path)
		require.NoError(t, err)
		require.Equal(t, []string{"tag"}, sources.EmbeddedXMP.Tags)
		require.Empty(t, sources.EmbeddedIPTC.Tags)
		require.Empty(t, sources.SidecarXMP.Tags)
		ledger := loadWriteBackLedger(t, db, result.LedgerID)
		manifest := readWriteBackManifest(t, ledger.ManifestPath)
		require.Len(t, manifest.Files, 1)
		require.Equal(t, "embedded", manifest.Files[0].Role)
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
	})

	t.Run("empty canonical tags and descriptions clear fields", func(t *testing.T) {
		db, media := newMetadataRepositoryTest(t)
		t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
		codec := &fakeWriteCodec{}
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"old"},
			Descriptions:  []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
			IPTC:          []string{"old"},
			EXIF:          "Old",
			IPTCSupported: true,
		})
		writeFakeEnvelopeFile(t, media.Path+".xmp", fakeEnvelope{
			Kind: "sidecar", Preserved: "side-keep", Tags: []string{"old"},
			Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
		})
		actor := createExecuteUser(t, db, false)
		service := metadata.NewService(db, codec)
		require.NoError(t, service.SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision
		_, err := metadata.SetTagsTx(db, media, actor.ID, rev, []string{})
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision
		_, err = metadata.DeleteDescriptionTx(db, media, actor.ID, rev, metadata.LanguageDefault)
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision

		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		result, err := service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
		require.NoError(t, err)
		require.Equal(t, "succeeded", result.Status)
		require.Equal(t, "in_sync", result.Metadata.SyncStatus)

		embeddedEnvelope := readFakeEnvelopeFile(t, media.Path)
		require.Empty(t, embeddedEnvelope.Tags)
		require.Empty(t, embeddedEnvelope.Descriptions)
		require.Empty(t, embeddedEnvelope.IPTC)
		require.Empty(t, embeddedEnvelope.EXIF)
		require.Equal(t, "keep", embeddedEnvelope.Preserved)

		rawSidecar, err := os.ReadFile(media.Path + ".xmp")
		require.NoError(t, err)
		sidecarSnapshot, err := metadata.ParseXMP(rawSidecar, metadata.SourceSidecarXMP)
		require.NoError(t, err)
		require.Empty(t, sidecarSnapshot.Tags)
		require.Empty(t, sidecarSnapshot.Descriptions)
		assertNoWriteBackTemps(t, filepath.Dir(media.Path))
	})
}

func TestExecuteWriteBackSerializesWithSyncMedia(t *testing.T) {
	db, media, codec, rev, actor := setupExecuteFixture(t)
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", t.TempDir())
	service := metadata.NewService(db, codec)
	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)

	codec.blockWrite = make(chan struct{})
	codec.writeStarted = make(chan string, 2)
	execDone := make(chan struct{})
	var execResult *metadata.WriteBackResult
	var execErr error
	go func() {
		defer close(execDone)
		execResult, execErr = service.ExecuteWriteBack(context.Background(), media, actor.ID, rev, plan.Fingerprint, false)
	}()

	select {
	case started := <-codec.writeStarted:
		require.NotEmpty(t, started)
	case <-time.After(5 * time.Second):
		t.Fatal("execute did not reach WriteFile")
	}
	readsBeforeSync := len(codec.readCalls())
	syncDone := make(chan error, 1)
	go func() {
		syncDone <- service.SyncMedia(context.Background(), media)
	}()
	time.Sleep(150 * time.Millisecond)
	require.Equal(t, readsBeforeSync, len(codec.readCalls()), "SyncMedia must wait for ExecuteWriteBack lock")
	select {
	case syncErr := <-syncDone:
		t.Fatalf("SyncMedia finished while ExecuteWriteBack was blocked: %v", syncErr)
	default:
	}
	close(codec.blockWrite)

	select {
	case <-execDone:
	case <-time.After(5 * time.Second):
		t.Fatal("ExecuteWriteBack did not finish")
	}
	require.NoError(t, execErr)
	require.Equal(t, "succeeded", execResult.Status)
	select {
	case syncErr := <-syncDone:
		require.NoError(t, syncErr)
	case <-time.After(5 * time.Second):
		t.Fatal("SyncMedia did not finish")
	}

	require.Greater(t, len(codec.readCalls()), readsBeforeSync)
	sources, err := codec.ReadSources(media.Path)
	require.NoError(t, err)
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sources.EmbeddedXMP.Tags)
	require.Equal(t, []string{"TOP-SECRET-TAG-MARKER", "alpha"}, sources.SidecarXMP.Tags)
	state := loadMetadataState(t, db, media.ID)
	require.Equal(t, models.MetadataSyncInSync, state.SyncStatus)
	require.Equal(t, rev, state.Revision)
	for _, conflict := range loadMetadataConflicts(t, db, media.ID) {
		require.True(t, conflict.Resolved, "unexpected open conflict after serialized write-back/sync")
	}
	assertNoWriteBackTemps(t, filepath.Dir(media.Path))
}
