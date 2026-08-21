package utils

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/disintegration/imaging"
)

// OptimizeImage resizes an image to a maximum width (maintaining aspect ratio) and compresses it.
// Returns a buffer that can be streamed to R2.
func OptimizeImage(reader io.Reader, filename string, maxWidth int) (*bytes.Buffer, error) {
	// Decode the image
	img, err := imaging.Decode(reader, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	// Resize if width is larger than maxWidth
	bounds := img.Bounds()
	if bounds.Dx() > maxWidth {
		img = imaging.Resize(img, maxWidth, 0, imaging.Lanczos)
	}

	// Create a buffer to hold the compressed image
	buf := new(bytes.Buffer)

	// Determine format from filename
	ext := strings.ToLower(filename)
	if strings.HasSuffix(ext, ".png") {
		err = imaging.Encode(buf, img, imaging.PNG)
	} else {
		// Default to JPEG for compression benefits
		err = imaging.Encode(buf, img, imaging.JPEG, imaging.JPEGQuality(80))
	}

	if err != nil {
		return nil, fmt.Errorf("failed to encode image: %w", err)
	}

	return buf, nil
}
