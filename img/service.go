//go:generate go-enum --sql --marshal --file $GOFILE
package img

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"strings"

	"github.com/dsoprea/go-exif/v3"
	exifcommon "github.com/dsoprea/go-exif/v3/common"
	"github.com/marusama/semaphore/v2"
	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
)

// ErrUnsupportedFormat means the given image format is not supported.
var ErrUnsupportedFormat = errors.New("unsupported image format")

// ErrImageTooLarge means the image is too large to create a thumbnail.
var ErrImageTooLarge = errors.New("image too large for thumbnail generation")

// Maximum dimensions for thumbnail generation to prevent server crashes
const (
	MaxImageWidth  = 10000
	MaxImageHeight = 10000
)

// Service
type Service struct {
	sem semaphore.Semaphore
}

func New(workers int) *Service {
	return &Service{
		sem: semaphore.New(workers),
	}
}

// Format is an image file format.
/*
ENUM(
jpeg
png
gif
tiff
bmp
)
*/
type Format int

/*
ENUM(
high
medium
low
)
*/
type Quality int

func (x Quality) scaler() xdraw.Scaler {
	switch x {
	case QualityHigh:
		return xdraw.CatmullRom
	case QualityMedium:
		return xdraw.ApproxBiLinear
	case QualityLow:
		return xdraw.NearestNeighbor
	default:
		return xdraw.ApproxBiLinear
	}
}

/*
ENUM(
fit
fill
)
*/
type ResizeMode int

func (s *Service) FormatFromExtension(ext string) (Format, error) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "jpg", "jpeg":
		return FormatJpeg, nil
	case "png":
		return FormatPng, nil
	case "gif":
		return FormatGif, nil
	case "tif", "tiff":
		return FormatTiff, nil
	case "bmp":
		return FormatBmp, nil
	default:
		return -1, ErrUnsupportedFormat
	}
}

type resizeConfig struct {
	format     Format
	resizeMode ResizeMode
	quality    Quality
}

type Option func(*resizeConfig)

func WithFormat(format Format) Option {
	return func(config *resizeConfig) {
		config.format = format
	}
}

func WithMode(mode ResizeMode) Option {
	return func(config *resizeConfig) {
		config.resizeMode = mode
	}
}

func WithQuality(quality Quality) Option {
	return func(config *resizeConfig) {
		config.quality = quality
	}
}

func (s *Service) Resize(ctx context.Context, in io.Reader, width, height int, out io.Writer, options ...Option) error {
	if err := s.sem.Acquire(ctx, 1); err != nil {
		return err
	}
	defer s.sem.Release(1)

	format, wrappedReader, err := s.detectFormat(in)
	if err != nil {
		return err
	}

	config := resizeConfig{
		format:     format,
		resizeMode: ResizeModeFit,
		quality:    QualityMedium,
	}
	for _, option := range options {
		option(&config)
	}

	if config.quality == QualityLow && format == FormatJpeg {
		thm, newWrappedReader, errThm := getEmbeddedThumbnail(wrappedReader)
		wrappedReader = newWrappedReader
		if errThm == nil {
			_, err = out.Write(thm)
			if err == nil {
				return nil
			}
		}
	}

	img, err := decodeWithOrientation(wrappedReader)
	if err != nil {
		return err
	}

	scaler := config.quality.scaler()
	switch config.resizeMode {
	case ResizeModeFill:
		img = fillImage(img, width, height, scaler)
	case ResizeModeFit:
		fallthrough
	default:
		img = fitImage(img, width, height, scaler)
	}

	return encodeImage(out, img, config.format)
}

func (s *Service) detectFormat(in io.Reader) (Format, io.Reader, error) {
	buf := &bytes.Buffer{}
	r := io.TeeReader(in, buf)

	imgConfig, imgFormat, err := image.DecodeConfig(r)
	if err != nil {
		return 0, nil, fmt.Errorf("%s: %w", err.Error(), ErrUnsupportedFormat)
	}

	// Check if image dimensions exceed maximum allowed size
	if imgConfig.Width > MaxImageWidth || imgConfig.Height > MaxImageHeight {
		return 0, nil, fmt.Errorf("image dimensions %dx%d exceed maximum %dx%d: %w",
			imgConfig.Width, imgConfig.Height, MaxImageWidth, MaxImageHeight, ErrImageTooLarge)
	}

	format, err := ParseFormat(imgFormat)
	if err != nil {
		return 0, nil, ErrUnsupportedFormat
	}

	return format, io.MultiReader(buf, in), nil
}

