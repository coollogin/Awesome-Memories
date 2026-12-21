package metadata_test

import (
	"testing"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func syncBaselines(sources metadata.ImportSources) map[metadata.SourceKind]metadata.SourceSnapshot {
	return map[metadata.SourceKind]metadata.SourceSnapshot{
		metadata.SourceEmbeddedXMP:  sources.EmbeddedXMP.Snapshot(),
		metadata.SourceEmbeddedIPTC: sources.EmbeddedIPTC.Snapshot(),
		metadata.SourceEmbeddedEXIF: sources.EmbeddedEXIF.Snapshot(),
		metadata.SourceSidecarXMP:   sources.SidecarXMP.Snapshot(),
	}
}

func TestEvaluateSyncUnchangedRescanInSync(t *testing.T) {
	t.Run("xmp sources", func(t *testing.T) {
		date := mustTime(t, "2026-12-16T09:00:00Z")
		embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"alpha", "beta"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Text"}},
			date,
		)
		current := metadata.ImportSources{EmbeddedXMP: embedded}

		result := metadata.EvaluateSync(metadata.SyncInput{
			Current:   current,
			Baselines: syncBaselines(current),
			Canonical: metadata.CanonicalMetadata{
				Tags:         []string{"beta", "alpha"},
				Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Text"}},
			},
		})

		require.Equal(t, metadata.SyncStatusInSync, result.Status)
		require.Empty(t, result.Conflicts)
		require.Empty(t, result.RefreshBaselines)
		require.Empty(t, result.BaselineUpdates)
	})

	t.Run("fallback sources", func(t *testing.T) {
		current := metadata.ImportSources{
			EmbeddedIPTC: iptcTagsSource("iptc-tag"),
			EmbeddedEXIF: exifDescriptionSource("Legacy"),
		}

		result := metadata.EvaluateSync(metadata.SyncInput{
			Current:   current,
			Baselines: syncBaselines(current),
			Canonical: metadata.CanonicalMetadata{
				Tags:         []string{"iptc-tag"},
				Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Legacy"}},
			},
		})

		require.Equal(t, metadata.SyncStatusInSync, result.Status)
		require.Empty(t, result.Conflicts)
		require.Empty(t, result.BaselineUpdates)
	})
}

func TestEvaluateSyncDBAheadWhenCanonicalDiffersFromUnchangedSources(t *testing.T) {
	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Source"}},
		nil,
	)
	current := metadata.ImportSources{EmbeddedXMP: embedded}

	t.Run("changed canonical tags", func(t *testing.T) {
		result := metadata.EvaluateSync(metadata.SyncInput{
			Current:   current,
			Baselines: syncBaselines(current),
			Canonical: metadata.CanonicalMetadata{
				Tags:         []string{"edited"},
				Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Source"}},
			},
		})

		require.Equal(t, metadata.SyncStatusDBAhead, result.Status)
		require.Empty(t, result.Conflicts)
		require.Empty(t, result.BaselineUpdates)
	})

	t.Run("canonical language missing from sources", func(t *testing.T) {
		result := metadata.EvaluateSync(metadata.SyncInput{
			Current:   current,
			Baselines: syncBaselines(current),
			Canonical: metadata.CanonicalMetadata{
				Tags: []string{"tag"},
				Descriptions: []metadata.Description{
					{Lang: metadata.LanguageDefault, Text: "Source"},
					{Lang: "ru", Text: "Русский"},
				},
			},
		})

		require.Equal(t, metadata.SyncStatusDBAhead, result.Status)
		require.Empty(t, result.Conflicts)
		require.Empty(t, result.BaselineUpdates)
	})
}

