package metadata_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/externaltools/exif"
	"github.com/stretchr/testify/require"
)

var (
	codecExifCleanup   func()
	codecExifAvailable bool
)

func TestMain(m *testing.M) {
	cleanup, err := exif.Initialize()
	if err == nil {
		codecExifCleanup = cleanup
		codecExifAvailable = true
	}

	code := m.Run()
	if codecExifCleanup != nil {
		codecExifCleanup()
	}
	os.Exit(code)
}

func requireExifToolCodec(t *testing.T) {
	t.Helper()
	if !codecExifAvailable {
		t.Skip("exiftool is not available in this test environment")
	}
	if _, err := exec.LookPath("exiftool"); err != nil {
		t.Skipf("exiftool binary is not available: %v", err)
	}
}

func copyFixture(t *testing.T, source, target string) {
	t.Helper()
	data, err := os.ReadFile(source)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(target, data, 0o600))
}

func runExifToolUpdate(t *testing.T, file string, args ...string) {
	t.Helper()
	commandArgs := append([]string{"-overwrite_original"}, args...)
	commandArgs = append(commandArgs, file)
	output, err := exec.Command("exiftool", commandArgs...).CombinedOutput()
	require.NoError(t, err, "exiftool %v failed: %s", args, string(output))
}

func TestExifToolCodecReadsPlainMediaAsAbsentSources(t *testing.T) {
	requireExifToolCodec(t)

	dir := t.TempDir()
	file := filepath.Join(dir, "plain.jpg")
	copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)

	sources, err := (metadata.ExifToolCodec{}).ReadSources(file)
	require.NoError(t, err)

	for name, source := range map[string]metadata.NormalizedSource{
		"embedded xmp":  sources.EmbeddedXMP,
		"sidecar xmp":   sources.SidecarXMP,
		"embedded iptc": sources.EmbeddedIPTC,
		"embedded exif": sources.EmbeddedEXIF,
	} {
		require.False(t, source.Present, "%s should be absent", name)
		require.Empty(t, source.Tags, "%s tags", name)
		require.Empty(t, source.Descriptions, "%s descriptions", name)
		require.Nil(t, source.MetadataDate, "%s metadata date", name)
	}
}

func TestExifToolCodecReadsEmbeddedXMPAndFallbackSources(t *testing.T) {
	requireExifToolCodec(t)

	dir := t.TempDir()
	file := filepath.Join(dir, "synthetic.jpg")
	copyFixture(t, "../scanner/externaltools/exiftool/test_data/no_exif.jpg", file)

	runExifToolUpdate(t, file,
		"-XMP-dc:Subject=tag-one",
		"-XMP-dc:Subject=tag-two",
		"-XMP-dc:Description=desc default",
		"-XMP-xmp:MetadataDate=2026-12-16T09:00:00Z",
		"-IPTC:Keywords=iptc-one",
		"-IPTC:Keywords=iptc-two",
		"-EXIF:ImageDescription=legacy desc",
	)

	sources, err := (metadata.ExifToolCodec{}).ReadSources(file)
	require.NoError(t, err)

	require.Equal(t, metadata.SourceEmbeddedXMP, sources.EmbeddedXMP.Source)
	require.True(t, sources.EmbeddedXMP.Present)
	require.Equal(t, []string{"tag-one", "tag-two"}, sources.EmbeddedXMP.Tags)
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "desc default"}}, sources.EmbeddedXMP.Descriptions)
	require.NotNil(t, sources.EmbeddedXMP.MetadataDate)
	require.True(t, sources.EmbeddedXMP.MetadataDate.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)))

	require.False(t, sources.SidecarXMP.Present)
	require.Empty(t, sources.SidecarXMP.Tags)
	require.Empty(t, sources.SidecarXMP.Descriptions)

	require.Equal(t, metadata.SourceEmbeddedIPTC, sources.EmbeddedIPTC.Source)
	require.True(t, sources.EmbeddedIPTC.Present)
	require.Equal(t, []string{"iptc-one", "iptc-two"}, sources.EmbeddedIPTC.Tags)
	require.Empty(t, sources.EmbeddedIPTC.Descriptions)

	require.Equal(t, metadata.SourceEmbeddedEXIF, sources.EmbeddedEXIF.Source)
	require.True(t, sources.EmbeddedEXIF.Present)
	require.Empty(t, sources.EmbeddedEXIF.Tags)
	require.Equal(t, []metadata.Description{{Lang: metadata.LanguageDefault, Text: "legacy desc"}}, sources.EmbeddedEXIF.Descriptions)
}

func TestExifToolCodecReadsSidecarForVideoAndRejectsMalformedSidecar(t *testing.T) {
	requireExifToolCodec(t)

	dir := t.TempDir()
	file := filepath.Join(dir, "clip.mp4")
	copyFixture(t, "../scanner/test_media/real_media/mp4.mp4", file)
	copyFixture(t, "testdata/multilingual.xmp", file+".xmp")

	sources, err := (metadata.ExifToolCodec{}).ReadSources(file)
	require.NoError(t, err)

	require.False(t, sources.EmbeddedXMP.Present)
	require.Equal(t, metadata.SourceSidecarXMP, sources.SidecarXMP.Source)
	require.True(t, sources.SidecarXMP.Present)
	require.Equal(t, []string{"alpha", "beta"}, sources.SidecarXMP.Tags)
	require.Equal(t, []metadata.Description{
		{Lang: metadata.LanguageDefault, Text: "Default text"},
		{Lang: "ru", Text: "Русский текст"},
		{Lang: "en", Text: "English text"},
	}, sources.SidecarXMP.Descriptions)
	require.NotNil(t, sources.SidecarXMP.MetadataDate)
	require.True(t, sources.SidecarXMP.MetadataDate.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)))

	require.NoError(t, os.WriteFile(file+".xmp", []byte(`<x:xmpmeta><rdf:RDF></x:xmpmeta>`), 0o600))
	_, err = (metadata.ExifToolCodec{}).ReadSources(file)
	require.Error(t, err)
	require.ErrorContains(t, err, "parse XMP sidecar")

	require.NoError(t, os.WriteFile(file+".xmp", []byte{0xff, 0xfe, 0x00, 0x41}, 0o600))
	_, err = (metadata.ExifToolCodec{}).ReadSources(file)
	require.Error(t, err)
	require.ErrorContains(t, err, "parse XMP sidecar")
}

func TestExifToolCodecMissingFileReturnsError(t *testing.T) {
	requireExifToolCodec(t)

	missing := filepath.Join(t.TempDir(), "missing.jpg")
	_, err := (metadata.ExifToolCodec{}).ReadSources(missing)
	require.Error(t, err)
	require.ErrorContains(t, err, "embedded XMP")
}