func decodeWithOrientation(in io.Reader) (image.Image, error) {
	head := make([]byte, 0xffff)
	n, err := io.ReadFull(in, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	head = head[:n]

	orientation := readExifOrientation(head)
	img, _, err := image.Decode(io.MultiReader(bytes.NewReader(head), in))
	if err != nil {
		return nil, err
	}
	return applyOrientation(img, orientation), nil
}

func readExifOrientation(head []byte) int {
	rawExif, err := exif.SearchAndExtractExif(head)
	if err != nil {
		return 1
	}
	im, err := exifcommon.NewIfdMappingWithStandard()
	if err != nil {
		return 1
	}
	_, index, err := exif.Collect(im, exif.NewTagIndex(), rawExif)
	if err != nil || index.RootIfd == nil {
		return 1
	}
	results, err := index.RootIfd.FindTagWithName("Orientation")
	if err != nil || len(results) == 0 {
		return 1
	}
	val, err := results[0].Value()
	if err != nil {
		return 1
	}
	if vals, ok := val.([]uint16); ok && len(vals) > 0 {
		return int(vals[0])
	}
	return 1
}

func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	nrgba := toNRGBA(src)

	swapDims := orientation >= 5
	dstW, dstH := w, h
	if swapDims {
		dstW, dstH = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	for y := 0; y < h; y++ {
		srcRow := y * nrgba.Stride
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2: // flip horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // flip vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW (90 CCW)
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dy*dst.Stride+dx*4:dy*dst.Stride+dx*4+4], nrgba.Pix[srcRow+x*4:srcRow+x*4+4])
		}
	}
	return dst
}

func toNRGBA(src image.Image) *image.NRGBA {
	if nrgba, ok := src.(*image.NRGBA); ok && nrgba.Bounds().Min == (image.Point{}) {
		return nrgba
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func fitImage(src image.Image, maxW, maxH int, scaler xdraw.Scaler) image.Image {
	if maxW <= 0 || maxH <= 0 {
		return src
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 || (srcW <= maxW && srcH <= maxH) {
		return src
	}
	scale := math.Min(float64(maxW)/float64(srcW), float64(maxH)/float64(srcH))
	dstW := max(1, int(math.Round(float64(srcW)*scale)))
	dstH := max(1, int(math.Round(float64(srcH)*scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	scaler.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

func fillImage(src image.Image, targetW, targetH int, scaler xdraw.Scaler) image.Image {
	if targetW <= 0 || targetH <= 0 {
		return src
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return src
	}

	targetAspect := float64(targetW) / float64(targetH)
	srcAspect := float64(srcW) / float64(srcH)

	cropRect := b
	if srcAspect > targetAspect {
		cropW := max(1, int(math.Round(float64(srcH)*targetAspect)))
		offsetX := (srcW - cropW) / 2
		cropRect = image.Rect(b.Min.X+offsetX, b.Min.Y, b.Min.X+offsetX+cropW, b.Max.Y)
	} else if srcAspect < targetAspect {
		cropH := max(1, int(math.Round(float64(srcW)/targetAspect)))
		offsetY := (srcH - cropH) / 2
		cropRect = image.Rect(b.Min.X, b.Min.Y+offsetY, b.Max.X, b.Min.Y+offsetY+cropH)
	}

	dst := image.NewNRGBA(image.Rect(0, 0, targetW, targetH))
	scaler.Scale(dst, dst.Bounds(), src, cropRect, xdraw.Over, nil)
	return dst
}

func encodeImage(w io.Writer, img image.Image, format Format) error {
	switch format {
	case FormatPng:
		return png.Encode(w, img)
	case FormatGif:
		return gif.Encode(w, img, nil)
	case FormatTiff:
		return tiff.Encode(w, img, nil)
	case FormatBmp:
		return bmp.Encode(w, img)
	case FormatJpeg:
		fallthrough
	default:
		return jpeg.Encode(w, img, &jpeg.Options{Quality: 95})
	}
}

func getEmbeddedThumbnail(in io.Reader) ([]byte, io.Reader, error) {
	buf := &bytes.Buffer{}
	r := io.TeeReader(in, buf)
	wrappedReader := io.MultiReader(buf, in)

	offset := 0
	offsets := []int{12, 30}
	head := make([]byte, 0xffff)

	_, err := r.Read(head)
	if err != nil {
		return nil, wrappedReader, err
	}

	for _, offset = range offsets {
		if _, err = exif.ParseExifHeader(head[offset:]); err == nil {
			break
		}
	}

	if err != nil {
		return nil, wrappedReader, err
	}

	im, err := exifcommon.NewIfdMappingWithStandard()
	if err != nil {
		return nil, wrappedReader, err
	}

	_, index, err := exif.Collect(im, exif.NewTagIndex(), head[offset:])
	if err != nil {
		return nil, wrappedReader, err
	}

	ifd := index.RootIfd.NextIfd()
	if ifd == nil {
		return nil, wrappedReader, exif.ErrNoThumbnail
	}

	thm, err := ifd.Thumbnail()
	return thm, wrappedReader, err
}