func TestEvaluateSyncExternalChangeKeepsBaselineAndCanonical(t *testing.T) {
	baseDate := mustTime(t, "2026-12-16T09:00:00Z")
	currentDate := mustTime(t, "2026-12-16T10:00:00Z")
	baselineSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"old"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
		baseDate,
	)
	currentSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"new"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}},
		currentDate,
	)
	baselines := map[metadata.SourceKind]metadata.SourceSnapshot{
		metadata.SourceEmbeddedXMP: baselineSource.Snapshot(),
	}
	canonicalTags := []string{"old"}
	canonicalDescriptions := []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}}

	result := metadata.EvaluateSync(metadata.SyncInput{
		Current:   metadata.ImportSources{EmbeddedXMP: currentSource},
		Baselines: baselines,
		Canonical: metadata.CanonicalMetadata{
			Tags:         canonicalTags,
			Descriptions: canonicalDescriptions,
		},
	})

	require.Equal(t, metadata.SyncStatusExternalChange, result.Status)
	require.Empty(t, result.RefreshBaselines)
	require.Empty(t, result.BaselineUpdates)
	require.Len(t, result.Conflicts, 2)

	tagsConflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldTags, tagsConflict.Field)
	require.Equal(t, metadata.ConflictReasonExternalChange, tagsConflict.Reason)
	require.False(t, tagsConflict.Resolved)
	require.Len(t, tagsConflict.Candidates, 1)
	require.Equal(t, metadata.SourceEmbeddedXMP, tagsConflict.Candidates[0].Source)
	require.Equal(t, []string{"new"}, tagsConflict.Candidates[0].Tags)
	require.NotNil(t, tagsConflict.Candidates[0].MetadataDate)
	require.True(t, tagsConflict.Candidates[0].MetadataDate.Equal(*currentDate))

	descConflict := result.Conflicts[1]
	require.Equal(t, metadata.ConflictFieldDescription, descConflict.Field)
	require.Equal(t, metadata.LanguageDefault, descConflict.Lang)
	require.Equal(t, metadata.ConflictReasonExternalChange, descConflict.Reason)
	require.False(t, descConflict.Resolved)
	require.Len(t, descConflict.Candidates, 1)
	require.Equal(t, "New", descConflict.Candidates[0].Text)

	require.Equal(t, []string{"old"}, baselines[metadata.SourceEmbeddedXMP].Tags)
	require.Equal(t, []string{"old"}, canonicalTags)
	require.Equal(t, "Old", canonicalDescriptions[0].Text)
}

func TestEvaluateSyncBothChangedConflict(t *testing.T) {
	baselineSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"base"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Base"}},
		nil,
	)
	currentSource := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"external"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "External"}},
		nil,
	)

	result := metadata.EvaluateSync(metadata.SyncInput{
		Current: metadata.ImportSources{EmbeddedXMP: currentSource},
		Baselines: map[metadata.SourceKind]metadata.SourceSnapshot{
			metadata.SourceEmbeddedXMP: baselineSource.Snapshot(),
		},
		Canonical: metadata.CanonicalMetadata{
			Tags:         []string{"canonical"},
			Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Canonical"}},
		},
	})

	require.Equal(t, metadata.SyncStatusConflict, result.Status)
	require.Empty(t, result.RefreshBaselines)
	require.Empty(t, result.BaselineUpdates)
	require.Len(t, result.Conflicts, 2)

	tagsConflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldTags, tagsConflict.Field)
	require.Equal(t, metadata.ConflictReasonBothChanged, tagsConflict.Reason)
	require.False(t, tagsConflict.Resolved)
	require.Len(t, tagsConflict.Candidates, 2)
	require.Equal(t, metadata.SourceEmbeddedXMP, tagsConflict.Candidates[0].Source)
	require.Equal(t, []string{"external"}, tagsConflict.Candidates[0].Tags)
	require.True(t, tagsConflict.Candidates[1].Canonical)
	require.Equal(t, []string{"canonical"}, tagsConflict.Candidates[1].Tags)

	descConflict := result.Conflicts[1]
	require.Equal(t, metadata.ConflictFieldDescription, descConflict.Field)
	require.Equal(t, metadata.LanguageDefault, descConflict.Lang)
	require.Equal(t, metadata.ConflictReasonBothChanged, descConflict.Reason)
	require.False(t, descConflict.Resolved)
	require.Len(t, descConflict.Candidates, 2)
	require.Equal(t, metadata.SourceEmbeddedXMP, descConflict.Candidates[0].Source)
	require.Equal(t, "External", descConflict.Candidates[0].Text)
	require.True(t, descConflict.Candidates[1].Canonical)
	require.Equal(t, "Canonical", descConflict.Candidates[1].Text)
}

