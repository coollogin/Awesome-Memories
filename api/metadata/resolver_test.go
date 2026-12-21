package metadata_test

import (
	"testing"
	"time"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func xmpSource(kind metadata.SourceKind, present bool, tags []string, descriptions []metadata.Description, date *time.Time) metadata.NormalizedSource {
	return metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:       kind,
		Present:      present,
		Tags:         tags,
		Descriptions: descriptions,
		MetadataDate: date,
	})
}

func exifDescriptionSource(text string) metadata.NormalizedSource {
	if text == "" {
		return metadata.NormalizedSource{}
	}
	return metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:       metadata.SourceEmbeddedEXIF,
		Present:      true,
		Descriptions: []metadata.Description{{Lang: metadata.LanguageDefault, Text: text}},
	})
}

func iptcTagsSource(tags ...string) metadata.NormalizedSource {
	if len(tags) == 0 {
		return metadata.NormalizedSource{}
	}
	return metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedIPTC,
		Present: true,
		Tags:    tags,
	})
}

func mustTime(t *testing.T, value string) *time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return &parsed
}

func tagValues(tags []metadata.ResolvedTag) []string {
	values := make([]string, 0, len(tags))
	for _, tag := range tags {
		values = append(values, tag.Value)
	}
	return values
}

func TestResolutionRuleExplicitWriteBack(t *testing.T) {
	require.Equal(t, "explicit_write_back", metadata.ResolutionRuleExplicitWriteBack)
}

func TestResolveInitialImportXMPWinsOverFallback(t *testing.T) {
	t.Run("same tags in XMP and IPTC", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP:  xmpSource(metadata.SourceEmbeddedXMP, true, []string{"alpha", "beta"}, nil, nil),
			EmbeddedIPTC: iptcTagsSource("alpha", "beta"),
		})
		require.Equal(t, []string{"alpha", "beta"}, tagValues(result.Tags))
		for _, tag := range result.Tags {
			require.Equal(t, metadata.OriginEmbeddedXMP, tag.Origin)
		}
		require.Empty(t, result.Conflicts)
	})

	t.Run("different tags in XMP and IPTC", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP:  xmpSource(metadata.SourceEmbeddedXMP, true, []string{"xmp"}, nil, nil),
			EmbeddedIPTC: iptcTagsSource("iptc"),
		})
		require.Equal(t, []string{"xmp"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginEmbeddedXMP, result.Tags[0].Origin)
		require.Empty(t, result.Conflicts)
	})

	t.Run("different descriptions in XMP and EXIF", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
				{Lang: metadata.LanguageDefault, Text: "XMP description"},
			}, nil),
			EmbeddedEXIF: exifDescriptionSource("EXIF description"),
		})
		require.Equal(t, []metadata.ResolvedDescription{{
			Lang:   metadata.LanguageDefault,
			Text:   "XMP description",
			Origin: metadata.OriginEmbeddedXMP,
		}}, result.Descriptions)
		require.Empty(t, result.Conflicts)
	})

	t.Run("fallback is independent per field", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP:  xmpSource(metadata.SourceEmbeddedXMP, true, []string{"xmp-tag"}, nil, nil),
			EmbeddedIPTC: iptcTagsSource("iptc-tag"),
			EmbeddedEXIF: exifDescriptionSource("EXIF description"),
		})
		require.Equal(t, []string{"xmp-tag"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginEmbeddedXMP, result.Tags[0].Origin)
		require.Equal(t, []metadata.ResolvedDescription{{
			Lang:   metadata.LanguageDefault,
			Text:   "EXIF description",
			Origin: metadata.OriginEXIFDescription,
		}}, result.Descriptions)
		require.Empty(t, result.Conflicts)
	})
}

