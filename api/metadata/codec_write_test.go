package metadata_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedWriteCapabilitiesMatrix(t *testing.T) {
	cases := []struct {
		name string
		path string
		caps metadata.EmbeddedCapabilities
		ok   bool
	}{
		{name: "jpg", path: "photo.JPG", caps: metadata.EmbeddedCapabilities{XMP: true, IPTC: true, EXIF: true}, ok: true},
		{name: "jpeg", path: "photo.jpeg", caps: metadata.EmbeddedCapabilities{XMP: true, IPTC: true, EXIF: true}, ok: true},
		{name: "tif", path: "photo.TIF", caps: metadata.EmbeddedCapabilities{XMP: true, IPTC: true, EXIF: true}, ok: true},
		{name: "tiff", path: "photo.tiff", caps: metadata.EmbeddedCapabilities{XMP: true, IPTC: true, EXIF: true}, ok: true},
		{name: "png", path: "photo.PNG", caps: metadata.EmbeddedCapabilities{XMP: true, EXIF: true}, ok: true},
		{name: "webp", path: "photo.webp", caps: metadata.EmbeddedCapabilities{XMP: true, EXIF: true}, ok: true},
		{name: "cr3", path: "photo.cr3"},
		{name: "mp4", path: "photo.mp4"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caps, ok := metadata.EmbeddedWriteCapabilities(tc.path)
			require.Equal(t, tc.ok, ok)
			require.Equal(t, tc.caps, caps)
		})
	}
}

const existingSidecarXMP = `<?xml version="1.0" encoding="UTF-8"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/"/>
  </rdf:RDF>
</x:xmpmeta>`

func TestExifToolWriteFileJPEGRoundTripPreservesUnrelatedFields(t *testing.T) {
	requireExifToolCodec(t)

	file := filepath.Join(t.TempDir(), "photo.jpg")
	copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)
	runExifToolUpdate(t, file, "-XMP-photoshop:City=Paris", "-XMP-photoshop:Headline=Keep")

	payload := metadata.WritePayload{
		Tags: []string{"alpha", "-leading", "quote\"line\nbreak", "тег"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Русский"},
			{Lang: "en", Text: "English"},
		},
	}
	require.NoError(t, (metadata.ExifToolCodec{}).WriteFile(file, metadata.WriteTargetEmbedded, payload))

	sources, err := (metadata.ExifToolCodec{}).ReadSources(file)
	require.NoError(t, err)
	require.ElementsMatch(t, payload.Tags, sources.EmbeddedXMP.Tags)
	require.Equal(t, payload.Descriptions, sources.EmbeddedXMP.Descriptions)
	require.ElementsMatch(t, payload.Tags, sources.EmbeddedIPTC.Tags)
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Default"}}, sources.EmbeddedEXIF.Descriptions)
	require.Nil(t, sources.EmbeddedXMP.MetadataDate)

	preserved, err := metadata.ReadPreservedTags(file)
	require.NoError(t, err)
	require.Contains(t, preserved, `"XMP-photoshop:City":"Paris"`)
	require.Contains(t, preserved, `"XMP-photoshop:Headline":"Keep"`)
}

func TestExifToolWriteFileSidecarUpdate(t *testing.T) {
	requireExifToolCodec(t)

	payload1 := metadata.WritePayload{
		Tags:         []string{"alpha"},
		Descriptions: []metadata.Description{{Lang: "en", Text: "First"}},
	}
	payload2 := metadata.WritePayload{
		Tags: []string{"beta", "gamma"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default sidecar"},
			{Lang: "ru", Text: "Русский sidecar"},
		},
	}

	t.Run("update existing sidecar preserves unrelated fields", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "photo.jpg")
		copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)
		sidecar := file + ".xmp"
		require.NoError(t, os.WriteFile(sidecar, []byte(existingSidecarXMP), 0o600))
		require.NoError(t, (metadata.ExifToolCodec{}).WriteFile(sidecar, metadata.WriteTargetSidecar, payload1))
		runExifToolUpdate(t, sidecar, "-XMP-photoshop:City=Rome")
		require.NoError(t, (metadata.ExifToolCodec{}).WriteFile(sidecar, metadata.WriteTargetSidecar, payload2))

		sources, err := (metadata.ExifToolCodec{}).ReadSources(file)
		require.NoError(t, err)
		require.ElementsMatch(t, payload2.Tags, sources.SidecarXMP.Tags)
		require.Equal(t, payload2.Descriptions, sources.SidecarXMP.Descriptions)
		require.Nil(t, sources.SidecarXMP.MetadataDate)
		require.Empty(t, sources.EmbeddedXMP.Tags)

		preserved, err := metadata.ReadPreservedTags(sidecar)
		require.NoError(t, err)
		require.Contains(t, preserved, `"XMP-photoshop:City":"Rome"`)
	})
}

