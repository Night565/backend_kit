package imageproc

import (
	"bytes"
	"context"
	"encoding/binary"
	stderrors "errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

func TestProcessPNGGeneratesVariants(t *testing.T) {
	processor := newProcessor(t, 10_000_000)
	data := encodePNG(t, 800, 600, false)

	result, err := processor.Process(context.Background(), data)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result.Original.MIME != "image/png" {
		t.Fatalf("original MIME = %q", result.Original.MIME)
	}
	if result.Original.Width != 800 || result.Original.Height != 600 {
		t.Fatalf("original dimensions = %dx%d", result.Original.Width, result.Original.Height)
	}
	if len(result.Variants) != 3 {
		t.Fatalf("variants = %d, want 3", len(result.Variants))
	}
	thumb := findVariant(t, result.Variants, "thumb")
	if thumb.Width != 400 || thumb.Height != 300 {
		t.Fatalf("thumb dimensions = %dx%d", thumb.Width, thumb.Height)
	}
	large := findVariant(t, result.Variants, "large")
	if large.Width != 800 || large.Height != 600 {
		t.Fatalf("large must not upscale: %dx%d", large.Width, large.Height)
	}
}

func TestProcessAppliesJPEGOrientation(t *testing.T) {
	processor := newProcessor(t, 10_000_000)
	data := withExifOrientation(encodeJPEG(t, 4, 2), 6)

	if got := jpegOrientation(data); got != 6 {
		t.Fatalf("jpegOrientation() = %d, want 6", got)
	}
	result, err := processor.Process(context.Background(), data)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result.Original.Width != 2 || result.Original.Height != 4 {
		t.Fatalf("oriented dimensions = %dx%d, want 2x4", result.Original.Width, result.Original.Height)
	}
}

func TestProcessKeepsAlphaAsPNG(t *testing.T) {
	processor := newProcessor(t, 10_000_000)
	result, err := processor.Process(context.Background(), encodePNG(t, 10, 10, true))
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result.Original.MIME != "image/png" {
		t.Fatalf("original MIME = %q, want image/png", result.Original.MIME)
	}
}

func TestProcessRejectsUnsupportedAndOversized(t *testing.T) {
	processor := newProcessor(t, 1000)

	if _, err := processor.Process(context.Background(), []byte("GIF89a not allowed")); !stderrors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("unsupported error = %v", err)
	}
	if _, err := processor.Process(context.Background(), []byte("not an image at all")); !stderrors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("text error = %v", err)
	}
	if _, err := processor.Process(context.Background(), encodePNG(t, 100, 100, false)); !stderrors.Is(err, ports.ErrImageTooLarge) {
		t.Fatalf("pixel limit error = %v", err)
	}
	if _, err := processor.Process(context.Background(), []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}); !stderrors.Is(err, ports.ErrInvalidImage) && !stderrors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("truncated error = %v", err)
	}
}

