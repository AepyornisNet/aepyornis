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

func TestNormalizeAvatarImage(t *testing.T) {
	t.Run("accepts small PNG and preserves dimensions", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 128, 64))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, img))

		normalized, ct, err := NormalizeAvatarImage(buf.Bytes())
		require.NoError(t, err)
		assert.Equal(t, "image/png", ct)

		cfg, _, err := image.DecodeConfig(bytes.NewReader(normalized))
		require.NoError(t, err)
		assert.Equal(t, 128, cfg.Width)
		assert.Equal(t, 64, cfg.Height)
	})

	t.Run("downscales large JPEG to fit 512x512 PNG", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 1024, 512))
		var buf bytes.Buffer
		require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}))

		normalized, ct, err := NormalizeAvatarImage(buf.Bytes())
		require.NoError(t, err)
		assert.Equal(t, "image/png", ct)

		cfg, format, err := image.DecodeConfig(bytes.NewReader(normalized))
		require.NoError(t, err)
		assert.Equal(t, "png", format)
		assert.Equal(t, 512, cfg.Width)
		assert.Equal(t, 256, cfg.Height)
	})

	t.Run("rejects non-image payload", func(t *testing.T) {
		_, _, err := NormalizeAvatarImage([]byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"))
		require.ErrorIs(t, err, ErrUnsupportedAvatar)
	})

	t.Run("rejects oversized payload", func(t *testing.T) {
		oversize := make([]byte, MaxAvatarUploadBytes+1)
		_, _, err := NormalizeAvatarImage(oversize)
		require.ErrorIs(t, err, ErrAvatarTooLarge)
	})
}