func TestExifToolWriteFileClearsAndUpdatesOneLanguage(t *testing.T) {
	requireExifToolCodec(t)

	file := filepath.Join(t.TempDir(), "photo.jpg")
	copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)
	initialPreserved, err := metadata.ReadPreservedTags(file)
	require.NoError(t, err)

	codec := metadata.ExifToolCodec{}
	require.NoError(t, codec.WriteFile(file, metadata.WriteTargetEmbedded, metadata.WritePayload{
		Tags: []string{"a", "b"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Русский"},
			{Lang: "en", Text: "English"},
		},
	}))

	require.NoError(t, codec.WriteFile(file, metadata.WriteTargetEmbedded, metadata.WritePayload{
		Descriptions: []metadata.Description{{Lang: "en", Text: "Updated"}},
	}))

	sources, err := codec.ReadSources(file)
	require.NoError(t, err)
	require.Empty(t, sources.EmbeddedXMP.Tags)
	require.Equal(t, []metadata.Description{{Lang: "en", Text: "Updated"}}, sources.EmbeddedXMP.Descriptions)
	require.Empty(t, sources.EmbeddedIPTC.Tags)
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Updated"}}, sources.EmbeddedEXIF.Descriptions)

	require.NoError(t, codec.WriteFile(file, metadata.WriteTargetEmbedded, metadata.WritePayload{
		Tags:         []string{},
		Descriptions: []metadata.Description{},
	}))

	sources, err = codec.ReadSources(file)
	require.NoError(t, err)
	require.Empty(t, sources.EmbeddedXMP.Tags)
	require.Empty(t, sources.EmbeddedXMP.Descriptions)
	require.Empty(t, sources.EmbeddedIPTC.Tags)
	require.Empty(t, sources.EmbeddedEXIF.Descriptions)

	finalPreserved, err := metadata.ReadPreservedTags(file)
	require.NoError(t, err)
	require.Equal(t, initialPreserved, finalPreserved)
}

func TestExifToolWriteFileTIFFPNGWebP(t *testing.T) {
	requireExifToolCodec(t)

	payload := metadata.WritePayload{
		Tags: []string{"tag-one", "тег"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Default"},
			{Lang: "ru", Text: "Русский"},
		},
	}

	cases := []struct {
		name       string
		ext        string
		fixture    string
		iptc       bool
		checkMagic func(t *testing.T, data []byte)
	}{
		{
			name:    "tiff",
			ext:     ".tiff",
			fixture: "../scanner/test_media/real_media/tiff.tiff",
			iptc:    true,
		},
		{
			name:    "png",
			ext:     ".png",
			fixture: "../scanner/test_media/real_media/png.png",
			checkMagic: func(t *testing.T, data []byte) {
				require.True(t, bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}))
			},
		},
		{
			name:    "webp",
			ext:     ".webp",
			fixture: "../scanner/test_media/real_media/webp.webp",
			checkMagic: func(t *testing.T, data []byte) {
				require.GreaterOrEqual(t, len(data), 12)
				require.Equal(t, "RIFF", string(data[0:4]))
				require.Equal(t, "WEBP", string(data[8:12]))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "photo"+tc.ext)
			copyFixture(t, tc.fixture, file)
			codec := metadata.ExifToolCodec{}
			require.NoError(t, codec.WriteFile(file, metadata.WriteTargetEmbedded, payload))

			sources, err := codec.ReadSources(file)
			require.NoError(t, err)
			require.ElementsMatch(t, payload.Tags, sources.EmbeddedXMP.Tags)
			require.Equal(t, payload.Descriptions, sources.EmbeddedXMP.Descriptions)
			require.Nil(t, sources.EmbeddedXMP.MetadataDate)
			require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "Default"}}, sources.EmbeddedEXIF.Descriptions)
			if tc.iptc {
				require.ElementsMatch(t, payload.Tags, sources.EmbeddedIPTC.Tags)
			} else {
				require.Empty(t, sources.EmbeddedIPTC.Tags)
			}

			if tc.checkMagic != nil {
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				tc.checkMagic(t, data)
			}
		})
	}
}

func TestExifToolWriteFileUnsupportedExtension(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "photo.txt")
	copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)
	before, err := os.ReadFile(file)
	require.NoError(t, err)

	err = (metadata.ExifToolCodec{}).WriteFile(file, metadata.WriteTargetEmbedded, metadata.WritePayload{
		Tags: []string{"tag"},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, metadata.ErrWriteBackCodecUnsupported)

	after, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