func TestProcessRejectsDisallowedType(t *testing.T) {
	processor, err := New(Config{
		AllowedTypes: []string{"image/png"},
		MaxPixels:    10_000_000,
		MaxDimension: 4096,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := processor.Process(context.Background(), encodeJPEG(t, 10, 10)); !stderrors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("error = %v", err)
	}
}

func TestNewValidatesConfig(t *testing.T) {
	if _, err := New(Config{MaxPixels: -1}); err == nil {
		t.Fatal("expected an error for negative pixels")
	}
	if _, err := New(Config{MaxPixels: 10, AllowedTypes: []string{"image/gif"}}); err == nil {
		t.Fatal("expected an error for unsupported type")
	}
	if _, err := New(Config{MaxPixels: 10, Variants: []domain.VariantSpec{{Name: "bad name", LongEdge: 10}}}); err == nil {
		t.Fatal("expected an error for invalid variant")
	}
}

func newProcessor(t *testing.T, maxPixels int64) *Processor {
	t.Helper()
	processor, err := New(Config{
		MaxPixels:    maxPixels,
		MaxDimension: 4096,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return processor
}

func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	data, err := encodeJPEGData(width, height)
	if err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return data
}

func encodeJPEGData(width, height int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func encodePNG(t *testing.T, width, height int, alpha bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8(255)
			if alpha && x == 0 && y == 0 {
				value = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 200, B: 100, A: value})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func withExifOrientation(data []byte, orientation uint16) []byte {
	payload := []byte("Exif\x00\x00")
	tiff := make([]byte, 8)
	copy(tiff[:2], "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 42)
	binary.LittleEndian.PutUint32(tiff[4:8], 8)

	ifd := make([]byte, 18)
	binary.LittleEndian.PutUint16(ifd[0:2], 1)
	binary.LittleEndian.PutUint16(ifd[2:4], 0x0112)
	binary.LittleEndian.PutUint16(ifd[4:6], 3)
	binary.LittleEndian.PutUint32(ifd[6:10], 1)
	binary.LittleEndian.PutUint16(ifd[10:12], orientation)
	binary.LittleEndian.PutUint32(ifd[14:18], 0)
	tiff = append(tiff, ifd...)
	payload = append(payload, tiff...)

	segment := make([]byte, 4+len(payload))
	segment[0], segment[1] = 0xff, 0xe1
	binary.BigEndian.PutUint16(segment[2:4], uint16(len(payload)+2))
	copy(segment[4:], payload)

	result := make([]byte, 0, len(data)+len(segment))
	result = append(result, data[:2]...)
	result = append(result, segment...)
	result = append(result, data[2:]...)
	return result
}

func findVariant(t *testing.T, variants []ports.ImageOutput, name string) ports.ImageOutput {
	t.Helper()
	for _, variant := range variants {
		if variant.Name == name {
			return variant
		}
	}
	t.Fatalf("variant %q not found", name)
	return ports.ImageOutput{}
}

func FuzzJPEGOrientation(f *testing.F) {
	f.Add([]byte{0xff, 0xd8, 0xff, 0xd9})
	seed, err := encodeJPEGData(1, 1)
	if err == nil {
		f.Add(withExifOrientation(seed, 3))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = jpegOrientation(data)
	})
}

func FuzzTIFFOrientation(f *testing.F) {
	f.Add([]byte("II\x2a\x00\x08\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = tiffOrientation(data)
	})
}

func TestApplyOrientationAllCases(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	colors := []color.NRGBA{
		{R: 1, A: 255}, {R: 2, A: 255},
		{R: 3, A: 255}, {R: 4, A: 255},
		{R: 5, A: 255}, {R: 6, A: 255},
	}
	for index := 0; index < 6; index++ {
		src.SetNRGBA(index%2, index/2, colors[index])
	}

	tests := []struct {
		orientation   int
		width, height int
		corner        uint8
	}{
		{orientation: 1, width: 2, height: 3, corner: 1},
		{orientation: 2, width: 2, height: 3, corner: 2},
		{orientation: 3, width: 2, height: 3, corner: 6},
		{orientation: 4, width: 2, height: 3, corner: 5},
		{orientation: 5, width: 3, height: 2, corner: 1},
		{orientation: 6, width: 3, height: 2, corner: 5},
		{orientation: 7, width: 3, height: 2, corner: 6},
		{orientation: 8, width: 3, height: 2, corner: 2},
	}
	for _, test := range tests {
		result := applyOrientation(src, test.orientation)
		if result.Bounds().Dx() != test.width || result.Bounds().Dy() != test.height {
			t.Fatalf("orientation %d dimensions = %dx%d, want %dx%d",
				test.orientation, result.Bounds().Dx(), result.Bounds().Dy(), test.width, test.height)
		}
		red, _, _, alpha := result.At(0, 0).RGBA()
		if uint8(red>>8) != test.corner || uint8(alpha>>8) != 255 {
			t.Fatalf("orientation %d corner = %d/%d, want %d/255",
				test.orientation, red>>8, alpha>>8, test.corner)
		}
	}
}
