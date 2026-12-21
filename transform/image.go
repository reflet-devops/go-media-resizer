package transform

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/reflet-devops/go-media-resizer/config"
	"github.com/reflet-devops/go-media-resizer/types"
)

const (
	// maxDimension stands for "no constraint" on an axis when resizing (libvips VIPS_MAX_COORD).
	maxDimension = 10_000_000

	DefaultQualityJPEG = 95
	DefaultQualityWEBP = 75
	DefaultQualityAVIF = 60
	// DefaultEffortAVIF is the AVIF encoding effort (0-9, libvips default 4): encoding AV1 is CPU-bound,
	// a higher effort only saves a few percent of file size (effort 4 is ~7x slower than 1).
	// 0 cannot be used: govips does not pass a zero effort to libvips, which then applies its default.
	DefaultEffortAVIF = 1
)

var ErrEmptyImage = errors.New("empty image")

// ValidateSourceDimensions reads the image header (without decoding pixels) and checks its dimensions.
func ValidateSourceDimensions(data *bytes.Buffer, sourceLimit config.SourceLimitConfig) (image.Config, error) {
	if sourceLimit.Mode == config.SourceLimitModeOff {
		return image.Config{}, nil
	}
	img, err := loadHeader(data.Bytes())
	if err != nil {
		return image.Config{}, fmt.Errorf("failed to read image dimensions: %w", err)
	}
	cfg := image.Config{Width: img.Width(), Height: img.Height()}
	img.Close()

	if cfg.Width > sourceLimit.MaxWidth || cfg.Height > sourceLimit.MaxHeight {
		return cfg, fmt.Errorf("source image dimensions %dx%d exceed maximum allowed %dx%d", cfg.Width, cfg.Height, sourceLimit.MaxWidth, sourceLimit.MaxHeight)
	}
	return cfg, nil
}

// Transform resizes, adjusts and encodes the image held in file, then replaces file content with the result.
func Transform(file *bytes.Buffer, opts *types.ResizeOption) error {
	if !opts.NeedTransform() {
		return nil
	}

	img, errLoad := Resize(file.Bytes(), opts)
	if errLoad != nil {
		return fmt.Errorf("failed to decode image %s: %w", opts.Source, errLoad)
	}

	out, errProcess := process(img, opts)
	// img references file's bytes: release it before reusing the buffer.
	img.Close()
	if errProcess != nil {
		return fmt.Errorf("failed to format image %s: %w", opts.Source, errProcess)
	}

	file.Reset()
	_, _ = file.Write(out)
	return nil
}

func process(img *vips.ImageRef, opts *types.ResizeOption) ([]byte, error) {
	if errNormalize := normalize(img); errNormalize != nil {
		return nil, errNormalize
	}
	if opts.NeedAdjust() {
		if errAdjust := Adjust(img, opts); errAdjust != nil {
			return nil, errAdjust
		}
	}
	return Format(img, opts)
}

// loadHeader opens the image lazily: only the header is parsed until pixels are requested.
func loadHeader(data []byte) (*vips.ImageRef, error) {
	if len(data) == 0 {
		return nil, ErrEmptyImage
	}
	if err := ensureStarted(); err != nil {
		return nil, err
	}
	return vips.NewImageFromBuffer(data)
}

// orientedSize returns the image dimensions once the EXIF orientation is applied.
func orientedSize(img *vips.ImageRef) (int, int) {
	if img.Orientation() >= 5 && img.Orientation() <= 8 {
		return img.Height(), img.Width()
	}
	return img.Width(), img.Height()
}

func orMax(v int) int {
	if v <= 0 {
		return maxDimension
	}
	return v
}

