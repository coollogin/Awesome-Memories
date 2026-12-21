package face_detection

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
)

func loadFaceImageData(imagePath string) ([]byte, error) {
	file, err := os.Open(imagePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, err := jpeg.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decode image %q: %w", imagePath, err)
	}

	bounds := img.Bounds()
	rgb := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgb, rgb.Bounds(), img, bounds.Min, draw.Src)

	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, rgb, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("encode image %q: %w", imagePath, err)
	}

	return buffer.Bytes(), nil
}
