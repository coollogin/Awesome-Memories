package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreservedTagSliceFiltersMutableAndVolatileKeys(t *testing.T) {
	raw := map[string]any{
		"SourceFile":               "photo.jpg",
		"File:FileSize":            "1 kB",
		"ExifTool:ExifToolVersion": "13.25",
		"System:FileName":          "photo.jpg",
		"Composite:ImageSize":      "100x100",
		"XMP-dc:Subject":           []string{"tag"},
		"XMP-dc:Description-en":    "English",
		"IPTC:Keywords":            "keyword",
		"IFD0:ImageDescription":    "legacy",
		"EXIF:ImageDescription":    "legacy",
		"XMP-xmp:MetadataDate":     "2026-12-16T10:00:00Z",
		"XMP-x:XMPToolkit":         "Image::ExifTool 13.25",
		"IPTC:CodedCharacterSet":   "UTF8",
		"IFD0:StripOffsets":        8,
		"RIFF:WebP_Flags":          "XMP, EXIF",
		"XMP-photoshop:City":       "Paris",
	}

	filtered := preservedTagSlice(raw)
	require.Contains(t, filtered, `"XMP-photoshop:City":"Paris"`)
	require.Contains(t, filtered, `"XMP-xmp:MetadataDate":"2026-12-16T10:00:00Z"`)
	for _, excluded := range []string{
		"SourceFile",
		"File:FileSize",
		"ExifTool:ExifToolVersion",
		"System:FileName",
		"Composite:ImageSize",
		"XMP-dc:Subject",
		"XMP-dc:Description-en",
		"IPTC:Keywords",
		"IFD0:ImageDescription",
		"EXIF:ImageDescription",
	} {
		require.NotContains(t, filtered, excluded)
	}

	raw["XMP-photoshop:City"] = "Rome"
	require.NotEqual(t, filtered, preservedTagSlice(raw))
}
