package metadata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/photoview/photoview/api/graphql/models"
)

const (
	writeBackActionUpdate = "update"
	writeBackActionSkip   = "skip"

	writeBackIssueNotImported               = "not_imported"
	writeBackIssueWriteCodecUnsupported     = "write_codec_unsupported"
	writeBackIssueMediaMissing              = "media_missing"
	writeBackIssueSidecarNotRegular         = "sidecar_not_regular"
	writeBackIssueReadSourcesFailed         = "read_sources_failed"
	writeBackIssueEmbeddedWriteSkipped      = "embedded_write_skipped"
	writeBackIssueEmbeddedIPTCSkipped       = "embedded_iptc_skipped"
	writeBackIssueExternalChangeUnsupported = "external_change_unsupported"
)

type writeBackConflict struct {
	Field   string
	Lang    string
	Reason  string
	Sources []string
}

func (s *Service) PlanWriteBack(ctx context.Context, media *models.Media, expectedRevision int) (*WriteBackPlan, error) {
	if err := validateMediaForEdit(media); err != nil {
		return nil, err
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
	return state.Plan, nil
}

func (s *Service) planWriteBackLocked(ctx context.Context, media *models.Media, expectedRevision int) (*writeBackPlanState, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	db := s.db.WithContext(ctx)
	meta, isNew, err := loadEditableMetadata(db, media.ID)
	if err != nil {
		return nil, err
	}
	if meta.Revision != expectedRevision {
		return nil, ErrRevisionConflict
	}

	plan := &WriteBackPlan{
		MediaID:  media.ID,
		Revision: meta.Revision,
		Targets:  []WriteBackTarget{},
		Blockers: []WriteBackIssue{},
		Warnings: []WriteBackIssue{},
		Diff:     []WriteBackDiff{},
	}
	canonical := CanonicalMetadata{Tags: []string{}, Descriptions: []Description{}}

	if isNew || meta.Revision == 0 || meta.LastImportedAt == nil {
		plan.Blockers = append(plan.Blockers, WriteBackIssue{
			Code:    writeBackIssueNotImported,
			Message: "Metadata has not been imported for this media",
		})
		state := &writeBackPlanState{Plan: plan, Canonical: canonical}
		plan.CanExecute = false
		plan.Fingerprint = computeWriteBackFingerprint(plan, canonical, EmbeddedCapabilities{}, "", "", nil)
		return state, nil
	}

	if _, ok := s.codec.(MetadataWriteCodec); !ok {
		plan.Blockers = append(plan.Blockers, WriteBackIssue{
			Code:    writeBackIssueWriteCodecUnsupported,
			Message: "Metadata write-back codec does not support writing",
		})
	}

	tags, descriptions, err := loadCanonicalMetadata(db, media.ID)
	if err != nil {
		return nil, err
	}
	canonical = CanonicalMetadata{Tags: tags, Descriptions: descriptions}

	baselines, err := loadSourceBaselines(db, media.ID)
	if err != nil {
		return nil, err
	}
	storedConflicts, err := loadConflicts(db, media.ID)
	if err != nil {
		return nil, err
	}

	mediaHash := "<missing>"
	sidecarHash := "<missing>"
	mediaAvailable := false

	mediaInfo, statErr := os.Lstat(media.Path)
	if statErr != nil || !mediaInfo.Mode().IsRegular() {
		plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
			Code:    writeBackIssueMediaMissing,
			Message: "Media file is missing or is not a regular file",
		})
	} else {
		mediaAvailable = true
		if hash, hashErr := hashFileSHA256(media.Path); hashErr == nil {
			mediaHash = hash
		} else {
			mediaAvailable = false
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    writeBackIssueMediaMissing,
				Message: "Media file could not be read",
			})
		}
	}

	caps, capsSupported := EmbeddedWriteCapabilities(media.Path)
	embeddedTarget := WriteBackTarget{Kind: string(WriteTargetEmbedded), Path: media.Path}
	if capsSupported {
		embeddedTarget.Action = writeBackActionUpdate
		if !caps.IPTC {
			plan.Warnings = append(plan.Warnings, WriteBackIssue{
				Code:    writeBackIssueEmbeddedIPTCSkipped,
				Message: "This file format does not support IPTC Keywords; tags are written to XMP only",
			})
		}
	} else {
		embeddedTarget.Action = writeBackActionSkip
		embeddedTarget.Reason = "embedded_format_unsupported"
		caps = EmbeddedCapabilities{}
	}
	plan.Targets = append(plan.Targets, embeddedTarget)

	sidecarPath := media.Path + ".xmp"
	sidecarTarget := WriteBackTarget{Kind: string(WriteTargetSidecar), Path: sidecarPath}
	sidecarPresent := false
	sidecarInfo, sidecarErr := os.Lstat(sidecarPath)
	switch {
	case sidecarErr == nil && sidecarInfo.Mode().IsRegular():
		sidecarPresent = true
		sidecarTarget.Action = writeBackActionUpdate
		if hash, hashErr := hashFileSHA256(sidecarPath); hashErr == nil {
			sidecarHash = hash
		} else {
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    writeBackIssueMediaMissing,
				Message: "Metadata Sidecar could not be read",
			})
		}
	case sidecarErr == nil:
		sidecarPresent = true
		sidecarTarget.Action = writeBackActionSkip
		sidecarTarget.Reason = "sidecar_not_regular"
		plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
			Code:    writeBackIssueSidecarNotRegular,
			Message: "Metadata Sidecar path exists but is not a regular file",
		})
	case !errors.Is(sidecarErr, os.ErrNotExist):
		sidecarPresent = true
		sidecarTarget.Action = writeBackActionSkip
		sidecarTarget.Reason = "sidecar_not_regular"
		plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
			Code:    writeBackIssueMediaMissing,
			Message: "Metadata Sidecar path is not accessible",
		})
	}
	if sidecarPresent {
		plan.Targets = append(plan.Targets, sidecarTarget)
	}
	if !capsSupported {
		if sidecarTarget.Action == writeBackActionUpdate {
			plan.Warnings = append(plan.Warnings, WriteBackIssue{
				Code:    writeBackIssueEmbeddedWriteSkipped,
				Message: "Embedded write-back is not supported for this file format; only the existing XMP Sidecar will be updated",
			})
		} else {
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    writeBackIssueEmbeddedWriteSkipped,
				Message: "Embedded write-back is not supported for this file format",
			})
		}
	}

	var effectiveConflicts []writeBackConflict
	var currentSources ImportSources
	readSources := false

	if mediaAvailable {
		sources, readErr := s.codec.ReadSources(media.Path)
		if readErr != nil {
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    writeBackIssueReadSourcesFailed,
				Message: "Metadata sources could not be read",
			})
		} else {
			currentSources = sources
			readSources = true

			fresh := EvaluateSync(SyncInput{
				Current:          sources,
				Baselines:        baselines,
				Canonical:        canonical,
				WriteFailed:      false,
				HasOpenConflicts: false,
			})
			effectiveConflicts, err = collectEffectiveConflicts(media.ID, storedConflicts, fresh.Conflicts)
			if err != nil {
				return nil, err
			}
			classifyWriteBackConflicts(plan, effectiveConflicts, embeddedTarget.Action != writeBackActionSkip)
		}
	}
	if !readSources {
		effectiveConflicts = effectiveConflicts[:0]
		if len(storedConflicts) > 0 {
			effectiveConflicts, err = collectEffectiveConflicts(media.ID, storedConflicts, nil)
			if err != nil {
				return nil, err
			}
			classifyWriteBackConflicts(plan, effectiveConflicts, embeddedTarget.Action != writeBackActionSkip)
		}
	}

	if readSources {
		plan.Diff = buildWriteBackDiff(plan.Targets, canonical, currentSources, caps)
	}

	plan.CanExecute = len(plan.Blockers) == 0
	plan.Fingerprint = computeWriteBackFingerprint(plan, canonical, caps, mediaHash, sidecarHash, effectiveConflicts)

	return &writeBackPlanState{
		Plan:         plan,
		Canonical:    canonical,
		MediaHash:    mediaHash,
		SidecarHash:  sidecarHash,
		Capabilities: caps,
	}, nil
}