func TestResolveInitialImportFallbacks(t *testing.T) {
	t.Run("only IPTC tags and EXIF description", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedIPTC: iptcTagsSource("iptc-one", "iptc-two"),
			EmbeddedEXIF: exifDescriptionSource("Legacy description"),
		})
		require.Equal(t, []string{"iptc-one", "iptc-two"}, tagValues(result.Tags))
		for _, tag := range result.Tags {
			require.Equal(t, metadata.OriginIPTCKeywords, tag.Origin)
			require.Nil(t, tag.SourceModifiedAt)
		}
		require.Equal(t, []metadata.ResolvedDescription{{
			Lang:   metadata.LanguageDefault,
			Text:   "Legacy description",
			Origin: metadata.OriginEXIFDescription,
		}}, result.Descriptions)
		require.Empty(t, result.Conflicts)
	})

	t.Run("empty present XMP allows fallback", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP:  xmpSource(metadata.SourceEmbeddedXMP, true, nil, nil, nil),
			EmbeddedIPTC: iptcTagsSource("iptc-one"),
			EmbeddedEXIF: exifDescriptionSource("EXIF description"),
		})
		require.Equal(t, []string{"iptc-one"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginIPTCKeywords, result.Tags[0].Origin)
		require.Equal(t, "EXIF description", result.Descriptions[0].Text)
		require.True(t, result.Baselines[metadata.SourceEmbeddedXMP].Present)
		require.Empty(t, result.Conflicts)
	})

	t.Run("no metadata yields empty canonical fields", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{})
		require.Empty(t, result.Tags)
		require.Empty(t, result.Descriptions)
		require.Empty(t, result.Conflicts)
		require.True(t, result.TagsInitialized)
		require.True(t, result.DescriptionsInitialized)
	})
}

