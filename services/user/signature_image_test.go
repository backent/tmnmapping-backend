package user_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	serviceUser "github.com/malikabdulaziz/tmn-backend/services/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Signature image processing (2026-11-12).

// scan draws a dark stroke from (x0,y0) to (x1,y1) on white paper.
func scan(t *testing.T, w, h, x0, y0, x1, y1 int, encode func(*bytes.Buffer, image.Image) error) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.White)
		}
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 30, B: 90, A: 255})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, encode(&buf, img))

	return buf.Bytes()
}

func encodePNG(buf *bytes.Buffer, img image.Image) error { return png.Encode(buf, img) }

func encodeJPEG(buf *bytes.Buffer, img image.Image) error {
	return jpeg.Encode(buf, img, &jpeg.Options{Quality: 95})
}

func TestProcessSignature_TrimsToTheInkAndClearsThePaper(t *testing.T) {
	out, width, height, err := serviceUser.ProcessSignature(scan(t, 400, 200, 100, 50, 299, 89, encodePNG))
	require.NoError(t, err)

	assert.Equal(t, 200, width)
	assert.Equal(t, 40, height)

	decoded, format, err := image.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, "png", format)
	assert.Equal(t, image.Rect(0, 0, 200, 40), decoded.Bounds())

	_, _, _, alpha := decoded.At(10, 10).RGBA()
	assert.NotZero(t, alpha, "the ink stays opaque")
}

// A scanned JPEG has no transparency: its white paper must become transparent, or
// it prints as a white box over the signature line.
func TestProcessSignature_MakesAJpegScansPaperTransparent(t *testing.T) {
	// A stroke with paper left inside the trimmed area: a 2px frame around a white hole.
	img := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			ink := (x >= 20 && x <= 79 && (y == 10 || y == 11 || y == 48 || y == 49)) ||
				(y >= 10 && y <= 49 && (x == 20 || x == 21 || x == 78 || x == 79))
			if ink {
				img.Set(x, y, color.Black)
			} else {
				img.Set(x, y, color.White)
			}
		}
	}
	var buf bytes.Buffer
	require.NoError(t, encodeJPEG(&buf, img))

	out, _, _, err := serviceUser.ProcessSignature(buf.Bytes())
	require.NoError(t, err)

	decoded, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	_, _, _, alpha := decoded.At(decoded.Bounds().Dx()/2, decoded.Bounds().Dy()/2).RGBA()
	assert.Zero(t, alpha, "paper inside the signature is transparent")
}

func TestProcessSignature_RefusesABlankImage(t *testing.T) {
	_, _, _, err := serviceUser.ProcessSignature(scan(t, 50, 50, -1, -1, -2, -2, encodePNG))
	assert.ErrorIs(t, err, serviceUser.ErrSignatureBlank)
}

func TestProcessSignature_RefusesWhatIsNotAnImage(t *testing.T) {
	_, _, _, err := serviceUser.ProcessSignature([]byte("<svg onload=alert(1)>"))
	assert.ErrorIs(t, err, serviceUser.ErrSignatureNotAnImage)
}

// Dimensions are checked from the header, before the pixels are decoded.
func TestProcessSignature_RefusesHugeDimensions(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 4001, 1))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	_, _, _, err := serviceUser.ProcessSignature(buf.Bytes())
	assert.ErrorIs(t, err, serviceUser.ErrSignatureTooLarge)
}