func appendBlocker(blockers []WriteBackIssue, issue WriteBackIssue) []WriteBackIssue {
	for _, existing := range blockers {
		if existing.Code == issue.Code && existing.Field == issue.Field && existing.Lang == issue.Lang {
			return blockers
		}
	}
	return append(blockers, issue)
}

func classifyWriteBackConflicts(plan *WriteBackPlan, conflicts []writeBackConflict, embeddedWritable bool) {
	for _, conflict := range conflicts {
		switch conflict.Reason {
		case ConflictReasonDuplicateLang:
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    conflict.Reason,
				Field:   conflict.Field,
				Lang:    conflict.Lang,
				Message: "Duplicate language conflict blocks metadata write-back",
			})
			continue
		case ConflictReasonExternalChange:
			if embeddedWritable {
				plan.RequiresExternalOverwrite = true
				plan.Warnings = append(plan.Warnings, WriteBackIssue{
					Code:    conflict.Reason,
					Field:   conflict.Field,
					Lang:    conflict.Lang,
					Message: "External metadata changes will be overwritten",
				})
				continue
			}

			hasEmbeddedCandidate := false
			hasSidecarCandidate := false
			for _, source := range conflict.Sources {
				switch source {
				case string(SourceEmbeddedXMP), string(SourceEmbeddedIPTC), string(SourceEmbeddedEXIF):
					hasEmbeddedCandidate = true
				case string(SourceSidecarXMP):
					hasSidecarCandidate = true
				}
			}
			if hasEmbeddedCandidate || !hasSidecarCandidate {
				plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
					Code:    writeBackIssueExternalChangeUnsupported,
					Field:   conflict.Field,
					Lang:    conflict.Lang,
					Message: "External metadata change in a format that cannot be overwritten blocks write-back",
				})
				continue
			}

			plan.RequiresExternalOverwrite = true
			plan.Warnings = append(plan.Warnings, WriteBackIssue{
				Code:    conflict.Reason,
				Field:   conflict.Field,
				Lang:    conflict.Lang,
				Message: "External metadata changes will be overwritten",
			})
		default:
			plan.Blockers = appendBlocker(plan.Blockers, WriteBackIssue{
				Code:    conflict.Reason,
				Field:   conflict.Field,
				Lang:    conflict.Lang,
				Message: "Metadata conflict blocks metadata write-back",
			})
		}
	}
}

