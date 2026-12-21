package metadata_test

import (
	"os"
	"testing"
	"time"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func TestNormalizeTags(t *testing.T) {
	snapshot := metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedXMP,
		Present: true,
		Tags: []string{
			" alpha ",
			"alpha",
			"",
			"   ",
			"Бета",
			"Бета ",
			"Alpha",
		},
	}

	normalized := metadata.NormalizeSource(snapshot)
	require.Equal(t, []string{"alpha", "Бета", "Alpha"}, normalized.Tags)
}

func TestNormalizeMultilingualFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/multilingual.xmp")
	require.NoError(t, err)
	snapshot, err := metadata.ParseXMP(data, metadata.SourceSidecarXMP)
	require.NoError(t, err)

	normalized := metadata.NormalizeSource(snapshot)
	require.Equal(t, []string{"alpha", "beta"}, normalized.Tags)
	require.Equal(t, []metadata.Description{
		{Lang: "x-default", Text: "Default text"},
		{Lang: "ru", Text: "Русский текст"},
		{Lang: "en", Text: "English text"},
	}, normalized.Descriptions)
	require.Empty(t, normalized.Duplicates)
	require.Empty(t, normalized.Diagnostics)
	require.NotNil(t, normalized.MetadataDate)
}

func TestNormalizeLanguageCanonicalization(t *testing.T) {
	tests := []struct {
		raw      string
		wantLang string
		wantDiag bool
	}{
		{raw: "ru-RU", wantLang: "ru-RU"},
		{raw: "zh-hans-cn", wantLang: "zh-Hans-CN"},
		{raw: "sr-latn-rs", wantLang: "sr-Latn-RS"},
		{raw: "X-DEFAULT", wantLang: "x-default"},
		{raw: "und", wantLang: "und"},
		{raw: "en-us-u-ca-gregory", wantLang: "en-US-u-ca-gregory"},
		{raw: "i-klingon", wantLang: "i-klingon"},
		{raw: "", wantLang: "und", wantDiag: true},
		{raw: "   ", wantLang: "und", wantDiag: true},
		{raw: "en_US", wantLang: "und", wantDiag: true},
		{raw: "123", wantLang: "und", wantDiag: true},
		{raw: "not a tag", wantLang: "und", wantDiag: true},
		{raw: "х", wantLang: "und", wantDiag: true},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			normalized := metadata.NormalizeSource(metadata.SourceSnapshot{
				Source:       metadata.SourceEmbeddedXMP,
				Present:      true,
				Descriptions: []metadata.Description{{Lang: tc.raw, Text: "text"}},
			})
			require.Len(t, normalized.Descriptions, 1)
			require.Equal(t, tc.wantLang, normalized.Descriptions[0].Lang)
			require.Equal(t, "text", normalized.Descriptions[0].Text)
			if tc.wantDiag {
				require.NotEmpty(t, normalized.Diagnostics)
			} else {
				require.Empty(t, normalized.Diagnostics)
			}
		})
	}
}

func TestNormalizePreservesDistinctValidLanguageTags(t *testing.T) {
	normalized := metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedXMP,
		Present: true,
		Descriptions: []metadata.Description{
			{Lang: "zh-CN", Text: "Simplified"},
			{Lang: "zh-Hans-CN", Text: "Hans"},
			{Lang: "zh-Hant-TW", Text: "Traditional"},
		},
	})
	require.Equal(t, []metadata.Description{
		{Lang: "zh-CN", Text: "Simplified"},
		{Lang: "zh-Hans-CN", Text: "Hans"},
		{Lang: "zh-Hant-TW", Text: "Traditional"},
	}, normalized.Descriptions)
}

func TestNormalizeDuplicateLanguages(t *testing.T) {
	data, err := os.ReadFile("testdata/duplicate_lang.xmp")
	require.NoError(t, err)
	snapshot, err := metadata.ParseXMP(data, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)

	normalized := metadata.NormalizeSource(snapshot)
	require.Equal(t, []metadata.Description{{Lang: "en", Text: "Same"}}, normalized.Descriptions)
	require.Equal(t, []metadata.DuplicateLang{{Lang: "ru", Texts: []string{"Первый", "Второй"}}}, normalized.Duplicates)
	require.Empty(t, normalized.Diagnostics)
}

