package service

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
)

const (
	MaxWorkoutImages           = 10
	MaxWorkoutImageUploadBytes = 10 << 20 // 10 MiB
	MaxWorkoutImageDimension   = 8192
	TargetWorkoutImageMaxSide  = 1920
)

var (
	ErrWorkoutImageTooLarge    = errors.New("workout image exceeds maximum allowed size (10 MB)")
	ErrUnsupportedWorkoutImage = errors.New("unsupported workout image format; allowed formats are PNG, JPEG, and GIF")
	ErrInvalidWorkoutImgBounds = errors.New("invalid workout image dimensions")
	ErrWorkoutImageLimit       = errors.New("workout image limit exceeded")
)

// NormalizeWorkoutImage validates an uploaded workout photo, scales it to fit within 1920x1920,
// and re-encodes it (JPEG 85 for JPEG inputs, PNG for PNG/GIF inputs) to strip EXIF metadata.
func NormalizeWorkoutImage(raw []byte) ([]byte, string, error) {
	if len(raw) == 0 {
		return nil, "", ErrUnsupportedWorkoutImage
	}
	if len(raw) > MaxWorkoutImageUploadBytes {
		return nil, "", ErrWorkoutImageTooLarge
	}

	contentType := http.DetectContentType(raw)
	switch contentType {
	case "image/png", "image/jpeg", "image/gif":
	default:
		return nil, "", ErrUnsupportedWorkoutImage
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedWorkoutImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxWorkoutImageDimension || cfg.Height > MaxWorkoutImageDimension {
		return nil, "", ErrInvalidWorkoutImgBounds
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedWorkoutImage, err)
	}

	dst := scaleImageToMaxSide(src, TargetWorkoutImageMaxSide)
	var out bytes.Buffer
	if contentType == "image/jpeg" {
		if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}); err != nil {
			return nil, "", err
		}
		return out.Bytes(), "image/jpeg", nil
	}

	if err := png.Encode(&out, dst); err != nil {
		return nil, "", err
	}
	return out.Bytes(), "image/png", nil
}
