package conversion

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFlip(t *testing.T) {
	require.Equal(t, "png", flip("jpg"))
	require.Equal(t, "jpg", flip("png"))
}

func TestDetectFormatRejectsNonImage(t *testing.T) {
	_, _, err := detectFormat([]byte("not an image"))
	require.ErrorIs(t, err, ErrUnsupportedType)
}

func TestDetectFormatJPEG(t *testing.T) {
	// JPEG magic bytes
	buf := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	for i := 0; i < 64; i++ {
		buf = append(buf, 0)
	}
	f, ct, err := detectFormat(buf)
	require.NoError(t, err)
	require.Equal(t, "jpg", f)
	require.Equal(t, "image/jpeg", ct)
}

func TestDetectFormatPNG(t *testing.T) {
	// PNG signature
	buf := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	for i := 0; i < 64; i++ {
		buf = append(buf, 0)
	}
	f, ct, err := detectFormat(buf)
	require.NoError(t, err)
	require.Equal(t, "png", f)
	require.Equal(t, "image/png", ct)
}
