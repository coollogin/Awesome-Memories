package metadata

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/photoview/photoview/api/scanner/externaltools/exif"
)

// MetadataCodec reads all metadata channels for a media file without writing
// to the original file or sidecar.
type MetadataCodec interface {
	ReadSources(mediaPath string) (ImportSources, error)
}

type ExifToolCodec struct{}

func (ExifToolCodec) ReadSources(mediaPath string) (ImportSources, error) {
	var sources ImportSources

	embedded, err := readEmbeddedXMP(mediaPath)
	if err != nil {
		return ImportSources{}, err
	}
	sources.EmbeddedXMP = embedded

	sidecar, err := readSidecarXMP(mediaPath)
	if err != nil {
		return ImportSources{}, err
	}
	sources.SidecarXMP = sidecar

	iptc, exifDescription, err := readFallbackMetadata(mediaPath)
	if err != nil {
		return ImportSources{}, err
	}
	sources.EmbeddedIPTC = iptc
	sources.EmbeddedEXIF = exifDescription

	return sources, nil
}

func readEmbeddedXMP(mediaPath string) (NormalizedSource, error) {
	packet, err := exif.QueryXMPPacket(mediaPath)
	if err != nil {
		return NormalizedSource{}, fmt.Errorf("read embedded XMP from %q: %w", mediaPath, err)
	}
	if len(packet) == 0 {
		return NormalizeSource(SourceSnapshot{
			Source:  SourceEmbeddedXMP,
			Present: false,
		}), nil
	}

	snapshot, err := ParseXMP(packet, SourceEmbeddedXMP)
	if err != nil {
		return NormalizedSource{}, fmt.Errorf("parse embedded XMP from %q: %w", mediaPath, err)
	}
	return NormalizeSource(snapshot), nil
}

func readSidecarXMP(mediaPath string) (NormalizedSource, error) {
	sidecarPath := mediaPath + ".xmp"
	data, err := os.ReadFile(sidecarPath)
	if errors.Is(err, os.ErrNotExist) {
		return NormalizeSource(SourceSnapshot{
			Source:  SourceSidecarXMP,
			Present: false,
		}), nil
	}
	if err != nil {
		return NormalizedSource{}, fmt.Errorf("read XMP sidecar %q: %w", sidecarPath, err)
	}

	snapshot, err := ParseXMP(data, SourceSidecarXMP)
	if err != nil {
		return NormalizedSource{}, fmt.Errorf("parse XMP sidecar %q: %w", sidecarPath, err)
	}
	return NormalizeSource(snapshot), nil
}

func readFallbackMetadata(mediaPath string) (NormalizedSource, NormalizedSource, error) {
	raw, err := exif.QueryRawJSON(mediaPath, "-G1", "-a", "-s", "-IPTC:Keywords", "-EXIF:ImageDescription")
	if err != nil {
		return NormalizedSource{}, NormalizedSource{}, fmt.Errorf("read fallback metadata from %q: %w", mediaPath, err)
	}

	iptcTags := stringListFromRaw(raw, "IPTC:Keywords")
	iptc := NormalizeSource(SourceSnapshot{
		Source:  SourceEmbeddedIPTC,
		Present: len(iptcTags) > 0,
		Tags:    iptcTags,
	})

	var exifDescriptions []Description
	if text := firstStringFromRaw(raw, "IFD0:ImageDescription", "EXIF:ImageDescription"); strings.TrimSpace(text) != "" {
		exifDescriptions = []Description{{Lang: LanguageDefault, Text: text}}
	}
	exifSource := NormalizeSource(SourceSnapshot{
		Source:       SourceEmbeddedEXIF,
		Present:      len(exifDescriptions) > 0,
		Descriptions: exifDescriptions,
	})

	return iptc, exifSource, nil
}

func stringListFromRaw(raw map[string]any, key string) []string {
	value, ok := raw[key]
	if !ok {
		return nil
	}
	switch v := value.(type) {
	case string:
		return []string{v}
	case []string:
		return append([]string{}, v...)
	case []any:
		result := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

func firstStringFromRaw(raw map[string]any, keys ...string) string {
	for _, key := range keys {
		values := stringListFromRaw(raw, key)
		for _, value := range values {
			if strings.TrimSpace(value) != "" {
				return value
			}
		}
	}
	return ""
}