func collectEffectiveConflicts(mediaID int, stored []models.MediaMetadataConflict, fresh []ResolvedConflict) ([]writeBackConflict, error) {
	conflicts := make([]writeBackConflict, 0, len(stored)+len(fresh))
	for _, row := range stored {
		if row.Resolved {
			continue
		}
		var candidates []ConflictCandidate
		if strings.TrimSpace(row.Candidates) != "" {
			if err := json.Unmarshal([]byte(row.Candidates), &candidates); err != nil {
				return nil, fmt.Errorf("decode metadata conflict candidates for media %d: %w", mediaID, err)
			}
		}
		conflicts = append(conflicts, writeBackConflict{
			Field:   row.Field,
			Lang:    row.Lang,
			Reason:  row.Reason,
			Sources: conflictCandidateSources(candidates),
		})
	}
	for _, conflict := range fresh {
		conflicts = append(conflicts, writeBackConflict{
			Field:   conflict.Field,
			Lang:    conflict.Lang,
			Reason:  conflict.Reason,
			Sources: conflictCandidateSources(conflict.Candidates),
		})
	}

	unique := make([]writeBackConflict, 0, len(conflicts))
	seen := make(map[string]struct{}, len(conflicts))
	for _, conflict := range conflicts {
		key := conflictDedupKey(conflict.Field, conflict.Lang, conflict.Reason, strings.Join(conflict.Sources, "\x00"))
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, conflict)
	}
	sort.Slice(unique, func(i, j int) bool {
		if unique[i].Field != unique[j].Field {
			return unique[i].Field < unique[j].Field
		}
		if unique[i].Lang != unique[j].Lang {
			return unique[i].Lang < unique[j].Lang
		}
		if unique[i].Reason != unique[j].Reason {
			return unique[i].Reason < unique[j].Reason
		}
		return strings.Join(unique[i].Sources, "\x00") < strings.Join(unique[j].Sources, "\x00")
	})
	return unique, nil
}

