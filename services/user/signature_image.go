package user

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // registers the JPEG decoder
	"image/png"
)

// Signature images (2026-11-12).
//
// An upload is decoded, its white or near-white background made transparent so the
// signature sits on the document's signature line, trimmed to the ink, and stored as
// PNG. Re-encoding also drops anything else the file carried (metadata, a payload).

// MaxSignatureUploadBytes caps one signature upload. A scan is well under this.
const MaxSignatureUploadBytes = 2 << 20 // 2 MiB

// maxSignatureSide caps either side of the decoded image, checked before decoding so
// a small file claiming huge dimensions cannot exhaust memory.
const maxSignatureSide = 4000

// paperThreshold: a pixel whose every channel is at least this light counts as paper.
const paperThreshold = 230

// inkAlpha: a pixel more opaque than this counts as ink when trimming.
const inkAlpha = 16

var (
	ErrSignatureNotAnImage = errors.New("the signature must be a PNG or JPEG image")
	ErrSignatureTooLarge   = errors.New("the signature image is too large; keep each side under 4000 pixels")
	ErrSignatureBlank      = errors.New("the signature image is blank")
)

// SignatureContentTypes are what an upload may be, for the file picker.
var SignatureContentTypes = []string{"image/png", "image/jpeg"}

// ProcessSignature validates an uploaded image and returns it as a trimmed PNG with
// a transparent background, plus its size.
func ProcessSignature(content []byte) ([]byte, int, int, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, 0, 0, ErrSignatureNotAnImage
	}
	if config.Width > maxSignatureSide || config.Height > maxSignatureSide {
		return nil, 0, 0, ErrSignatureTooLarge
	}

	decoded, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, 0, 0, ErrSignatureNotAnImage
	}

	ink := clearPaper(decoded)

	bounds, ok := inkBounds(ink)
	if !ok {
		return nil, 0, 0, ErrSignatureBlank
	}

	trimmed := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(trimmed, trimmed.Bounds(), ink, bounds.Min, draw.Src)

	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, trimmed); err != nil {
		return nil, 0, 0, err
	}

	return out.Bytes(), bounds.Dx(), bounds.Dy(), nil
}

// clearPaper copies the image into NRGBA, making paper-coloured pixels transparent.
func clearPaper(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			if c.R >= paperThreshold && c.G >= paperThreshold && c.B >= paperThreshold {
				c.A = 0
			}
			dst.SetNRGBA(x-b.Min.X, y-b.Min.Y, c)
		}
	}

	return dst
}

// inkBounds is the smallest rectangle holding every visible pixel.
func inkBounds(img *image.NRGBA) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A <= inkAlpha {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}

	if maxX < minX {
		return image.Rectangle{}, false
	}

	return image.Rect(minX, minY, maxX+1, maxY+1), true
}
