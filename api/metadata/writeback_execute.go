package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

const (
	writeBackLedgerRunning        = "running"
	writeBackLedgerSucceeded      = "succeeded"
	writeBackLedgerFailed         = "failed"
	writeBackLedgerRolledBack     = "rolled_back"
	writeBackLedgerRollbackFailed = "rollback_failed"
)

type writeBackManifest struct {
	Version     int                      `json:"version"`
	MediaID     int                      `json:"media_id"`
	WritebackID uint                     `json:"writeback_id"`
	CreatedAt   string                   `json:"created_at"`
	Files       []writeBackManifestEntry `json:"files"`
}

type writeBackManifestEntry struct {
	Role         string `json:"role"`
	OriginalPath string `json:"original_path"`
	BackupFile   string `json:"backup_file"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Existed      bool   `json:"existed"`
	Mode         uint32 `json:"mode"`
}

type writeBackLedgerTarget struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	Path   string `json:"path"`
}

type writeBackTempTracker struct {
	paths []string
}

func (t *writeBackTempTracker) track(path string) {
	t.paths = append(t.paths, path)
}

func (t *writeBackTempTracker) cleanup() error {
	var failures []string
	for _, path := range t.paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, fmt.Sprintf("%s: %v", filepath.Base(path), err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func (s *Service) ExecuteWriteBack(ctx context.Context, media *models.Media, actorUserID int, expectedRevision int, fingerprint string, overwriteExternal bool) (*WriteBackResult, error) {
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
	}
	writeCodec, ok := s.codec.(MetadataWriteCodec)
	if !ok {
		return nil, ErrWriteBackCodecUnsupported
	}
	if ctx == nil {
		ctx = context.Background()
	}

	unlock := lockMedia(media.ID)
	defer unlock()

	state, err := s.planWriteBackLocked(ctx, media, expectedRevision)
	if err != nil {
		return nil, err
	}
	plan := state.Plan
	if plan.Fingerprint != fingerprint {
		return nil, ErrWriteBackPlanStale
	}
	if len(plan.Blockers) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrWriteBackBlocked, plan.Blockers[0].Message)
	}
	if plan.RequiresExternalOverwrite && !overwriteExternal {
		return nil, ErrExternalOverwriteRequired
	}

	now := time.Now().UTC()
	targetsJSON, err := json.Marshal(ledgerTargetsFromPlan(plan))
	if err != nil {
		return nil, fmt.Errorf("encode metadata write-back targets: %w", err)
	}
	userID := actorUserID
	ledger := &models.MediaMetadataWriteback{
		MediaID:           media.ID,
		UserID:            &userID,
		Status:            writeBackLedgerRunning,
		Revision:          expectedRevision,
		Fingerprint:       fingerprint,
		OverwriteExternal: overwriteExternal,
		Targets:           string(targetsJSON),
		StartedAt:         now,
	}
	if err := s.db.WithContext(ctx).Create(ledger).Error; err != nil {
		return nil, fmt.Errorf("create metadata write-back ledger: %w", err)
	}

	manifest, backupDir, err := s.prepareWriteBackBackup(ctx, media, state, ledger, now)
	if err != nil {
		return nil, s.markWriteBackFailed(ctx, media.ID, actorUserID, expectedRevision, overwriteExternal, plan, ledger, err)
	}

	payload := WritePayload{
		Tags:         append([]string{}, state.Canonical.Tags...),
		Descriptions: append([]Description{}, state.Canonical.Descriptions...),
	}
	tracker := &writeBackTempTracker{}
	finalSources, err := s.writeAndVerifyTargets(media, state, writeCodec, uint(ledger.ID), payload, tracker)
	if err != nil {
		return nil, s.handleWriteBackFailure(ctx, media, actorUserID, expectedRevision, overwriteExternal, plan, ledger, manifest, backupDir, tracker, err)
	}

	view, err := s.finalizeWriteBack(ctx, media, state, plan, ledger, finalSources, actorUserID, expectedRevision, overwriteExternal)
	if err != nil {
		return nil, s.handleWriteBackFailure(ctx, media, actorUserID, expectedRevision, overwriteExternal, plan, ledger, manifest, backupDir, tracker, err)
	}

	return &WriteBackResult{
		LedgerID:     uint(ledger.ID),
		Status:       writeBackLedgerSucceeded,
		ManifestPath: ledger.ManifestPath,
		Metadata:     view,
	}, nil
}

func ledgerTargetsFromPlan(plan *WriteBackPlan) []writeBackLedgerTarget {
	targets := make([]writeBackLedgerTarget, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		targets = append(targets, writeBackLedgerTarget{
			Kind:   target.Kind,
			Action: target.Action,
			Path:   target.Path,
		})
	}
	return targets
}

func findWriteBackTarget(plan *WriteBackPlan, kind WriteTargetKind) (WriteBackTarget, bool) {
	for _, target := range plan.Targets {
		if target.Kind == string(kind) {
			return target, true
		}
	}
	return WriteBackTarget{}, false
}

func writeBackTargetAction(plan *WriteBackPlan, kind WriteTargetKind) string {
	target, ok := findWriteBackTarget(plan, kind)
	if !ok {
		return ""
	}
	return target.Action
}

func (s *Service) prepareWriteBackBackup(ctx context.Context, media *models.Media, state *writeBackPlanState, ledger *models.MediaMetadataWriteback, now time.Time) (*writeBackManifest, string, error) {
	backupRoot, err := MetadataBackupRoot()
	if err != nil {
		return nil, "", err
	}
	backupDir := filepath.Join(
		backupRoot,
		fmt.Sprintf("media-%d", media.ID),
		fmt.Sprintf("%s-%d", now.UTC().Format("20060102T150405Z"), ledger.ID),
	)
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		return nil, "", fmt.Errorf("create metadata backup directory: %w", err)
	}

	manifest := &writeBackManifest{
		Version:     1,
		MediaID:     media.ID,
		WritebackID: uint(ledger.ID),
		CreatedAt:   now.UTC().Format(time.RFC3339),
		Files:       []writeBackManifestEntry{},
	}

	for _, target := range state.Plan.Targets {
		if target.Action == writeBackActionSkip {
			continue
		}
		switch target.Kind {
		case string(WriteTargetEmbedded):
			if target.Action != writeBackActionUpdate {
				return nil, "", fmt.Errorf("unsupported embedded write-back action %q", target.Action)
			}
			info, err := os.Stat(target.Path)
			if err != nil {
				return nil, "", fmt.Errorf("stat embedded target: %w", err)
			}
			mode := info.Mode().Perm()
			backupFile := "embedded" + filepath.Ext(target.Path)
			entry, err := backupWriteBackTarget(target.Path, filepath.Join(backupDir, backupFile), backupFile, "embedded", mode, state.MediaHash)
			if err != nil {
				return nil, "", err
			}
			manifest.Files = append(manifest.Files, entry)
		case string(WriteTargetSidecar):
			switch target.Action {
			case writeBackActionUpdate:
				info, err := os.Stat(target.Path)
				if err != nil {
					return nil, "", fmt.Errorf("stat sidecar target: %w", err)
				}
				mode := info.Mode().Perm()
				backupFile := "sidecar.xmp"
				entry, err := backupWriteBackTarget(target.Path, filepath.Join(backupDir, backupFile), backupFile, "sidecar", mode, state.SidecarHash)
				if err != nil {
					return nil, "", err
				}
				manifest.Files = append(manifest.Files, entry)
			default:
				return nil, "", fmt.Errorf("unsupported sidecar write-back action %q", target.Action)
			}
		default:
			return nil, "", fmt.Errorf("unsupported write-back target kind %q", target.Kind)
		}
	}

	manifestPath := filepath.Join(backupDir, "manifest.json")
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, "", fmt.Errorf("encode metadata write-back manifest: %w", err)
	}
	if err := writeManifestAtomic(manifestPath, backupDir, ledger.ID, data); err != nil {
		return nil, "", fmt.Errorf("write metadata write-back manifest: %w", err)
	}

	if err := s.db.WithContext(ctx).Model(&models.MediaMetadataWriteback{}).
		Where("id = ?", ledger.ID).
		Updates(map[string]any{
			"backup_dir":    backupDir,
			"manifest_path": manifestPath,
		}).Error; err != nil {
		return nil, "", fmt.Errorf("update metadata write-back ledger backup paths: %w", err)
	}
	ledger.BackupDir = backupDir
	ledger.ManifestPath = manifestPath

	return manifest, backupDir, nil
}

func backupWriteBackTarget(sourcePath, backupPath, backupFile, role string, mode os.FileMode, expectedHash string) (writeBackManifestEntry, error) {
	if err := copyFileExclusive(backupPath, sourcePath, mode); err != nil {
		return writeBackManifestEntry{}, fmt.Errorf("backup %s target: %w", role, err)
	}
	copyHash, err := hashFileSHA256(backupPath)
	if err != nil {
		return writeBackManifestEntry{}, fmt.Errorf("hash %s backup: %w", role, err)
	}
	if copyHash != expectedHash {
		return writeBackManifestEntry{}, fmt.Errorf("backup %s hash mismatch", role)
	}
	info, err := os.Stat(backupPath)
	if err != nil {
		return writeBackManifestEntry{}, fmt.Errorf("stat %s backup: %w", role, err)
	}
	return writeBackManifestEntry{
		Role:         role,
		OriginalPath: sourcePath,
		BackupFile:   backupFile,
		SHA256:       copyHash,
		Size:         info.Size(),
		Existed:      true,
		Mode:         uint32(mode.Perm()),
	}, nil
}

func copyFileExclusive(dst, src string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	if err := os.Chmod(dst, mode); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

func writeManifestAtomic(manifestPath, dir string, ledgerID int, data []byte) error {
	tempPath := filepath.Join(dir, fmt.Sprintf(".manifest.json.tmp-%d", ledgerID))
	file, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		_ = os.Remove(tempPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return closeErr
	}
	if err := os.Rename(tempPath, manifestPath); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

func createTempWithRetry(targetPath string, ledgerID uint, role, marker string, mode os.FileMode) (*os.File, string, error) {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	prefix := fmt.Sprintf(".%s.%s-%d-%s", stem, marker, ledgerID, role)

	for attempt := 0; attempt < 1000; attempt++ {
		suffix := ""
		if attempt > 0 {
			suffix = fmt.Sprintf("-%d", attempt)
		}
		path := filepath.Join(dir, prefix+suffix+ext)
		file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		if err == nil {
			return file, path, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("could not allocate temporary file next to %s", filepath.Base(targetPath))
}

func stageCopyTemp(targetPath string, ledgerID uint, role string, mode os.FileMode, tracker *writeBackTempTracker) (string, error) {
	file, tempPath, err := createTempWithRetry(targetPath, ledgerID, role, "amwrite", mode)
	if err != nil {
		return "", err
	}
	tracker.track(tempPath)

	source, err := os.Open(targetPath)
	if err != nil {
		_ = file.Close()
		return "", err
	}
	_, copyErr := io.Copy(file, source)
	sourceCloseErr := source.Close()
	closeErr := file.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if sourceCloseErr != nil {
		return "", sourceCloseErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := os.Chmod(tempPath, mode); err != nil {
		return "", err
	}
	return tempPath, nil
}

func (s *Service) writeAndVerifyTargets(media *models.Media, state *writeBackPlanState, writeCodec MetadataWriteCodec, ledgerID uint, payload WritePayload, tracker *writeBackTempTracker) (ImportSources, error) {
	sidecarWritten := false
	embeddedWritten := false

	if target, ok := findWriteBackTarget(state.Plan, WriteTargetSidecar); ok && target.Action != writeBackActionSkip {
		if target.Action != writeBackActionUpdate {
			return ImportSources{}, fmt.Errorf("unsupported sidecar write-back action %q", target.Action)
		}
		info, err := os.Stat(target.Path)
		if err != nil {
			return ImportSources{}, fmt.Errorf("stat sidecar target: %w", err)
		}
		mode := info.Mode().Perm()
		tempPath, err := stageCopyTemp(target.Path, ledgerID, "sidecar", mode, tracker)
		if err != nil {
			return ImportSources{}, fmt.Errorf("prepare sidecar temp: %w", err)
		}
		if err := writeCodec.WriteFile(tempPath, WriteTargetSidecar, payload); err != nil {
			return ImportSources{}, fmt.Errorf("write sidecar: %w", err)
		}
		if err := os.Chmod(tempPath, mode); err != nil {
			return ImportSources{}, fmt.Errorf("preserve sidecar mode: %w", err)
		}
		if err := verifySidecarFile(tempPath, state.Canonical); err != nil {
			return ImportSources{}, err
		}
		if err := os.Rename(tempPath, target.Path); err != nil {
			return ImportSources{}, fmt.Errorf("replace sidecar: %w", err)
		}
		sidecarWritten = true
	}

	if target, ok := findWriteBackTarget(state.Plan, WriteTargetEmbedded); ok && target.Action != writeBackActionSkip {
		if target.Action != writeBackActionUpdate {
			return ImportSources{}, fmt.Errorf("unsupported embedded write-back action %q", target.Action)
		}
		info, err := os.Stat(target.Path)
		if err != nil {
			return ImportSources{}, fmt.Errorf("stat embedded target: %w", err)
		}
		mode := info.Mode().Perm()
		tempPath, err := stageCopyTemp(target.Path, ledgerID, "embedded", mode, tracker)
		if err != nil {
			return ImportSources{}, fmt.Errorf("prepare embedded temp: %w", err)
		}
		if err := writeCodec.WriteFile(tempPath, WriteTargetEmbedded, payload); err != nil {
			return ImportSources{}, fmt.Errorf("write embedded: %w", err)
		}
		if err := os.Chmod(tempPath, mode); err != nil {
			return ImportSources{}, fmt.Errorf("preserve embedded mode: %w", err)
		}
		sources, err := s.codec.ReadSources(tempPath)
		if err != nil {
			return ImportSources{}, fmt.Errorf("metadata write-back verification failed: read embedded temp: %w", err)
		}
		if err := verifyEmbeddedSources(sources, state.Canonical, state.Capabilities); err != nil {
			return ImportSources{}, err
		}
		if err := os.Rename(tempPath, target.Path); err != nil {
			return ImportSources{}, fmt.Errorf("replace embedded file: %w", err)
		}
		embeddedWritten = true
	}

	finalSources, err := s.codec.ReadSources(media.Path)
	if err != nil {
		return ImportSources{}, fmt.Errorf("metadata write-back final verification failed: %w", err)
	}
	if sidecarWritten {
		if err := verifyXMPNormalized(finalSources.SidecarXMP, state.Canonical, "sidecar XMP"); err != nil {
			return ImportSources{}, err
		}
	}
	if embeddedWritten {
		if err := verifyEmbeddedSources(finalSources, state.Canonical, state.Capabilities); err != nil {
			return ImportSources{}, err
		}
	}
	return finalSources, nil
}

func verifySidecarFile(path string, canonical CanonicalMetadata) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("metadata write-back verification failed: read sidecar: %w", err)
	}
	snapshot, err := ParseXMP(data, SourceSidecarXMP)
	if err != nil {
		return fmt.Errorf("metadata write-back verification failed: parse sidecar XMP: %w", err)
	}
	normalized := NormalizeSource(snapshot)
	return verifyXMPNormalized(normalized, canonical, "sidecar XMP")
}

func verifyEmbeddedSources(sources ImportSources, canonical CanonicalMetadata, caps EmbeddedCapabilities) error {
	if caps.XMP {
		if err := verifyXMPNormalized(sources.EmbeddedXMP, canonical, "embedded XMP"); err != nil {
			return err
		}
	}
	if caps.IPTC {
		if !equalStringSets(sources.EmbeddedIPTC.Tags, canonical.Tags) {
			return fmt.Errorf("metadata write-back verification failed: embedded IPTC tags mismatch")
		}
	}
	if caps.EXIF {
		got := exifDescriptionFallback(sources.EmbeddedEXIF.Descriptions)
		want := exifDescriptionFallback(canonical.Descriptions)
		if got != want {
			return fmt.Errorf("metadata write-back verification failed: embedded EXIF description mismatch: got %q, want %q", got, want)
		}
	}
	return nil
}

func verifyXMPNormalized(normalized NormalizedSource, canonical CanonicalMetadata, label string) error {
	if len(normalized.Duplicates) > 0 {
		return fmt.Errorf("metadata write-back verification failed: %s contains duplicate languages", label)
	}
	if !equalStringSets(normalized.Tags, canonical.Tags) {
		return fmt.Errorf("metadata write-back verification failed: %s tags mismatch", label)
	}
	if !equalDescriptionMaps(normalized.Descriptions, canonical.Descriptions) {
		return fmt.Errorf("metadata write-back verification failed: %s descriptions mismatch", label)
	}
	return nil
}

func (s *Service) finalizeWriteBack(ctx context.Context, media *models.Media, state *writeBackPlanState, plan *WriteBackPlan, ledger *models.MediaMetadataWriteback, finalSources ImportSources, actorUserID, expectedRevision int, overwriteExternal bool) (*models.MetadataView, error) {
	var view *models.MetadataView
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		meta, isNew, err := loadEditableMetadata(tx, media.ID)
		if err != nil {
			return err
		}
		if isNew || meta.Revision != expectedRevision {
			return ErrRevisionConflict
		}
		now := time.Now().UTC()

		if sidecarTarget, ok := findWriteBackTarget(plan, WriteTargetSidecar); ok && sidecarTarget.Action != writeBackActionSkip {
			snapshot := finalSources.SidecarXMP.Snapshot()
			snapshot.Source = SourceSidecarXMP
			if err := upsertSourceBaseline(tx, media.ID, SourceSidecarXMP, snapshot, now); err != nil {
				return err
			}
		}
		if writeBackTargetAction(plan, WriteTargetEmbedded) != writeBackActionSkip {
			if state.Capabilities.XMP {
				snapshot := finalSources.EmbeddedXMP.Snapshot()
				snapshot.Source = SourceEmbeddedXMP
				if err := upsertSourceBaseline(tx, media.ID, SourceEmbeddedXMP, snapshot, now); err != nil {
					return err
				}
			}
			if state.Capabilities.IPTC {
				snapshot := finalSources.EmbeddedIPTC.Snapshot()
				snapshot.Source = SourceEmbeddedIPTC
				if err := upsertSourceBaseline(tx, media.ID, SourceEmbeddedIPTC, snapshot, now); err != nil {
					return err
				}
			}
			if state.Capabilities.EXIF {
				snapshot := finalSources.EmbeddedEXIF.Snapshot()
				snapshot.Source = SourceEmbeddedEXIF
				if err := upsertSourceBaseline(tx, media.ID, SourceEmbeddedEXIF, snapshot, now); err != nil {
					return err
				}
			}
		}

		if overwriteExternal {
			if err := tx.Model(&models.MediaMetadataConflict{}).
				Where("media_id = ? AND resolved = ? AND reason = ?", media.ID, false, ConflictReasonExternalChange).
				Updates(map[string]any{
					"resolved":            true,
					"resolution_rule":     ResolutionRuleExplicitWriteBack,
					"resolved_by_user_id": actorUserID,
					"resolved_at":         now,
				}).Error; err != nil {
				return fmt.Errorf("resolve external metadata conflicts for media %d: %w", media.ID, err)
			}
		}

		baselines, err := loadSourceBaselines(tx, media.ID)
		if err != nil {
			return err
		}
		tags, descriptions, err := loadCanonicalMetadata(tx, media.ID)
		if err != nil {
			return err
		}
		syncResult := EvaluateSync(SyncInput{
			Current:          finalSources,
			Baselines:        baselines,
			Canonical:        CanonicalMetadata{Tags: tags, Descriptions: descriptions},
			WriteFailed:      false,
			HasOpenConflicts: false,
		})

		result := tx.Model(&models.MediaMetadata{}).
			Where("media_id = ? AND revision = ?", media.ID, expectedRevision).
			Updates(map[string]any{
				"sync_status":     string(syncResult.Status),
				"last_written_at": now,
				"last_checked_at": now,
			})
		if result.Error != nil {
			return fmt.Errorf("update metadata write state for media %d: %w", media.ID, result.Error)
		}
		if result.RowsAffected != 1 {
			return ErrRevisionConflict
		}

		if err := tx.Model(&models.MediaMetadataWriteback{}).
			Where("id = ?", ledger.ID).
			Updates(map[string]any{
				"status":      writeBackLedgerSucceeded,
				"finished_at": now,
				"error":       "",
			}).Error; err != nil {
			return fmt.Errorf("finalize metadata write-back ledger: %w", err)
		}

		if err := recordWriteBackAudit(tx, actorUserID, media.ID, plan, uint(ledger.ID), expectedRevision, overwriteExternal, "success", writeBackLedgerSucceeded); err != nil {
			return err
		}

		view, err = LoadMetadataView(tx, media.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (s *Service) markWriteBackFailed(ctx context.Context, mediaID, actorUserID, expectedRevision int, overwriteExternal bool, plan *WriteBackPlan, ledger *models.MediaMetadataWriteback, cause error) error {
	finished := time.Now().UTC()
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.MediaMetadataWriteback{}).
			Where("id = ?", ledger.ID).
			Updates(map[string]any{
				"status":      writeBackLedgerFailed,
				"error":       cause.Error(),
				"finished_at": finished,
			}).Error; err != nil {
			return err
		}
		return recordWriteBackAudit(tx, actorUserID, mediaID, plan, uint(ledger.ID), expectedRevision, overwriteExternal, "failure", writeBackLedgerFailed)
	})
	if txErr != nil {
		return fmt.Errorf("%w (record write-back failure: %v)", cause, txErr)
	}
	return cause
}

func (s *Service) handleWriteBackFailure(ctx context.Context, media *models.Media, actorUserID, expectedRevision int, overwriteExternal bool, plan *WriteBackPlan, ledger *models.MediaMetadataWriteback, manifest *writeBackManifest, backupDir string, tracker *writeBackTempTracker, cause error) error {
	rollbackErr := rollbackManifest(manifest, backupDir, uint(ledger.ID), tracker)
	if rollbackErr != nil {
		return s.finishRollback(ctx, media.ID, actorUserID, expectedRevision, overwriteExternal, plan, ledger, cause, writeBackLedgerRollbackFailed, rollbackErr.Error(), nil)
	}

	restoredSources, readErr := s.codec.ReadSources(media.Path)
	if readErr != nil {
		rollbackMessage := fmt.Sprintf("read restored metadata sources: %v", readErr)
		return s.finishRollback(ctx, media.ID, actorUserID, expectedRevision, overwriteExternal, plan, ledger, cause, writeBackLedgerRollbackFailed, rollbackMessage, nil)
	}
	return s.finishRollback(ctx, media.ID, actorUserID, expectedRevision, overwriteExternal, plan, ledger, cause, writeBackLedgerRolledBack, "", &restoredSources)
}

func rollbackManifest(manifest *writeBackManifest, backupDir string, ledgerID uint, tracker *writeBackTempTracker) error {
	var failures []string
	if manifest != nil {
		for _, entry := range manifest.Files {
			if err := restoreManifestEntry(entry, backupDir, ledgerID, tracker); err != nil {
				failures = append(failures, fmt.Sprintf("restore %s target: %v", entry.Role, err))
			}
		}
	}
	if err := tracker.cleanup(); err != nil {
		failures = append(failures, fmt.Sprintf("remove temporary files: %v", err))
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func restoreManifestEntry(entry writeBackManifestEntry, backupDir string, ledgerID uint, tracker *writeBackTempTracker) error {
	if entry.BackupFile == "" {
		return fmt.Errorf("backup file is missing from manifest")
	}
	backup, err := os.Open(filepath.Join(backupDir, entry.BackupFile))
	if err != nil {
		return err
	}
	defer backup.Close()

	mode := os.FileMode(entry.Mode).Perm()
	file, tempPath, err := createTempWithRetry(entry.OriginalPath, ledgerID, entry.Role, "amrollback", mode)
	if err != nil {
		return err
	}
	tracker.track(tempPath)

	_, copyErr := io.Copy(file, backup)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(tempPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tempPath, entry.OriginalPath); err != nil {
		return err
	}
	restoredHash, err := hashFileSHA256(entry.OriginalPath)
	if err != nil {
		return err
	}
	if restoredHash != entry.SHA256 {
		return fmt.Errorf("restored file hash mismatch")
	}
	return nil
}

func (s *Service) finishRollback(ctx context.Context, mediaID, actorUserID, expectedRevision int, overwriteExternal bool, plan *WriteBackPlan, ledger *models.MediaMetadataWriteback, originalErr error, status, rollbackText string, restoredSources *ImportSources) error {
	finished := time.Now().UTC()
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.MediaMetadataWriteback{}).
			Where("id = ?", ledger.ID).
			Updates(map[string]any{
				"status":         status,
				"error":          originalErr.Error(),
				"rollback_error": rollbackText,
				"finished_at":    finished,
			}).Error; err != nil {
			return err
		}

		if status == writeBackLedgerRolledBack && restoredSources != nil {
			baselines, err := loadSourceBaselines(tx, mediaID)
			if err != nil {
				return err
			}
			tags, descriptions, err := loadCanonicalMetadata(tx, mediaID)
			if err != nil {
				return err
			}
			conflicts, err := loadConflicts(tx, mediaID)
			if err != nil {
				return err
			}
			hasOpenNonExternal := false
			for _, conflict := range conflicts {
				if !conflict.Resolved && conflict.Reason != ConflictReasonExternalChange {
					hasOpenNonExternal = true
					break
				}
			}
			syncResult := EvaluateSync(SyncInput{
				Current:          *restoredSources,
				Baselines:        baselines,
				Canonical:        CanonicalMetadata{Tags: tags, Descriptions: descriptions},
				WriteFailed:      false,
				HasOpenConflicts: hasOpenNonExternal,
			})
			if err := tx.Model(&models.MediaMetadata{}).
				Where("media_id = ?", mediaID).
				UpdateColumn("sync_status", string(syncResult.Status)).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Model(&models.MediaMetadata{}).
				Where("media_id = ?", mediaID).
				UpdateColumn("sync_status", string(models.MetadataSyncWriteFailed)).Error; err != nil {
				return err
			}
		}

		return recordWriteBackAudit(tx, actorUserID, mediaID, plan, uint(ledger.ID), expectedRevision, overwriteExternal, "failure", status)
	})
	if txErr != nil {
		return fmt.Errorf("%w (record rollback state: %v)", originalErr, txErr)
	}
	return originalErr
}

func recordWriteBackAudit(tx *gorm.DB, actorUserID, mediaID int, plan *WriteBackPlan, writebackID uint, revision int, overwriteExternal bool, result, status string) error {
	var actor *models.User
	if actorUserID != 0 {
		var user models.User
		err := tx.First(&user, actorUserID).Error
		if err == nil {
			actor = &user
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("load metadata write-back audit actor: %w", err)
		}
	}

	targets := make([]map[string]string, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		targets = append(targets, map[string]string{
			"kind":   target.Kind,
			"action": target.Action,
		})
	}
	details := map[string]any{
		"media_id":             mediaID,
		"writeback_id":         writebackID,
		"revision":             revision,
		"targets":              targets,
		"overwritten_external": overwriteExternal && plan.RequiresExternalOverwrite,
		"status":               status,
	}

	targetID := mediaID
	recorder := authorization.AuditRecorder{DB: tx}
	if err := recorder.Record(tx, actor, "metadata.write_back", "media", &targetID, result, details); err != nil {
		return fmt.Errorf("record metadata write-back audit: %w", err)
	}
	if err := recorder.RecordAdminBypass(tx, actor, "media", &targetID, "metadata.write_back"); err != nil {
		return fmt.Errorf("record metadata write-back admin bypass: %w", err)
	}
	return nil
}