func TestResolveInitialImportSingleXMPAndBaselines(t *testing.T) {
	date := mustTime(t, "2026-12-16T09:00:00Z")

	t.Run("embedded only", func(t *testing.T) {
		embedded := xmpSource(metadata.SourceEmbeddedXMP, true, []string{"tag"}, []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
		}, date)
		result := metadata.ResolveInitialImport(metadata.ImportSources{EmbeddedXMP: embedded})
		require.Equal(t, []string{"tag"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginEmbeddedXMP, result.Tags[0].Origin)
		require.NotNil(t, result.Tags[0].SourceModifiedAt)
		require.True(t, result.Tags[0].SourceModifiedAt.Equal(*date))
		require.Equal(t, "Default", result.Descriptions[0].Text)
		require.Equal(t, metadata.OriginEmbeddedXMP, result.Descriptions[0].Origin)
		require.Len(t, result.Baselines, 4)
		require.True(t, result.Baselines[metadata.SourceEmbeddedXMP].Present)
		require.False(t, result.Baselines[metadata.SourceSidecarXMP].Present)
		require.Empty(t, result.Conflicts)
	})

	t.Run("sidecar only", func(t *testing.T) {
		sidecar := xmpSource(metadata.SourceSidecarXMP, true, []string{"sidecar-tag"}, []metadata.Description{
			{Lang: "ru", Text: "Описание"},
		}, date)
		result := metadata.ResolveInitialImport(metadata.ImportSources{SidecarXMP: sidecar})
		require.Equal(t, []string{"sidecar-tag"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginSidecarXMP, result.Tags[0].Origin)
		require.Equal(t, []metadata.ResolvedDescription{{
			Lang:             "ru",
			Text:             "Описание",
			Origin:           metadata.OriginSidecarXMP,
			SourceModifiedAt: date,
		}}, result.Descriptions)
		require.True(t, result.Baselines[metadata.SourceSidecarXMP].Present)
		require.False(t, result.Baselines[metadata.SourceEmbeddedXMP].Present)
		require.NotEmpty(t, result.Baselines[metadata.SourceSidecarXMP].Fingerprint())
		require.Empty(t, result.Conflicts)
	})
}

func TestResolveInitialImportEqualCandidatesCombineOrigins(t *testing.T) {
	dateEmbedded := mustTime(t, "2026-12-16T09:00:00Z")
	dateSidecar := mustTime(t, "2026-12-16T10:00:00Z")

	embedded := xmpSource(metadata.SourceEmbeddedXMP, true,
		[]string{"beta", "alpha"},
		[]metadata.Description{{Lang: "en", Text: "English"}},
		dateEmbedded,
	)
	sidecar := xmpSource(metadata.SourceSidecarXMP, true,
		[]string{"alpha", "beta"},
		[]metadata.Description{{Lang: "en", Text: "English"}},
		dateSidecar,
	)

	result := metadata.ResolveInitialImport(metadata.ImportSources{
		EmbeddedXMP: embedded,
		SidecarXMP:  sidecar,
	})

	require.Equal(t, []string{"beta", "alpha"}, tagValues(result.Tags))
	require.Equal(t, "embedded_xmp+sidecar_xmp", result.Tags[0].Origin)
	require.NotNil(t, result.Tags[0].SourceModifiedAt)
	require.True(t, result.Tags[0].SourceModifiedAt.Equal(*dateSidecar))

	require.Len(t, result.Descriptions, 1)
	require.Equal(t, "embedded_xmp+sidecar_xmp", result.Descriptions[0].Origin)
	require.NotNil(t, result.Descriptions[0].SourceModifiedAt)
	require.True(t, result.Descriptions[0].SourceModifiedAt.Equal(*dateSidecar))
	require.Empty(t, result.Conflicts)
}

func TestResolveInitialImportEmbeddedSidecarConflicts(t *testing.T) {
	t.Run("newer sidecar resolves conflicts by metadata date", func(t *testing.T) {
		embeddedDate := mustTime(t, "2026-12-16T09:00:00Z")
		sidecarDate := mustTime(t, "2026-12-16T10:00:00Z")

		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true,
				[]string{"old-tag"},
				[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "Old text"}},
				embeddedDate,
			),
			SidecarXMP: xmpSource(metadata.SourceSidecarXMP, true,
				[]string{"new-tag"},
				[]metadata.Description{{Lang: metadata.LanguageDefault, Text: "New text"}},
				sidecarDate,
			),
		})

		require.Equal(t, []string{"new-tag"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginSidecarXMP, result.Tags[0].Origin)
		require.True(t, result.Tags[0].SourceModifiedAt.Equal(*sidecarDate))
		require.Equal(t, "New text", result.Descriptions[0].Text)
		require.Equal(t, metadata.OriginSidecarXMP, result.Descriptions[0].Origin)

		require.Len(t, result.Conflicts, 2)
		tagsConflict := result.Conflicts[0]
		require.Equal(t, metadata.ConflictFieldTags, tagsConflict.Field)
		require.Equal(t, metadata.ConflictReasonDifferingValues, tagsConflict.Reason)
		require.True(t, tagsConflict.Resolved)
		require.Equal(t, metadata.ResolutionRuleMetadataDateNewer, tagsConflict.ResolutionRule)
		require.Len(t, tagsConflict.Candidates, 2)
		require.Equal(t, []string{"old-tag"}, tagsConflict.Candidates[0].Tags)
		require.Equal(t, []string{"new-tag"}, tagsConflict.Candidates[1].Tags)

		descConflict := result.Conflicts[1]
		require.Equal(t, metadata.ConflictFieldDescription, descConflict.Field)
		require.Equal(t, metadata.LanguageDefault, descConflict.Lang)
		require.True(t, descConflict.Resolved)
		require.Equal(t, metadata.ResolutionRuleMetadataDateNewer, descConflict.ResolutionRule)
		require.Equal(t, "Old text", descConflict.Candidates[0].Text)
		require.Equal(t, "New text", descConflict.Candidates[1].Text)
	})

	t.Run("newer embedded wins", func(t *testing.T) {
		embeddedDate := mustTime(t, "2026-12-16T11:00:00Z")
		sidecarDate := mustTime(t, "2026-12-16T10:00:00Z")

		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, []string{"embedded-tag"}, nil, embeddedDate),
			SidecarXMP:  xmpSource(metadata.SourceSidecarXMP, true, []string{"sidecar-tag"}, nil, sidecarDate),
		})
		require.Equal(t, []string{"embedded-tag"}, tagValues(result.Tags))
		require.Equal(t, metadata.OriginEmbeddedXMP, result.Tags[0].Origin)
		require.Len(t, result.Conflicts, 1)
		require.True(t, result.Conflicts[0].Resolved)
	})

	t.Run("open conflict when dates are missing", func(t *testing.T) {
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, []string{"embedded-tag"}, []metadata.Description{
				{Lang: metadata.LanguageDefault, Text: "Embedded"},
			}, nil),
			SidecarXMP: xmpSource(metadata.SourceSidecarXMP, true, []string{"sidecar-tag"}, []metadata.Description{
				{Lang: metadata.LanguageDefault, Text: "Sidecar"},
			}, nil),
		})

		require.Empty(t, result.Tags)
		require.Empty(t, result.Descriptions)
		require.Len(t, result.Conflicts, 2)
		for _, conflict := range result.Conflicts {
			require.False(t, conflict.Resolved)
			require.Empty(t, conflict.ResolutionRule)
			require.Len(t, conflict.Candidates, 2)
		}
		require.True(t, result.TagsInitialized)
		require.True(t, result.DescriptionsInitialized)
	})

	t.Run("open conflict when dates are equal", func(t *testing.T) {
		date := mustTime(t, "2026-12-16T09:00:00Z")
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, []string{"embedded-tag"}, nil, date),
			SidecarXMP:  xmpSource(metadata.SourceSidecarXMP, true, []string{"sidecar-tag"}, nil, date),
		})
		require.Empty(t, result.Tags)
		require.Len(t, result.Conflicts, 1)
		require.False(t, result.Conflicts[0].Resolved)
		require.Len(t, result.Conflicts[0].Candidates, 2)
	})

	t.Run("open conflict when only one date is valid", func(t *testing.T) {
		date := mustTime(t, "2026-12-16T09:00:00Z")
		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, []string{"embedded-tag"}, nil, date),
			SidecarXMP:  xmpSource(metadata.SourceSidecarXMP, true, []string{"sidecar-tag"}, nil, nil),
		})
		require.Empty(t, result.Tags)
		require.Len(t, result.Conflicts, 1)
		require.False(t, result.Conflicts[0].Resolved)
	})
}

