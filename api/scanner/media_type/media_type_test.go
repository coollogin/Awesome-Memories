package media_type

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/photoview/photoview/api/test_utils"
)

func TestMain(m *testing.M) {
	test_utils.IntegrationTestRun(m)
}

func TestGetMediaType(t *testing.T) {
	mediaPath := test_utils.PathFromAPIRoot("scanner", "test_media", "real_media")

	tests := []struct {
		filepath string
		filetype MediaType
	}{
		{"file.pdf", mediaType("text/plain")},

		{"bmp.bmp", TypeBMP},
		{"gif.gif", TypeGIF},
		{"jpeg.jpg", TypeJPEG},
		{"png.png", TypePNG},
		{"webp.webp", TypeWebP},

		{"heif.heif", mediaType("image/heic")},
		{"jpg2000.jp2", mediaType("image/jp2")},
		{"tiff.tiff", mediaType("image/tiff")},
		{"cr3.cr3", mediaType("image/x-canon-cr3")},

		{"mp4.mp4", TypeMP4},
		{"ogg.ogg", TypeOGG},
		{"mpeg.mpg", TypeMPEG},
		{"webm.webm", TypeWEBM},

		{"avi.avi", mediaType("video/x-msvideo")},
		{"mkv.mkv", mediaType("video/x-matroska")},
		{"quicktime.mov", mediaType("video/quicktime")},
		{"wmv.wmv", mediaType("video/x-ms-wmv")},
	}

	var wg sync.WaitGroup
	defer wg.Wait()

	for _, tc := range tests {
		wg.Add(1)
		input, want := tc.filepath, tc.filetype

		go func() {
			defer wg.Done()

			path := filepath.Join(mediaPath, input)

			got := GetMediaType(path)
			if got != want {
				t.Errorf("magic.Type(%q) = %v, want: %v", path, got, want)
			}
		}()
	}
}

type boolImage bool

const isImage boolImage = true

type boolVideo bool

const isVideo boolVideo = true

type boolWebCompatible bool

const isWebCompatible boolWebCompatible = true

type boolSupport bool

const isSupport boolSupport = true

func TestMediaTypeNoDeps(t *testing.T) {
	tests := []struct {
		mtype               MediaType
		wantIsImage         boolImage
		wantIsVideo         boolVideo
		wantIsWebCompatible boolWebCompatible
		wantIsSupport       boolSupport
	}{
		// Unknown and unsupported types
		{TypeUnknown, !isImage, !isVideo, !isWebCompatible, !isSupport},
		{mediaType("application/pdf"), !isImage, !isVideo, !isWebCompatible, !isSupport},

		// Raw media types
		{mediaType("image/some-raw-type"), isImage, !isVideo, !isWebCompatible, isSupport},
		{mediaType("video/some-video-type"), !isImage, isVideo, !isWebCompatible, isSupport},

		// Generic types
		{TypeImage, isImage, !isVideo, !isWebCompatible, isSupport},
		{TypeVideo, !isImage, isVideo, !isWebCompatible, isSupport},

		// Web-compatible image types
		{TypeJPEG, isImage, !isVideo, isWebCompatible, isSupport},
		{TypePNG, isImage, !isVideo, isWebCompatible, isSupport},
		{TypeWebP, isImage, !isVideo, isWebCompatible, isSupport},
		{TypeBMP, isImage, !isVideo, isWebCompatible, isSupport},
		{TypeGIF, isImage, !isVideo, isWebCompatible, isSupport},

		// Web-compatible video types
		{TypeMP4, !isImage, isVideo, isWebCompatible, isSupport},
		{TypeMPEG, !isImage, isVideo, isWebCompatible, isSupport},
		{TypeOGG, !isImage, isVideo, isWebCompatible, isSupport},
		{TypeWEBM, !isImage, isVideo, isWebCompatible, isSupport},
	}

	for _, tc := range tests {
		gotImage := tc.mtype.IsImage()
		if got, want := gotImage, bool(tc.wantIsImage); got != want {
			t.Errorf("MediaType(%q).IsImage() = %v, want: %v", tc.mtype, got, want)
		}

		gotVideo := tc.mtype.IsVideo()
		if got, want := gotVideo, bool(tc.wantIsVideo); got != want {
			t.Errorf("MediaType(%q).IsVideo() = %v, want: %v", tc.mtype, got, want)
		}

		gotWebCompatible := tc.mtype.IsWebCompatible()
		if got, want := gotWebCompatible, bool(tc.wantIsWebCompatible); got != want {
			t.Errorf("MediaType(%q).IsWebCompatible() = %v, want: %v", tc.mtype, got, want)
		}

		gotSupport := tc.mtype.IsSupported()
		if got, want := gotSupport, bool(tc.wantIsSupport); got != want {
			t.Errorf("MediaType(%q).IsSupported() = %v, want: %v", tc.mtype, got, want)
		}
	}
}