func TestEvaluateSyncSidecarRemovalIsExternalChangeAndBlocksFallback(t *testing.T) {
	date := mustTime(t, "2026-12-16T10:00:00Z")
	sidecar := xmpSource(metadata.SourceSidecarXMP, true,
		[]string{"side-tag"},
		[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Side desc"}},
		date,
	)
	iptc := iptcTagsSource("iptc-fallback")
	exif := exifDescriptionSource("EXIF fallback")

	result := metadata.EvaluateSync(metadata.SyncInput{
		Current: metadata.ImportSources{
			EmbeddedIPTC: iptc,
			EmbeddedEXIF: exif,
		},
		Baselines: map[metadata.SourceKind]metadata.SourceSnapshot{
			metadata.SourceSidecarXMP:   sidecar.Snapshot(),
			metadata.SourceEmbeddedIPTC: iptc.Snapshot(),
			metadata.SourceEmbeddedEXIF: exif.Snapshot(),
		},
		Canonical: metadata.CanonicalMetadata{
			Tags:         []string{"side-tag"},
			Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Side desc"}},
		},
	})

	require.Equal(t, metadata.SyncStatusExternalChange, result.Status)
	require.Empty(t, result.RefreshBaselines)
	require.Empty(t, result.BaselineUpdates)
	require.Len(t, result.Conflicts, 2)

	tagsConflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldTags, tagsConflict.Field)
	require.Equal(t, metadata.ConflictReasonExternalChange, tagsConflict.Reason)
	require.Len(t, tagsConflict.Candidates, 1)
	require.Equal(t, metadata.SourceSidecarXMP, tagsConflict.Candidates[0].Source)
	require.Empty(t, tagsConflict.Candidates[0].Tags)

	descConflict := result.Conflicts[1]
	require.Equal(t, metadata.ConflictFieldDescription, descConflict.Field)
	require.Equal(t, metadata.LanguageDefault, descConflict.Lang)
	require.Equal(t, metadata.ConflictReasonExternalChange, descConflict.Reason)
	require.Len(t, descConflict.Candidates, 1)
	require.Equal(t, metadata.SourceSidecarXMP, descConflict.Candidates[0].Source)
	require.Empty(t, descConflict.Candidates[0].Text)
}

func TestEvaluateSyncConvergenceRefreshesBaseline(t *testing.T) {
	t.Run("full convergence", func(t *testing.T) {
		baseDate := mustTime(t, "2026-12-16T09:00:00Z")
		currentDate := mustTime(t, "2026-12-16T10:00:00Z")
		baselineSource := xmpSource(metadata.SourceSidecarXMP, true,
			[]string{"old"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
			baseDate,
		)
		currentSource := xmpSource(metadata.SourceSidecarXMP, true,
			[]string{"new"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}},
			currentDate,
		)
		baselines := map[metadata.SourceKind]metadata.SourceSnapshot{
			metadata.SourceSidecarXMP: baselineSource.Snapshot(),
		}

		result := metadata.EvaluateSync(metadata.SyncInput{
			Current:   metadata.ImportSources{SidecarXMP: currentSource},
			Baselines: baselines,
			Canonical: metadata.CanonicalMetadata{
				Tags:         []string{"new"},
				Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}},
			},
		})

		require.Equal(t, metadata.SyncStatusInSync, result.Status)
		require.Empty(t, result.Conflicts)
		require.True(t, result.RefreshBaselines[metadata.SourceSidecarXMP])
		updated, ok := result.BaselineUpdates[metadata.SourceSidecarXMP]
		require.True(t, ok)
		require.True(t, updated.Present)
		require.Equal(t, []string{"new"}, updated.Tags)
		require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "New"}}, updated.Descriptions)
		require.NotNil(t, updated.MetadataDate)
		require.True(t, updated.MetadataDate.Equal(*currentDate))

		require.Equal(t, []string{"old"}, baselines[metadata.SourceSidecarXMP].Tags)
	})

	t.Run("partial field convergence keeps other baseline field", func(t *testing.T) {
		currentDate := mustTime(t, "2026-12-16T10:00:00Z")
		baselineSource := xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"old"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
			nil,
		)
		currentSource := xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"new"},
			[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "External"}},
			currentDate,
		)

		result := metadata.EvaluateSync(metadata.SyncInput{
			Current: metadata.ImportSources{EmbeddedXMP: currentSource},
			Baselines: map[metadata.SourceKind]metadata.SourceSnapshot{
				metadata.SourceEmbeddedXMP: baselineSource.Snapshot(),
			},
			Canonical: metadata.CanonicalMetadata{
				Tags:         []string{"new"},
				Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}},
			},
		})

		require.Equal(t, metadata.SyncStatusExternalChange, result.Status)
		require.Len(t, result.Conflicts, 1)
		require.Equal(t, metadata.ConflictFieldDescription, result.Conflicts[0].Field)
		require.True(t, result.RefreshBaselines[metadata.SourceEmbeddedXMP])
		updated, ok := result.BaselineUpdates[metadata.SourceEmbeddedXMP]
		require.True(t, ok)
		require.Equal(t, []string{"new"}, updated.Tags)
		require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old"}}, updated.Descriptions)
		require.NotNil(t, updated.MetadataDate)
		require.True(t, updated.MetadataDate.Equal(*currentDate))
	})
}