func orDefault(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

// Resize decodes data and resizes it according to opts.Fit.
// It relies on libvips thumbnail which decodes JPEG/WebP directly at a reduced size (shrink-on-load)
// instead of decoding the full image, and applies the EXIF orientation.
func Resize(data []byte, opts *types.ResizeOption) (*vips.ImageRef, error) {
	if !opts.NeedResize() {
		img, err := loadHeader(data)
		if err != nil {
			return nil, err
		}
		if err = img.AutoRotate(); err != nil {
			img.Close()
			return nil, err
		}
		return img, nil
	}
	if err := ensureStarted(); err != nil {
		return nil, err
	}

	// Modes filling the missing dimension with the source one need the source size.
	srcW, srcH := 0, 0
	needSourceSize := opts.Width == 0 || opts.Height == 0
	switch opts.Fit {
	case types.TypeFitCover, types.TypeFitCrop, types.TypeFitPad:
		if needSourceSize {
			header, err := loadHeader(data)
			if err != nil {
				return nil, err
			}
			srcW, srcH = orientedSize(header)
			header.Close()
		}
	}

	switch opts.Fit {
	case types.TypeFitCrop:
		// Same as cover, but never enlarges the image.
		return thumbnail(data, orDefault(opts.Width, srcW), orDefault(opts.Height, srcH), vips.InterestingCentre, vips.SizeDown)
	case types.TypeFitCover:
		return thumbnail(data, orDefault(opts.Width, srcW), orDefault(opts.Height, srcH), vips.InterestingCentre, vips.SizeBoth)
	case types.TypeFitContain:
		return thumbnail(data, orMax(opts.Width), orMax(opts.Height), vips.InterestingNone, vips.SizeBoth)
	case types.TypeFitPad:
		return pad(data, orDefault(opts.Width, srcW), orDefault(opts.Height, srcH))
	case types.TypeResize:
		if opts.Width > 0 && opts.Height > 0 {
			return thumbnail(data, opts.Width, opts.Height, vips.InterestingNone, vips.SizeForce)
		}
		return thumbnail(data, orMax(opts.Width), orMax(opts.Height), vips.InterestingNone, vips.SizeBoth)
	default: // types.TypeFitScaleDown
		return thumbnail(data, orMax(opts.Width), orMax(opts.Height), vips.InterestingNone, vips.SizeDown)
	}
}

func thumbnail(data []byte, width, height int, crop vips.Interesting, size vips.Size) (*vips.ImageRef, error) {
	if len(data) == 0 {
		return nil, ErrEmptyImage
	}
	return vips.NewThumbnailWithSizeFromBuffer(data, width, height, crop, size)
}

// pad fits the image into width x height (enlarging it if needed) and centers it on a transparent background.
func pad(data []byte, width, height int) (*vips.ImageRef, error) {
	img, err := thumbnail(data, width, height, vips.InterestingNone, vips.SizeBoth)
	if err != nil {
		return nil, err
	}
	if img.Width() == width && img.Height() == height {
		return img, nil
	}
	// The background is RGBA: grayscale images are converted first.
	if img.Bands() < 3 {
		if err = img.ToColorSpace(vips.InterpretationSRGB); err != nil {
			img.Close()
			return nil, err
		}
	}
	if !img.HasAlpha() {
		if err = img.AddAlpha(); err != nil {
			img.Close()
			return nil, err
		}
	}
	left, top := (width-img.Width())/2, (height-img.Height())/2
	if err = img.EmbedBackgroundRGBA(left, top, width, height, &vips.ColorRGBA{}); err != nil {
		img.Close()
		return nil, err
	}
	return img, nil
}

// normalize converts the image to 8-bit sRGB (or 8-bit grayscale), the space adjustments and encoders expect:
// CMYK, 16-bit and other color spaces are converted.
func normalize(img *vips.ImageRef) error {
	interpretation := img.Interpretation()
	switch {
	case interpretation == vips.InterpretationBW && img.BandFormat() == vips.BandFormatUchar:
		return nil
	case interpretation == vips.InterpretationSRGB && img.BandFormat() == vips.BandFormatUchar:
		return nil
	case interpretation == vips.InterpretationBW || interpretation == vips.InterpretationGrey16:
		if err := img.ToColorSpace(vips.InterpretationBW); err != nil {
			return err
		}
	default:
		if err := img.ToColorSpace(vips.InterpretationSRGB); err != nil {
			return err
		}
	}
	if img.BandFormat() != vips.BandFormatUchar {
		return img.Cast(vips.BandFormatUchar)
	}
	return nil
}

// Format encodes the image in opts.Format, without metadata.
func Format(img *vips.ImageRef, opts *types.ResizeOption) ([]byte, error) {
	var out []byte
	var err error

	switch opts.Format {
	case types.TypeJPEG:
		params := vips.NewJpegExportParams()
		params.StripMetadata = true
		params.Quality = orDefault(opts.Quality, DefaultQualityJPEG)
		params.Interlace = false
		params.OptimizeCoding = true
		// Always use 4:2:0 chroma subsampling (libvips disables it from quality 90).
		params.SubsampleMode = vips.VipsForeignSubsampleOn
		out, _, err = img.ExportJpeg(params)
	case types.TypePNG:
		params := vips.NewPngExportParams()
		params.StripMetadata = true
		params.Compression = 6
		params.Filter = vips.PngFilterAll
		out, _, err = img.ExportPng(params)
	case types.TypeWEBP:
		params := vips.NewWebpExportParams()
		params.StripMetadata = true
		params.Quality = DefaultQualityWEBP
		out, _, err = img.ExportWebp(params)
	case types.TypeAVIF:
		params := vips.NewAvifExportParams()
		params.StripMetadata = true
		params.Quality = DefaultQualityAVIF
		params.Effort = DefaultEffortAVIF
		out, _, err = img.ExportAvif(params)
	default:
		return nil, fmt.Errorf("unsupported format: %s", opts.Format)
	}

	return out, err
}