func TestGetMediaTypeIgnoresSystemFiles(t *testing.T) {
	dir := t.TempDir()

	// Minimal 512-byte OLE compound-file header, which ExifTool sniffs as image/vnd.fpx.
	content := make([]byte, 512)
	copy(content, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1})

	control := filepath.Join(dir, "thumbs.fpx")
	if err := os.WriteFile(control, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := GetMediaType(control), mediaType("image/vnd.fpx"); got != want {
		t.Fatalf("control file GetMediaType() = %v, want %v", got, want)
	}

	for _, name := range []string{"Thumbs.db", "thumbs.db", "Thumbs.DB", "ehthumbs.db", "ehthumbs_vista.db", "desktop.ini"} {
		filePath := filepath.Join(dir, name)
		if err := os.WriteFile(filePath, content, 0o600); err != nil {
			t.Fatal(err)
		}

		if got, want := GetMediaType(filePath), TypeUnknown; got != want {
			t.Errorf("GetMediaType(%q) = %v, want %v", filePath, got, want)
		}
	}
}

func TestMediaTypeUnknown(t *testing.T) {
	var got MediaType
	if want := TypeUnknown; got != want {
		t.Errorf("MediaType zero value should be TypeUnknown, which is not")
	}
}

func ftypBox(major string, compatible ...string) []byte {
	header := make([]byte, 16+4*len(compatible))
	binary.BigEndian.PutUint32(header[0:4], uint32(len(header)))
	copy(header[4:8], "ftyp")
	copy(header[8:12], major)
	for i, brand := range compatible {
		copy(header[16+4*i:20+4*i], brand)
	}
	return header
}

func ebmlHeader(docType string) []byte {
	header := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	header = append(header, 0x42, 0x82, byte(0x80|len(docType)))
	return append(header, docType...)
}

func asfHeader() []byte {
	return []byte{
		0x30, 0x26, 0xb2, 0x75, 0x8e, 0x66, 0xcf, 0x11,
		0xa6, 0xd9, 0x00, 0xaa, 0x00, 0x62, 0xce, 0x6c,
	}
}