func TestEvaluateSyncDuplicateLanguageConflictStatus(t *testing.T) {
	normalized := metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedXMP,
		Present: true,
		Descriptions: []metadata.Description{
			{Lang: "ru", Text: "Первый"},
			{Lang: "RU", Text: "Второй"},
		},
	})
	current := metadata.ImportSources{EmbeddedXMP: normalized}

	result := metadata.EvaluateSync(metadata.SyncInput{
		Current:   current,
		Baselines: syncBaselines(current),
	})

	require.Equal(t, metadata.SyncStatusConflict, result.Status)
	require.Empty(t, result.BaselineUpdates)
	require.Len(t, result.Conflicts, 1)
	conflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
	require.Equal(t, "ru", conflict.Lang)
	require.Equal(t, metadata.ConflictReasonDuplicateLang, conflict.Reason)
	require.False(t, conflict.Resolved)
	require.Len(t, conflict.Candidates, 2)
	require.Equal(t, metadata.SourceEmbeddedXMP, conflict.Candidates[0].Source)
	require.Equal(t, "Первый", conflict.Candidates[0].Text)
	require.Equal(t, "Второй", conflict.Candidates[1].Text)
}

func TestEvaluateSyncDuplicateLanguageChangeDoesNotEmitEmptyExternalChange(t *testing.T) {
	baseline := xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
		{Lang: "ru", Text: "Старый"},
	}, nil)
	current := xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
		{Lang: "ru", Text: "Старый"},
		{Lang: "RU", Text: "Новый"},
	}, nil)
	require.Len(t, current.Duplicates, 1)

	result := metadata.EvaluateSync(metadata.SyncInput{
		Current: metadata.ImportSources{EmbeddedXMP: current},
		Baselines: map[metadata.SourceKind]metadata.SourceSnapshot{
			metadata.SourceEmbeddedXMP: baseline.Snapshot(),
		},
		Canonical: metadata.CanonicalMetadata{
			Descriptions: []metadata.Description{{Lang: "ru", Text: "Старый"}},
		},
	})

	require.Equal(t, metadata.SyncStatusConflict, result.Status)
	require.Empty(t, result.BaselineUpdates)
	require.Len(t, result.Conflicts, 1)
	conflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
	require.Equal(t, "ru", conflict.Lang)
	require.Equal(t, metadata.ConflictReasonDuplicateLang, conflict.Reason)
	require.False(t, conflict.Resolved)
	require.Len(t, conflict.Candidates, 2)
	require.Equal(t, "Старый", conflict.Candidates[0].Text)
	require.Equal(t, "Новый", conflict.Candidates[1].Text)
}

func TestEvaluateSyncStatusPriorityAndOpenConflicts(t *testing.T) {
	embedded := xmpSource(metadata.SourceEmbeddedXMP, true, []string{"tag"}, nil, nil)
	current := metadata.ImportSources{EmbeddedXMP: embedded}
	baselines := syncBaselines(current)

	input := metadata.SyncInput{
		Current:   current,
		Baselines: baselines,
		Canonical: metadata.CanonicalMetadata{
			Tags: []string{"edited"},
		},
	}

	result := metadata.EvaluateSync(input)
	require.Equal(t, metadata.SyncStatusDBAhead, result.Status)

	input.HasOpenConflicts = true
	result = metadata.EvaluateSync(input)
	require.Equal(t, metadata.SyncStatusConflict, result.Status)

	input.WriteFailed = true
	result = metadata.EvaluateSync(input)
	require.Equal(t, metadata.SyncStatusWriteFailed, result.Status)
}
