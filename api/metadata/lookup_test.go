package metadata_test

import (
	"testing"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func TestSelectDescription(t *testing.T) {
	descriptions := []metadata.Description{
		{Lang: "ru-RU", Text: "Русский"},
		{Lang: "en", Text: "English"},
		{Lang: "zh-Hans", Text: "简体"},
		{Lang: "zh", Text: "中文"},
		{Lang: "ru-UA", Text: "Україна"},
		{Lang: "x-default", Text: "Default"},
	}

	t.Run("exact canonical match", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(descriptions, "RU-ru")
		require.True(t, ok)
		require.Equal(t, "Русский", selected.Text)
		require.Equal(t, "ru-RU", selected.SelectedLang)
		require.Equal(t, "ru-RU", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})

	t.Run("truncates requested subtags", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(descriptions, "zh-Hans-CN")
		require.True(t, ok)
		require.Equal(t, "简体", selected.Text)
		require.Equal(t, "zh-Hans", selected.SelectedLang)
		require.Equal(t, "zh-Hans-CN", selected.RequestedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("falls back to shorter stored tag after truncation", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(descriptions, "zh-Hant")
		require.True(t, ok)
		require.Equal(t, "中文", selected.Text)
		require.Equal(t, "zh", selected.SelectedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("same primary language by stored order", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(descriptions, "ru-BY")
		require.True(t, ok)
		require.Equal(t, "Русский", selected.Text)
		require.Equal(t, "ru-RU", selected.SelectedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("x-default fallback", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(descriptions, "de")
		require.True(t, ok)
		require.Equal(t, "Default", selected.Text)
		require.Equal(t, "x-default", selected.SelectedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("first stored fallback without default", func(t *testing.T) {
		selected, ok := metadata.SelectDescription([]metadata.Description{{Lang: "de", Text: "Deutsch"}, {Lang: "en", Text: "English"}}, "fr")
		require.True(t, ok)
		require.Equal(t, "Deutsch", selected.Text)
		require.Equal(t, "de", selected.SelectedLang)
		require.Equal(t, "fr", selected.RequestedLang)
		require.True(t, selected.FallbackUsed)
	})

	t.Run("empty stored descriptions", func(t *testing.T) {
		selected, ok := metadata.SelectDescription(nil, "en")
		require.False(t, ok)
		require.Equal(t, "", selected.Text)
		require.Equal(t, "", selected.SelectedLang)
		require.Equal(t, "en", selected.RequestedLang)
		require.False(t, selected.FallbackUsed)
	})
}

func TestParseAcceptLanguage(t *testing.T) {
	require.Equal(t, "en-US", metadata.ParseAcceptLanguage("fr-CA;q=0.8, en-US;q=0.9, de;q=0.5"))
	require.Equal(t, "fr-FR", metadata.ParseAcceptLanguage("fr-FR, en;q=0.7"))
	require.Equal(t, "de", metadata.ParseAcceptLanguage("de;q=0.8, fr;q=0.8"))
	require.Equal(t, "", metadata.ParseAcceptLanguage(""))
	require.Equal(t, "", metadata.ParseAcceptLanguage(";;;"))
}
