package metadata

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/photoview/photoview/api/scanner/externaltools/exif"
)

var ErrWriteBackCodecUnsupported = errors.New("metadata write-back codec does not support writing")

type WriteTargetKind string

const (
	WriteTargetEmbedded WriteTargetKind = "embedded"
	WriteTargetSidecar  WriteTargetKind = "sidecar"
)

type WritePayload struct {
	Tags         []string
	Descriptions []Description
}

type MetadataWriteCodec interface {
	WriteFile(path string, target WriteTargetKind, payload WritePayload) error
}

type EmbeddedCapabilities struct {
	XMP  bool
	IPTC bool
	EXIF bool
}

func EmbeddedWriteCapabilities(path string) (EmbeddedCapabilities, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".tif", ".tiff":
		return EmbeddedCapabilities{XMP: true, IPTC: true, EXIF: true}, true
	case ".png", ".webp":
		return EmbeddedCapabilities{XMP: true, EXIF: true}, true
	default:
		return EmbeddedCapabilities{}, false
	}
}

func isPreservedTagExcluded(key string) bool {
	switch key {
	case "SourceFile",
		"XMP-dc:Subject",
		"IPTC:Keywords",
		"IFD0:ImageDescription",
		"EXIF:ImageDescription",
		"XMP-x:XMPToolkit",
		"IPTC:ApplicationRecordVersion",
		"IPTC:EnvelopeRecordVersion",
		"IPTC:CodedCharacterSet",
		"IFD0:XResolution",
		"IFD0:YResolution",
		"IFD0:ResolutionUnit",
		"IFD0:YCbCrPositioning",
		"IFD0:StripOffsets",
		"IFD0:StripByteCounts",
		"IFD0:TileOffsets",
		"IFD0:TileByteCounts",
		"IFD0:ThumbnailOffset",
		"IFD0:ThumbnailLength",
		"IFD1:ThumbnailOffset",
		"IFD1:ThumbnailLength",
		"RIFF:WebP_Flags":
		return true
	}
	for _, prefix := range []string{
		"XMP-dc:Description",
		"File:",
		"ExifTool:",
		"System:",
		"Composite:",
	} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func preservedTagSlice(raw map[string]any) string {
	filtered := make(map[string]any, len(raw))
	for key, value := range raw {
		if isPreservedTagExcluded(key) {
			continue
		}
		filtered[key] = value
	}
	data, err := json.Marshal(filtered)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func ReadPreservedTags(path string) (string, error) {
	raw, err := exif.QueryRawJSON(path, "-G1", "-a", "-s")
	if err != nil {
		return "", fmt.Errorf("read preserved tags from %q: %w", path, err)
	}
	return preservedTagSlice(raw), nil
}

func exifDescriptionFallback(descriptions []Description) string {
	for _, description := range descriptions {
		if description.Lang == LanguageDefault {
			return description.Text
		}
	}
	if len(descriptions) > 0 {
		return descriptions[0].Text
	}
	return ""
}

func (ExifToolCodec) WriteFile(path string, target WriteTargetKind, payload WritePayload) error {
	caps := EmbeddedCapabilities{XMP: true}
	switch target {
	case WriteTargetEmbedded:
		embeddedCaps, ok := EmbeddedWriteCapabilities(path)
		if !ok {
			return fmt.Errorf("%w: %s", ErrWriteBackCodecUnsupported, filepath.Ext(path))
		}
		caps = embeddedCaps
	case WriteTargetSidecar:
	default:
		return fmt.Errorf("%w: write target %q", ErrWriteBackCodecUnsupported, target)
	}

	before, err := ReadPreservedTags(path)
	if err != nil {
		return err
	}

	args := make([]string, 0, len(payload.Tags)*2+len(payload.Descriptions)*2+12)
	if caps.IPTC {
		args = append(args, "-charset", "iptc=UTF8")
	}
	args = append(args, "-XMP-dc:Subject=")
	for _, tag := range payload.Tags {
		args = append(args, "-XMP-dc:Subject="+tag)
	}
	args = append(args, "-XMP-dc:Description=")
	for _, description := range payload.Descriptions {
		args = append(args, "-XMP-dc:Description-"+description.Lang+"="+description.Text)
	}

	if caps.IPTC {
		args = append(args, "-IPTC:CodedCharacterSet=UTF8", "-IPTC:Keywords=")
		for _, tag := range payload.Tags {
			args = append(args, "-IPTC:Keywords="+tag)
		}
	}
	if caps.EXIF {
		args = append(args, "-EXIF:ImageDescription=")
		if fallback := exifDescriptionFallback(payload.Descriptions); fallback != "" {
			args = append(args, "-EXIF:ImageDescription="+fallback)
		}
	}

	if err := exif.UpdateFile(path, args...); err != nil {
		return err
	}

	after, err := ReadPreservedTags(path)
	if err != nil {
		return err
	}
	if after != before {
		return fmt.Errorf("metadata write verification failed: unrelated fields changed in %q", path)
	}

	return nil
}