func TestResolveInitialImportPartialMultilingualMerge(t *testing.T) {
	embeddedDate := mustTime(t, "2026-12-16T09:00:00Z")
	sidecarDate := mustTime(t, "2026-12-16T10:00:00Z")

	result := metadata.ResolveInitialImport(metadata.ImportSources{
		EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Русский embedded"},
		}, embeddedDate),
		SidecarXMP: xmpSource(metadata.SourceSidecarXMP, true, nil, []metadata.Description{
			{Lang: "en", Text: "English"},
			{Lang: "ru", Text: "Русский sidecar"},
		}, sidecarDate),
	})

	require.Len(t, result.Descriptions, 3)
	require.Equal(t, []metadata.ResolvedDescription{
		{Lang: metadata.LanguageDefault, Text: "Default", Origin: metadata.OriginEmbeddedXMP, SourceModifiedAt: embeddedDate},
		{Lang: "ru", Text: "Русский sidecar", Origin: metadata.OriginSidecarXMP, SourceModifiedAt: sidecarDate},
		{Lang: "en", Text: "English", Origin: metadata.OriginSidecarXMP, SourceModifiedAt: sidecarDate},
	}, result.Descriptions)

	require.Len(t, result.Conflicts, 1)
	conflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
	require.Equal(t, "ru", conflict.Lang)
	require.True(t, conflict.Resolved)
	require.Equal(t, metadata.ResolutionRuleMetadataDateNewer, conflict.ResolutionRule)
	require.Equal(t, "Русский embedded", conflict.Candidates[0].Text)
	require.Equal(t, "Русский sidecar", conflict.Candidates[1].Text)
}

func TestResolveInitialImportOpenLanguageConflictKeepsOtherLanguages(t *testing.T) {
	result := metadata.ResolveInitialImport(metadata.ImportSources{
		EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Первый"},
		}, nil),
		SidecarXMP: xmpSource(metadata.SourceSidecarXMP, true, nil, []metadata.Description{
			{Lang: "en", Text: "English"},
			{Lang: "ru", Text: "Второй"},
		}, nil),
	})

	require.Equal(t, []metadata.ResolvedDescription{
		{Lang: metadata.LanguageDefault, Text: "Default", Origin: metadata.OriginEmbeddedXMP},
		{Lang: "en", Text: "English", Origin: metadata.OriginSidecarXMP},
	}, result.Descriptions)
	require.Len(t, result.Conflicts, 1)
	require.Equal(t, "ru", result.Conflicts[0].Lang)
	require.False(t, result.Conflicts[0].Resolved)
	require.Len(t, result.Conflicts[0].Candidates, 2)
}

func TestResolveInitialImportDuplicateLanguageConflictBlocksFallback(t *testing.T) {
	embedded := metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedXMP,
		Present: true,
		Descriptions: []metadata.Description{
			{Lang: "ru", Text: "Первый"},
			{Lang: "RU", Text: "Второй"},
		},
	})
	require.Len(t, embedded.Duplicates, 1)

	result := metadata.ResolveInitialImport(metadata.ImportSources{
		EmbeddedXMP:  embedded,
		EmbeddedEXIF: exifDescriptionSource("EXIF fallback"),
	})

	require.Empty(t, result.Descriptions)
	require.Len(t, result.Conflicts, 1)
	conflict := result.Conflicts[0]
	require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
	require.Equal(t, "ru", conflict.Lang)
	require.Equal(t, metadata.ConflictReasonDuplicateLang, conflict.Reason)
	require.False(t, conflict.Resolved)
	require.Len(t, conflict.Candidates, 2)
	require.Equal(t, "Первый", conflict.Candidates[0].Text)
	require.Equal(t, "Второй", conflict.Candidates[1].Text)
	require.Equal(t, metadata.SourceEmbeddedXMP, conflict.Candidates[0].Source)
	require.Equal(t, metadata.OriginEmbeddedXMP, conflict.Candidates[0].Origin)
}