func writeTempFile(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	filePath := filepath.Join(dir, name)
	if err := os.WriteFile(filePath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return filePath
}

func TestSniffMediaType(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		header   []byte
		want     MediaType
		wantOK   bool
	}{
		{"jpeg", "photo.bin", []byte{0xff, 0xd8, 0xff}, TypeJPEG, true},
		{"png", "photo.bin", []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, TypePNG, true},
		{"gif87a", "photo.gif", []byte("GIF87a"), TypeGIF, true},
		{"gif89a", "photo.gif", []byte("GIF89a"), TypeGIF, true},
		{"webp", "photo.webp", []byte("RIFF\x24\x00\x00\x00WEBP"), TypeWebP, true},
		{"bmp", "photo.bmp", append([]byte("BM"), make([]byte, 12)...), TypeBMP, true},
		{"jp2", "photo.jp2", []byte{0x00, 0x00, 0x00, 0x0c, 'j', 'P', ' ', ' ', 0x0d, 0x0a, 0x87, 0x0a}, mediaType("image/jp2"), true},
		{"tiff little endian", "photo.TIFF", []byte{'I', 'I', 0x2a, 0x00}, mediaType("image/tiff"), true},
		{"tiff big endian", "photo.tif", []byte{'M', 'M', 0x00, 0x2a}, mediaType("image/tiff"), true},
		{"raw tiff container falls back", "photo.cr2", []byte{'I', 'I', 0x2a, 0x00}, TypeUnknown, false},
		{"heic", "photo.heif", ftypBox("heic", "mif1", "heic"), mediaType("image/heic"), true},
		{"cr3", "photo.cr3", ftypBox("crx ", "crx ", "isom"), mediaType("image/x-canon-cr3"), true},
		{"mp4", "video.mp4", ftypBox("mp42", "mp42", "isom", "avc1"), TypeMP4, true},
		{"mov", "video.mov", ftypBox("qt  ", "qt  "), mediaType("video/quicktime"), true},
		{"webm", "video.webm", ebmlHeader("webm"), TypeWEBM, true},
		{"mkv", "video.mkv", ebmlHeader("matroska"), mediaType("video/x-matroska"), true},
		{"avi", "video.avi", []byte("RIFF\x80\xbb\x05\x00AVI "), mediaType("video/x-msvideo"), true},
		{"mpeg program stream", "video.mpg", []byte{0x00, 0x00, 0x01, 0xba, 0x21}, TypeMPEG, true},
		{"mpeg video stream", "video.mpg", []byte{0x00, 0x00, 0x01, 0xb3, 0x23}, TypeMPEG, true},
		{"wmv", "video.wmv", asfHeader(), mediaType("video/x-ms-wmv"), true},
		{"asf with unknown extension falls back", "video.asf", asfHeader(), TypeUnknown, false},
		{"ogg falls back", "audio.ogg", []byte("OggS\x00\x02"), TypeUnknown, false},
		{"unknown", "file.bin", []byte("not media"), TypeUnknown, false},
		{"empty", "empty.jpg", nil, TypeUnknown, false},
		{"short jpeg", "photo.jpg", []byte{0xff, 0xd8}, TypeUnknown, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filePath := writeTempFile(t, t.TempDir(), tc.filename, tc.header)
			got, ok := sniffMediaType(filePath)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("sniffMediaType(%q) = (%v, %v), want (%v, %v)", tc.filename, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestGetMediaTypeUsesMagicBytes(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		header   []byte
		want     MediaType
	}{
		{"jpeg regardless of extension", "photo.bin", []byte{0xff, 0xd8, 0xff}, TypeJPEG},
		{"png", "photo.png", []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, TypePNG},
		{"heic", "photo.heic", ftypBox("heic", "mif1", "heic"), mediaType("image/heic")},
		{"mp4", "clip.mp4", ftypBox("mp42", "mp42", "isom"), TypeMP4},
		{"mkv", "clip.mkv", ebmlHeader("matroska"), mediaType("video/x-matroska")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filePath := writeTempFile(t, t.TempDir(), tc.filename, tc.header)
			if got := GetMediaType(filePath); got != tc.want {
				t.Errorf("GetMediaType(%q) = %v, want %v", tc.filename, got, tc.want)
			}
		})
	}

	systemPath := writeTempFile(t, t.TempDir(), "Thumbs.db", []byte{0xff, 0xd8, 0xff})
	if got := GetMediaType(systemPath); got != TypeUnknown {
		t.Errorf("GetMediaType(%q) = %v, want %v", systemPath, got, TypeUnknown)
	}
}

func TestSniffMediaTypeFixtures(t *testing.T) {
	mediaPath := test_utils.PathFromAPIRoot("scanner", "test_media", "real_media")

	tests := []struct {
		file string
		want MediaType
	}{
		{"bmp.bmp", TypeBMP},
		{"gif.gif", TypeGIF},
		{"jpeg.jpg", TypeJPEG},
		{"png.png", TypePNG},
		{"webp.webp", TypeWebP},
		{"heif.heif", mediaType("image/heic")},
		{"jpg2000.jp2", mediaType("image/jp2")},
		{"tiff.tiff", mediaType("image/tiff")},
		{"cr3.cr3", mediaType("image/x-canon-cr3")},
		{"mp4.mp4", TypeMP4},
		{"webm.webm", TypeWEBM},
		{"mpeg.mpg", TypeMPEG},
		{"avi.avi", mediaType("video/x-msvideo")},
		{"mkv.mkv", mediaType("video/x-matroska")},
		{"quicktime.mov", mediaType("video/quicktime")},
		{"wmv.wmv", mediaType("video/x-ms-wmv")},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			got, ok := sniffMediaType(filepath.Join(mediaPath, tc.file))
			if !ok || got != tc.want {
				t.Errorf("sniffMediaType(%q) = (%v, %v), want (%v, true)", tc.file, got, ok, tc.want)
			}
		})
	}

	for _, fallbackFile := range []string{"ogg.ogg", "file.pdf"} {
		t.Run("fallback_"+fallbackFile, func(t *testing.T) {
			if got, ok := sniffMediaType(filepath.Join(mediaPath, fallbackFile)); ok {
				t.Errorf("sniffMediaType(%q) = (%v, true), want fallback to ExifTool", fallbackFile, got)
			}
		})
	}
}

func TestGetMediaTypeFallsBackToExifTool(t *testing.T) {
	mediaPath := test_utils.PathFromAPIRoot("scanner", "test_media", "real_media")
	oggPath := filepath.Join(mediaPath, "ogg.ogg")

	if got, want := GetMediaType(oggPath), TypeOGG; got != want {
		t.Errorf("GetMediaType(%q) = %v, want %v", oggPath, got, want)
	}
}
