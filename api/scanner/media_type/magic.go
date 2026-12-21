package media_type

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const magicHeaderSize = 512

var (
	jpegMagic = []byte{0xff, 0xd8, 0xff}
	pngMagic  = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	gif87a    = []byte("GIF87a")
	gif89a    = []byte("GIF89a")
	jp2Magic  = []byte{0x00, 0x00, 0x00, 0x0c, 'j', 'P', ' ', ' ', 0x0d, 0x0a, 0x87, 0x0a}
	tiffLE    = []byte{'I', 'I', 0x2a, 0x00}
	tiffBE    = []byte{'M', 'M', 0x00, 0x2a}
	ebmlMagic = []byte{0x1a, 0x45, 0xdf, 0xa3}
	asfMagic  = []byte{
		0x30, 0x26, 0xb2, 0x75, 0x8e, 0x66, 0xcf, 0x11,
		0xa6, 0xd9, 0x00, 0xaa, 0x00, 0x62, 0xce, 0x6c,
	}
)

var heicBrands = map[string]struct{}{
	"heic": {},
	"heix": {},
	"heim": {},
	"heis": {},
	"hevc": {},
	"hevx": {},
	"mif1": {},
	"msf1": {},
}

var mp4Brands = map[string]struct{}{
	"isom": {},
	"iso2": {},
	"iso3": {},
	"iso4": {},
	"iso5": {},
	"iso6": {},
	"mp41": {},
	"mp42": {},
	"avc1": {},
	"M4V ": {},
	"M4VH": {},
	"M4VP": {},
	"f4v ": {},
	"dash": {},
}

func sniffMediaType(filePath string) (MediaType, bool) {
	file, err := os.Open(filePath)
	if err != nil {
		return TypeUnknown, false
	}
	defer file.Close()

	buf := make([]byte, magicHeaderSize)
	n, err := io.ReadFull(file, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return TypeUnknown, false
	}

	return sniffMediaTypeHeader(buf[:n], filePath)
}

func sniffMediaTypeHeader(header []byte, filePath string) (MediaType, bool) {
	if bytes.HasPrefix(header, jpegMagic) {
		return TypeJPEG, true
	}
	if bytes.HasPrefix(header, pngMagic) {
		return TypePNG, true
	}
	if bytes.HasPrefix(header, gif87a) || bytes.HasPrefix(header, gif89a) {
		return TypeGIF, true
	}
	if bytes.HasPrefix(header, jp2Magic) {
		return mediaType("image/jp2"), true
	}

	if len(header) >= 12 && bytes.Equal(header[0:4], []byte("RIFF")) {
		switch string(header[8:12]) {
		case "WEBP":
			return TypeWebP, true
		case "AVI ":
			return mediaType("video/x-msvideo"), true
		}
	}

	if len(header) >= 14 && header[0] == 'B' && header[1] == 'M' {
		return TypeBMP, true
	}

	if bytes.HasPrefix(header, tiffLE) || bytes.HasPrefix(header, tiffBE) {
		if hasExtension(filePath, ".tif", ".tiff") {
			return mediaType("image/tiff"), true
		}
		return TypeUnknown, false
	}

	if bytes.HasPrefix(header, asfMagic) && hasExtension(filePath, ".wmv") {
		return mediaType("video/x-ms-wmv"), true
	}

	if len(header) >= 4 && header[0] == 0x00 && header[1] == 0x00 && header[2] == 0x01 && (header[3] == 0xba || header[3] == 0xb3) {
		return TypeMPEG, true
	}

	if got, ok := sniffISOBMFF(header); ok {
		return got, true
	}

	return sniffEBML(header)
}

func sniffISOBMFF(header []byte) (MediaType, bool) {
	if len(header) < 16 || !bytes.Equal(header[4:8], []byte("ftyp")) {
		return TypeUnknown, false
	}

	boxSize := int(binary.BigEndian.Uint32(header[0:4]))
	if boxSize < 16 {
		return TypeUnknown, false
	}
	if boxSize > len(header) {
		boxSize = len(header)
	}

	brands := make([]string, 0, 1+(boxSize-16)/4)
	brands = append(brands, string(header[8:12]))
	for offset := 16; offset+4 <= boxSize; offset += 4 {
		brands = append(brands, string(header[offset:offset+4]))
	}

	if hasAnyBrand(brands, "avif", "avis") {
		return TypeUnknown, false
	}
	if hasAnyBrand(brands, "crx ") {
		return mediaType("image/x-canon-cr3"), true
	}
	for _, brand := range brands {
		if _, ok := heicBrands[brand]; ok {
			return mediaType("image/heic"), true
		}
	}
	if hasAnyBrand(brands, "qt  ") {
		return mediaType("video/quicktime"), true
	}
	for _, brand := range brands {
		if _, ok := mp4Brands[brand]; ok {
			return TypeMP4, true
		}
	}

	return TypeUnknown, false
}

func sniffEBML(header []byte) (MediaType, bool) {
	if !bytes.HasPrefix(header, ebmlMagic) {
		return TypeUnknown, false
	}

	for i := 4; i+3 < len(header); i++ {
		if header[i] != 0x42 || header[i+1] != 0x82 {
			continue
		}

		size, sizeBytes, ok := readEBMLVint(header[i+2:])
		if !ok {
			continue
		}
		start := i + 2 + sizeBytes
		if size > len(header)-start {
			return TypeUnknown, false
		}

		switch string(header[start : start+size]) {
		case "webm":
			return TypeWEBM, true
		case "matroska":
			return mediaType("video/x-matroska"), true
		default:
			return TypeUnknown, false
		}
	}

	return TypeUnknown, false
}

func readEBMLVint(data []byte) (int, int, bool) {
	if len(data) == 0 {
		return 0, 0, false
	}

	for n := 1; n <= 8; n++ {
		marker := byte(0x80 >> (n - 1))
		if data[0]&marker == 0 {
			continue
		}
		if len(data) < n {
			return 0, 0, false
		}

		value := int(data[0] & (marker - 1))
		for i := 1; i < n; i++ {
			value = value<<8 | int(data[i])
		}
		return value, n, true
	}

	return 0, 0, false
}

func hasAnyBrand(brands []string, targets ...string) bool {
	for _, brand := range brands {
		for _, target := range targets {
			if brand == target {
				return true
			}
		}
	}
	return false
}

func hasExtension(filePath string, extensions ...string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	for _, candidate := range extensions {
		if ext == candidate {
			return true
		}
	}
	return false
}