func conflictCandidateSources(candidates []ConflictCandidate) []string {
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		source := string(candidate.Source)
		if source == "" && candidate.Canonical {
			source = "canonical"
		}
		if source == "" {
			continue
		}
		seen[source] = struct{}{}
	}
	sources := make([]string, 0, len(seen))
	for source := range seen {
		sources = append(sources, source)
	}
	sort.Strings(sources)
	return sources
}

func buildWriteBackDiff(targets []WriteBackTarget, canonical CanonicalMetadata, sources ImportSources, caps EmbeddedCapabilities) []WriteBackDiff {
	diff := []WriteBackDiff{}
	for _, target := range targets {
		if target.Action == writeBackActionSkip {
			continue
		}

		var current NormalizedSource
		switch target.Kind {
		case string(WriteTargetEmbedded):
			current = sources.EmbeddedXMP
		case string(WriteTargetSidecar):
			current = sources.SidecarXMP
		default:
			continue
		}

		currentTags := strings.Join(current.Tags, ", ")
		proposedTags := strings.Join(canonical.Tags, ", ")
		if currentTags != proposedTags {
			diff = append(diff, WriteBackDiff{
				Target:   target.Kind,
				Field:    "tags",
				Current:  currentTags,
				Proposed: proposedTags,
			})
		}

		currentMap := make(map[string]string, len(current.Descriptions))
		currentOrder := make([]string, 0, len(current.Descriptions))
		for _, desc := range current.Descriptions {
			if _, exists := currentMap[desc.Lang]; !exists {
				currentOrder = append(currentOrder, desc.Lang)
			}
			currentMap[desc.Lang] = desc.Text
		}
		canonicalMap := make(map[string]string, len(canonical.Descriptions))
		canonicalOrder := make([]string, 0, len(canonical.Descriptions))
		for _, desc := range canonical.Descriptions {
			if _, exists := canonicalMap[desc.Lang]; !exists {
				canonicalOrder = append(canonicalOrder, desc.Lang)
			}
			canonicalMap[desc.Lang] = desc.Text
		}
		order := make([]string, 0, len(canonicalOrder)+len(currentOrder))
		seen := make(map[string]struct{}, len(canonicalOrder)+len(currentOrder))
		for _, lang := range canonicalOrder {
			seen[lang] = struct{}{}
			order = append(order, lang)
		}
		for _, lang := range currentOrder {
			if _, exists := seen[lang]; !exists {
				seen[lang] = struct{}{}
				order = append(order, lang)
			}
		}
		for _, lang := range order {
			currentText := currentMap[lang]
			proposedText := canonicalMap[lang]
			if currentText != proposedText {
				diff = append(diff, WriteBackDiff{
					Target:   target.Kind,
					Field:    "description",
					Lang:     lang,
					Current:  currentText,
					Proposed: proposedText,
				})
			}
		}

		if target.Kind == string(WriteTargetEmbedded) && caps.EXIF {
			currentText := exifDescriptionFallback(sources.EmbeddedEXIF.Descriptions)
			proposedText := exifDescriptionFallback(canonical.Descriptions)
			if currentText != proposedText {
				diff = append(diff, WriteBackDiff{
					Target:   target.Kind,
					Field:    "exif_description",
					Current:  currentText,
					Proposed: proposedText,
				})
			}
		}
	}
	return diff
}

type writeBackFingerprintTarget struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

type writeBackFingerprintCapabilities struct {
	XMP  bool `json:"xmp"`
	IPTC bool `json:"iptc"`
	EXIF bool `json:"exif"`
}

type writeBackFingerprintConflict struct {
	Field   string   `json:"field"`
	Lang    string   `json:"lang"`
	Reason  string   `json:"reason"`
	Sources []string `json:"sources"`
}

type writeBackFingerprintBlocker struct {
	Code  string `json:"code"`
	Field string `json:"field"`
	Lang  string `json:"lang"`
}

