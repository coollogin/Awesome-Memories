package face_detection

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func jpegSOFComponents(t *testing.T, data []byte) int {
	t.Helper()
	require.Greater(t, len(data), 2)
	require.Equal(t, []byte{0xFF, 0xD8}, data[:2])

	for i := 2; i+1 < len(data); {
		if data[i] != 0xFF {
			i++
			continue
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			break
		}
		marker := data[i]
		i++
		if marker == 0xD9 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		require.LessOrEqual(t, i+2, len(data))
		length := int(data[i])<<8 | int(data[i+1])
		if (marker >= 0xC0 && marker <= 0xC3) || (marker >= 0xC5 && marker <= 0xC7) || (marker >= 0xC9 && marker <= 0xCB) || (marker >= 0xCD && marker <= 0xCF) {
			require.LessOrEqual(t, i+7, len(data))
			return int(data[i+7])
		}
		i += length
	}
	t.Fatal("JPEG SOF marker not found")
	return 0
}

func writeTestJPEG(t *testing.T, img image.Image, quality int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.jpg")
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}))
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
	return path
}

func TestLoadFaceImageDataConvertsGrayscaleJPEGToThreeComponents(t *testing.T) {
	source := image.NewGray(image.Rect(0, 0, 16, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			source.SetGray(x, y, color.Gray{Y: 160})
		}
	}
	sourcePath := writeTestJPEG(t, source, 90)
	sourceBytes, err := os.ReadFile(sourcePath)
	require.NoError(t, err)
	require.Equal(t, 1, jpegSOFComponents(t, sourceBytes))

	data, err := loadFaceImageData(sourcePath)
	require.NoError(t, err)
	require.Equal(t, 3, jpegSOFComponents(t, data))

	decoded, err := jpeg.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 16, 12), decoded.Bounds())
	r, g, b, _ := decoded.At(8, 6).RGBA()
	require.InDelta(t, 160, int(r>>8), 3)
	require.InDelta(t, 160, int(g>>8), 3)
	require.InDelta(t, 160, int(b>>8), 3)
}

func TestLoadFaceImageDataPreservesColorJPEGDimensionsAndColors(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 220, G: 40, B: 30, A: 255})
		}
	}
	sourcePath := writeTestJPEG(t, source, 90)

	data, err := loadFaceImageData(sourcePath)
	require.NoError(t, err)
	require.Equal(t, 3, jpegSOFComponents(t, data))

	decoded, err := jpeg.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 20, 10), decoded.Bounds())
	r, g, b, _ := decoded.At(10, 5).RGBA()
	require.InDelta(t, 220, int(r>>8), 12)
	require.InDelta(t, 40, int(g>>8), 12)
	require.InDelta(t, 30, int(b>>8), 12)
}

func TestLoadFaceImageDataReturnsErrorForInvalidImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.jpg")
	require.NoError(t, os.WriteFile(path, []byte("not a jpeg"), 0o600))

	_, err := loadFaceImageData(path)
	require.Error(t, err)
}
