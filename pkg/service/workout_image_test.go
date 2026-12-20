package service

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeWorkoutImage(t *testing.T) {
	t.Run("accepts PNG and preserves small dimensions", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 320, 240))
		img.Set(0, 0, color.RGBA{R: 120, G: 200, B: 80, A: 255})
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, img))

		normalized, ct, err := NormalizeWorkoutImage(buf.Bytes())
		require.NoError(t, err)
		assert.Equal(t, "image/png", ct)

		cfg, format, err := image.DecodeConfig(bytes.NewReader(normalized))
		require.NoError(t, err)
		assert.Equal(t, "png", format)
		assert.Equal(t, 320, cfg.Width)
		assert.Equal(t, 240, cfg.Height)
	})

	t.Run("downscales large JPEG to fit 1920px and keeps JPEG", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 2400, 1200))
		var buf bytes.Buffer
		require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}))

		normalized, ct, err := NormalizeWorkoutImage(buf.Bytes())
		require.NoError(t, err)
		assert.Equal(t, "image/jpeg", ct)

		cfg, format, err := image.DecodeConfig(bytes.NewReader(normalized))
		require.NoError(t, err)
		assert.Equal(t, "jpeg", format)
		assert.Equal(t, 1920, cfg.Width)
		assert.Equal(t, 960, cfg.Height)
	})

	t.Run("rejects non-image payload", func(t *testing.T) {
		_, _, err := NormalizeWorkoutImage([]byte("<svg></svg>"))
		require.ErrorIs(t, err, ErrUnsupportedWorkoutImage)
	})

	t.Run("rejects oversized payload", func(t *testing.T) {
		oversize := make([]byte, MaxWorkoutImageUploadBytes+1)
		_, _, err := NormalizeWorkoutImage(oversize)
		require.ErrorIs(t, err, ErrWorkoutImageTooLarge)
	})
}