type writeBackFingerprintPayload struct {
	MediaID                   int                              `json:"media_id"`
	Revision                  int                              `json:"revision"`
	Tags                      []string                         `json:"tags"`
	Descriptions              []Description                    `json:"descriptions"`
	Targets                   []writeBackFingerprintTarget     `json:"targets"`
	Capabilities              writeBackFingerprintCapabilities `json:"capabilities"`
	MediaSHA256               string                           `json:"media_sha256"`
	SidecarSHA256             string                           `json:"sidecar_sha256"`
	Conflicts                 []writeBackFingerprintConflict   `json:"conflicts"`
	Blockers                  []writeBackFingerprintBlocker    `json:"blockers"`
	RequiresExternalOverwrite bool                             `json:"requires_external_overwrite"`
}

func computeWriteBackFingerprint(plan *WriteBackPlan, canonical CanonicalMetadata, caps EmbeddedCapabilities, mediaHash, sidecarHash string, conflicts []writeBackConflict) string {
	tags := append([]string{}, canonical.Tags...)
	if tags == nil {
		tags = []string{}
	}
	descriptions := append([]Description{}, canonical.Descriptions...)
	if descriptions == nil {
		descriptions = []Description{}
	}

	targets := make([]writeBackFingerprintTarget, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		targets = append(targets, writeBackFingerprintTarget{
			Kind:   target.Kind,
			Path:   target.Path,
			Action: target.Action,
			Reason: target.Reason,
		})
	}

	fingerprintConflicts := make([]writeBackFingerprintConflict, 0, len(conflicts))
	for _, conflict := range conflicts {
		sources := append([]string{}, conflict.Sources...)
		if sources == nil {
			sources = []string{}
		}
		fingerprintConflicts = append(fingerprintConflicts, writeBackFingerprintConflict{
			Field:   conflict.Field,
			Lang:    conflict.Lang,
			Reason:  conflict.Reason,
			Sources: sources,
		})
	}
	sort.Slice(fingerprintConflicts, func(i, j int) bool {
		if fingerprintConflicts[i].Field != fingerprintConflicts[j].Field {
			return fingerprintConflicts[i].Field < fingerprintConflicts[j].Field
		}
		if fingerprintConflicts[i].Lang != fingerprintConflicts[j].Lang {
			return fingerprintConflicts[i].Lang < fingerprintConflicts[j].Lang
		}
		if fingerprintConflicts[i].Reason != fingerprintConflicts[j].Reason {
			return fingerprintConflicts[i].Reason < fingerprintConflicts[j].Reason
		}
		return strings.Join(fingerprintConflicts[i].Sources, "\x00") < strings.Join(fingerprintConflicts[j].Sources, "\x00")
	})

	fingerprintBlockers := make([]writeBackFingerprintBlocker, 0, len(plan.Blockers))
	for _, blocker := range plan.Blockers {
		fingerprintBlockers = append(fingerprintBlockers, writeBackFingerprintBlocker{
			Code:  blocker.Code,
			Field: blocker.Field,
			Lang:  blocker.Lang,
		})
	}
	sort.Slice(fingerprintBlockers, func(i, j int) bool {
		if fingerprintBlockers[i].Code != fingerprintBlockers[j].Code {
			return fingerprintBlockers[i].Code < fingerprintBlockers[j].Code
		}
		if fingerprintBlockers[i].Field != fingerprintBlockers[j].Field {
			return fingerprintBlockers[i].Field < fingerprintBlockers[j].Field
		}
		return fingerprintBlockers[i].Lang < fingerprintBlockers[j].Lang
	})

	payload := writeBackFingerprintPayload{
		MediaID:      plan.MediaID,
		Revision:     plan.Revision,
		Tags:         tags,
		Descriptions: descriptions,
		Targets:      targets,
		Capabilities: writeBackFingerprintCapabilities{
			XMP:  caps.XMP,
			IPTC: caps.IPTC,
			EXIF: caps.EXIF,
		},
		MediaSHA256:               mediaHash,
		SidecarSHA256:             sidecarHash,
		Conflicts:                 fingerprintConflicts,
		Blockers:                  fingerprintBlockers,
		RequiresExternalOverwrite: plan.RequiresExternalOverwrite,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hashFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
