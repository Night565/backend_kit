package imageproc

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

const (
	originalQuality = 92
	variantQuality  = 85
)

type Config struct {
	AllowedTypes []string
	Variants     []domain.VariantSpec
	MaxPixels    int64
	MaxDimension int
}

type Processor struct {
	allowed      map[string]struct{}
	variants     []domain.VariantSpec
	maxPixels    int64
	maxDimension int
}

func New(cfg Config) (*Processor, error) {
	if len(cfg.AllowedTypes) == 0 {
		cfg.AllowedTypes = []string{"image/jpeg", "image/png", "image/webp"}
	}
	if len(cfg.Variants) == 0 {
		cfg.Variants = domain.DefaultVariantSpecs()
	}
	if cfg.MaxPixels <= 0 {
		return nil, fmt.Errorf("imageproc: max pixels must be positive")
	}
	if cfg.MaxDimension <= 0 {
		return nil, fmt.Errorf("imageproc: max dimension must be positive")
	}
	if err := domain.ValidateVariantSpecs(cfg.Variants); err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}

	allowed := make(map[string]struct{}, len(cfg.AllowedTypes))
	for _, raw := range cfg.AllowedTypes {
		value := normalizeMIME(raw)
		if _, ok := formatForMIME(value); !ok {
			return nil, fmt.Errorf("imageproc: unsupported media type %q", raw)
		}
		allowed[value] = struct{}{}
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("imageproc: at least one media type is required")
	}

	return &Processor{
		allowed:      allowed,
		variants:     append([]domain.VariantSpec(nil), cfg.Variants...),
		maxPixels:    cfg.MaxPixels,
		maxDimension: cfg.MaxDimension,
	}, nil
}

func (p *Processor) Process(ctx context.Context, data []byte) (ports.ProcessedImage, error) {
	if len(data) == 0 {
		return ports.ProcessedImage{}, ports.ErrInvalidImage
	}
	if err := ctx.Err(); err != nil {
		return ports.ProcessedImage{}, err
	}

	sniffed := normalizeMIME(http.DetectContentType(data))
	if _, ok := p.allowed[sniffed]; !ok {
		return ports.ProcessedImage{}, ports.ErrUnsupported
	}
	expectedFormat, ok := formatForMIME(sniffed)
	if !ok {
		return ports.ProcessedImage{}, ports.ErrUnsupported
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ports.ProcessedImage{}, ports.ErrInvalidImage
	}
	if format != expectedFormat {
		return ports.ProcessedImage{}, ports.ErrUnsupported
	}
	if err := p.checkDimensions(config.Width, config.Height); err != nil {
		return ports.ProcessedImage{}, err
	}

	img, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ports.ProcessedImage{}, ports.ErrInvalidImage
	}
	if decodedFormat != expectedFormat {
		return ports.ProcessedImage{}, ports.ErrUnsupported
	}
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	if err := p.checkDimensions(width, height); err != nil {
		return ports.ProcessedImage{}, err
	}
	if err := ctx.Err(); err != nil {
		return ports.ProcessedImage{}, err
	}

	if expectedFormat == "jpeg" {
		img = applyOrientation(img, jpegOrientation(data))
	}

	outputMIME := outputMIMEFor(expectedFormat, img)
	original, err := encodeImage(img, outputMIME, originalQuality)
	if err != nil {
		return ports.ProcessedImage{}, err
	}
	result := ports.ProcessedImage{
		Original: ports.ImageOutput{
			Name:   domain.VariantOriginal,
			MIME:   outputMIME,
			Data:   original,
			Width:  img.Bounds().Dx(),
			Height: img.Bounds().Dy(),
		},
		Variants: make([]ports.ImageOutput, 0, len(p.variants)+1),
	}
	result.Variants = append(result.Variants, result.Original)

	for _, spec := range p.variants {
		if err := ctx.Err(); err != nil {
			return ports.ProcessedImage{}, err
		}
		resized := fit(img, spec.LongEdge)
		encoded, err := encodeImage(resized, outputMIME, variantQuality)
		if err != nil {
			return ports.ProcessedImage{}, err
		}
		result.Variants = append(result.Variants, ports.ImageOutput{
			Name:   spec.Name,
			MIME:   outputMIME,
			Data:   encoded,
			Width:  resized.Bounds().Dx(),
			Height: resized.Bounds().Dy(),
		})
	}

	return result, nil
}

func (p *Processor) checkDimensions(width, height int) error {
	if width <= 0 || height <= 0 {
		return ports.ErrInvalidImage
	}
	if width > p.maxDimension || height > p.maxDimension {
		return ports.ErrImageTooLarge
	}
	if int64(width)*int64(height) > p.maxPixels {
		return ports.ErrImageTooLarge
	}
	return nil
}

func fit(img image.Image, longEdge int) image.Image {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longest := width
	if height > longest {
		longest = height
	}
	if longest <= longEdge {
		return img
	}
	scale := float64(longEdge) / float64(longest)
	newWidth := int(math.Round(float64(width) * scale))
	newHeight := int(math.Round(float64(height) * scale))
	if newWidth < 1 {
		newWidth = 1
	}
	if newHeight < 1 {
		newHeight = 1
	}

	dst := image.NewNRGBA(image.Rect(0, 0, newWidth, newHeight))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Src, nil)
	return dst
}

func encodeImage(img image.Image, mime string, quality int) ([]byte, error) {
	var buffer bytes.Buffer
	switch mime {
	case "image/jpeg":
		if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, fmt.Errorf("imageproc: encode jpeg: %w", err)
		}
	case "image/png":
		encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := encoder.Encode(&buffer, img); err != nil {
			return nil, fmt.Errorf("imageproc: encode png: %w", err)
		}
	default:
		return nil, fmt.Errorf("imageproc: unsupported output type %q", mime)
	}
	return buffer.Bytes(), nil
}

func outputMIMEFor(format string, img image.Image) string {
	switch format {
	case "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "webp":
		if hasAlpha(img) {
			return "image/png"
		}
		return "image/jpeg"
	default:
		return ""
	}
}

func hasAlpha(img image.Image) bool {
	if _, ok := img.(*image.YCbCr); ok {
		return false
	}
	if opaque, ok := img.(interface{ Opaque() bool }); ok {
		return !opaque.Opaque()
	}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := img.At(x, y).RGBA()
			if alpha != 0xffff {
				return true
			}
		}
	}
	return false
}

func normalizeMIME(raw string) string {
	value := strings.TrimSpace(strings.ToLower(raw))
	if index := strings.IndexByte(value, ';'); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}
	return value
}

func formatForMIME(mime string) (string, bool) {
	switch mime {
	case "image/jpeg":
		return "jpeg", true
	case "image/png":
		return "png", true
	case "image/webp":
		return "webp", true
	default:
		return "", false
	}
}