func TestResolveInitialImportDuplicateLanguageBlocksCrossSourceCanonicalization(t *testing.T) {
	t.Run("embedded duplicate with clean sidecar", func(t *testing.T) {
		embeddedDate := mustTime(t, "2026-12-16T09:00:00Z")
		sidecarDate := mustTime(t, "2026-12-16T10:00:00Z")
		embedded := xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Первый"},
			{Lang: "RU", Text: "Второй"},
		}, embeddedDate)
		sidecar := xmpSource(metadata.SourceSidecarXMP, true, nil, []metadata.Description{
			{Lang: "ru", Text: "Третий"},
		}, sidecarDate)
		require.Len(t, embedded.Duplicates, 1)
		require.Empty(t, sidecar.Duplicates)

		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: embedded,
			SidecarXMP:  sidecar,
		})

		require.Equal(t, []metadata.ResolvedDescription{{
			Lang:             metadata.LanguageDefault,
			Text:             "Default",
			Origin:           metadata.OriginEmbeddedXMP,
			SourceModifiedAt: embeddedDate,
		}}, result.Descriptions)
		require.Len(t, result.Conflicts, 1)
		conflict := result.Conflicts[0]
		require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
		require.Equal(t, "ru", conflict.Lang)
		require.Equal(t, metadata.ConflictReasonDuplicateLang, conflict.Reason)
		require.False(t, conflict.Resolved)
		require.Len(t, conflict.Candidates, 3)
		require.Equal(t, "Первый", conflict.Candidates[0].Text)
		require.Equal(t, metadata.SourceEmbeddedXMP, conflict.Candidates[0].Source)
		require.Equal(t, "Второй", conflict.Candidates[1].Text)
		require.Equal(t, metadata.SourceEmbeddedXMP, conflict.Candidates[1].Source)
		require.Equal(t, "Третий", conflict.Candidates[2].Text)
		require.Equal(t, metadata.SourceSidecarXMP, conflict.Candidates[2].Source)
	})

	t.Run("sidecar duplicate with clean embedded", func(t *testing.T) {
		embeddedDate := mustTime(t, "2026-12-16T09:00:00Z")
		sidecarDate := mustTime(t, "2026-12-16T10:00:00Z")
		embedded := xmpSource(metadata.SourceEmbeddedXMP, true, nil, []metadata.Description{
			{Lang: "ru", Text: "Первый"},
		}, embeddedDate)
		sidecar := xmpSource(metadata.SourceSidecarXMP, true, nil, []metadata.Description{
			{Lang: "ru", Text: "Второй"},
			{Lang: "RU", Text: "Третий"},
		}, sidecarDate)
		require.Empty(t, embedded.Duplicates)
		require.Len(t, sidecar.Duplicates, 1)

		result := metadata.ResolveInitialImport(metadata.ImportSources{
			EmbeddedXMP: embedded,
			SidecarXMP:  sidecar,
		})

		require.Empty(t, result.Descriptions)
		require.Len(t, result.Conflicts, 1)
		conflict := result.Conflicts[0]
		require.Equal(t, metadata.ConflictFieldDescription, conflict.Field)
		require.Equal(t, "ru", conflict.Lang)
		require.Equal(t, metadata.ConflictReasonDuplicateLang, conflict.Reason)
		require.False(t, conflict.Resolved)
		require.Len(t, conflict.Candidates, 3)
		require.Equal(t, "Второй", conflict.Candidates[0].Text)
		require.Equal(t, metadata.SourceSidecarXMP, conflict.Candidates[0].Source)
		require.Equal(t, "Третий", conflict.Candidates[1].Text)
		require.Equal(t, metadata.SourceSidecarXMP, conflict.Candidates[1].Source)
		require.Equal(t, "Первый", conflict.Candidates[2].Text)
		require.Equal(t, metadata.SourceEmbeddedXMP, conflict.Candidates[2].Source)
	})
}

func TestResolveInitialImportPreservesUnicode(t *testing.T) {
	result := metadata.ResolveInitialImport(metadata.ImportSources{
		EmbeddedXMP: xmpSource(metadata.SourceEmbeddedXMP, true,
			[]string{"Тег", "ユニコード"},
			[]metadata.Description{
				{Lang: metadata.LanguageDefault, Text: "Описание"},
				{Lang: "ru", Text: "Кириллица"},
			},
			nil,
		),
	})
	require.Equal(t, []string{"Тег", "ユニコード"}, tagValues(result.Tags))
	require.Equal(t, "Описание", result.Descriptions[0].Text)
	require.Equal(t, "Кириллица", result.Descriptions[1].Text)
	require.Empty(t, result.Conflicts)
}
