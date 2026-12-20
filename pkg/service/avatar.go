package service

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/http"

	"golang.org/x/image/draw"
)

const (
	MaxAvatarUploadBytes = 5 << 20 // 5 MiB
	MaxAvatarDimension   = 4096
	TargetAvatarMaxSide  = 512
)

var (
	ErrAvatarTooLarge      = errors.New("avatar image exceeds maximum allowed size")
	ErrUnsupportedAvatar   = errors.New("unsupported avatar image format; allowed formats are PNG, JPEG, and GIF")
	ErrInvalidAvatarBounds = errors.New("invalid avatar image dimensions")
)

// NormalizeAvatarImage validates an uploaded image, scales it to fit within 512x512,
// and re-encodes it as PNG to strip metadata (including EXIF) and guarantee a safe format.
func NormalizeAvatarImage(raw []byte) ([]byte, string, error) {
	if len(raw) == 0 {
		return nil, "", ErrUnsupportedAvatar
	}
	if len(raw) > MaxAvatarUploadBytes {
		return nil, "", ErrAvatarTooLarge
	}

	contentType := http.DetectContentType(raw)
	switch contentType {
	case "image/png", "image/jpeg", "image/gif":
	default:
		return nil, "", ErrUnsupportedAvatar
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedAvatar, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxAvatarDimension || cfg.Height > MaxAvatarDimension {
		return nil, "", ErrInvalidAvatarBounds
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedAvatar, err)
	}

	dst := scaleImageToMaxSide(src, TargetAvatarMaxSide)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, "", err
	}

	return out.Bytes(), "image/png", nil
}

func scaleImageToMaxSide(src image.Image, maxSide int) image.Image {
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= maxSide && h <= maxSide {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Copy(dst, image.Point{}, src, bounds, draw.Src, nil)
		return dst
	}

	var newW, newH int
	if w >= h {
		newW = maxSide
		newH = max(1, (h*maxSide)/w)
	} else {
		newH = maxSide
		newW = max(1, (w*maxSide)/h)
	}

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, draw.Over, nil)
	return dst
}