func TestNormalizeMissingAndInvalidLanguagesProduceDiagnostics(t *testing.T) {
	for _, raw := range []string{"", "en_US"} {
		normalized := metadata.NormalizeSource(metadata.SourceSnapshot{
			Source:       metadata.SourceEmbeddedXMP,
			Present:      true,
			Descriptions: []metadata.Description{{Lang: raw, Text: "text"}},
		})
		require.Equal(t, []metadata.Description{{Lang: "und", Text: "text"}}, normalized.Descriptions)
		require.Len(t, normalized.Diagnostics, 1)
	}
}

func TestNormalizeDropsEmptyDescriptionValues(t *testing.T) {
	normalized := metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceSidecarXMP,
		Present: true,
		Descriptions: []metadata.Description{
			{Lang: "", Text: "   "},
			{Lang: "x-default", Text: "  kept text  "},
		},
	})
	require.Equal(t, []metadata.Description{{Lang: "x-default", Text: "  kept text  "}}, normalized.Descriptions)
	require.Empty(t, normalized.Diagnostics)
}

func TestSnapshotSemanticEqualityAndFingerprint(t *testing.T) {
	dateA := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	dateB := time.Date(2026, 12, 16, 12, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))

	a := metadata.SourceSnapshot{
		Source:       metadata.SourceSidecarXMP,
		Present:      true,
		Tags:         []string{"alpha", "beta"},
		Descriptions: []metadata.Description{{Lang: "en", Text: "English"}, {Lang: "ru", Text: "Русский"}},
		MetadataDate: &dateA,
	}
	b := metadata.SourceSnapshot{
		Source:       metadata.SourceSidecarXMP,
		Present:      true,
		Tags:         []string{"beta", "alpha"},
		Descriptions: []metadata.Description{{Lang: "ru", Text: "Русский"}, {Lang: "en", Text: "English"}},
		MetadataDate: &dateB,
	}

	require.True(t, a.SemanticEqual(b))
	require.Equal(t, a.Fingerprint(), b.Fingerprint())

	c := b
	c.Tags = []string{"beta", "gamma"}
	require.False(t, a.SemanticEqual(c))
	require.NotEqual(t, a.Fingerprint(), c.Fingerprint())

	d := b
	d.MetadataDate = nil
	require.False(t, a.SemanticEqual(d))
	require.NotEqual(t, a.Fingerprint(), d.Fingerprint())

	e := b
	e.Source = metadata.SourceEmbeddedXMP
	require.False(t, a.SemanticEqual(e))
	require.NotEqual(t, a.Fingerprint(), e.Fingerprint())
}

func TestNormalizedSnapshotCopiesValues(t *testing.T) {
	date := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	normalized := metadata.NormalizedSource{
		Source:       metadata.SourceEmbeddedXMP,
		Present:      true,
		Tags:         []string{"alpha"},
		Descriptions: []metadata.Description{{Lang: "x-default", Text: "Default"}},
		Duplicates:   []metadata.DuplicateLang{{Lang: "ru", Texts: []string{"one", "two"}}},
		MetadataDate: &date,
	}

	snapshot := normalized.Snapshot()
	require.Equal(t, normalized.Source, snapshot.Source)
	require.Equal(t, normalized.Tags, snapshot.Tags)
	require.Equal(t, normalized.Descriptions, snapshot.Descriptions)
	require.Equal(t, normalized.Duplicates, snapshot.Duplicates)
	require.True(t, snapshot.MetadataDate.Equal(date))

	snapshot.Tags[0] = "changed"
	snapshot.Duplicates[0].Texts[0] = "changed"
	require.Equal(t, "alpha", normalized.Tags[0])
	require.Equal(t, "one", normalized.Duplicates[0].Texts[0])
}

func TestSourceKindOrigins(t *testing.T) {
	require.Equal(t, "embedded_xmp", metadata.SourceEmbeddedXMP.Origin())
	require.Equal(t, "sidecar_xmp", metadata.SourceSidecarXMP.Origin())
	require.Equal(t, "iptc_keywords", metadata.SourceEmbeddedIPTC.Origin())
	require.Equal(t, "exif_description", metadata.SourceEmbeddedEXIF.Origin())
}
