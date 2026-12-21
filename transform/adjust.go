package transform

import (
	"math"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/reflet-devops/go-media-resizer/types"
)

// AdjustFn applies an adjustment in place on an 8-bit sRGB or grayscale image.
// Values keep the semantics of the previous implementation (disintegration/imaging):
// brightness, contrast and saturation are percentages, blur and sharpen are sigmas.
type AdjustFn func(img *vips.ImageRef, opts *types.ResizeOption) error

var (
	adjustFnList = []AdjustFn{
		Blur,
		Brightness,
		Saturation,
		Contrast,
		Sharpen,
		Gamma,
	}
)

func Adjust(img *vips.ImageRef, opts *types.ResizeOption) error {
	for _, fn := range adjustFnList {
		if err := fn(img, opts); err != nil {
			return err
		}
	}
	return nil
}

// Blur applies a gaussian blur, opts.Blur being the sigma.
func Blur(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Blur <= 0 {
		return nil
	}
	return img.GaussianBlur(opts.Blur)
}

// Brightness shifts the color channels by opts.Brightness percent (-100: black, 100: white).
func Brightness(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Brightness == 0 {
		return nil
	}
	percentage := math.Min(math.Max(opts.Brightness, -100), 100)
	return linearColor(img, 1, 255*percentage/100)
}

// Saturation scales the chroma by 1 + opts.Saturation/100 (-100: grayscale).
func Saturation(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Saturation == 0 {
		return nil
	}
	percentage := math.Min(math.Max(opts.Saturation, -100), 500)
	return img.Modulate(1, 1+percentage/100, 0)
}

// Contrast scales the color channels around the mid gray by 1 + opts.Contrast/100 (-100: uniform gray).
func Contrast(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Contrast == 0 {
		return nil
	}
	percentage := math.Min(math.Max(opts.Contrast, -100), 100)
	factor := 1 + percentage/100
	return linearColor(img, factor, 127.5*(1-factor))
}

// Sharpen applies libvips sharpen (unsharp mask on the lightness), opts.Sharpen being the sigma.
func Sharpen(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Sharpen <= 0 {
		return nil
	}
	return img.Sharpen(opts.Sharpen, 2, 3)
}

// Gamma applies out = in^(1/gamma) on the color channels: > 1 brightens, < 1 darkens.
func Gamma(img *vips.ImageRef, opts *types.ResizeOption) error {
	if opts.Gamma <= 0 {
		return nil
	}
	return onColorBands(img, func(color *vips.ImageRef) error {
		if err := color.Gamma(opts.Gamma); err != nil {
			return err
		}
		return color.Cast(vips.BandFormatUchar)
	})
}

// linearColor applies out = in * a + b on the color channels, clipped to 0-255.
func linearColor(img *vips.ImageRef, a, b float64) error {
	return onColorBands(img, func(color *vips.ImageRef) error {
		if err := color.Linear1(a, b); err != nil {
			return err
		}
		return color.Cast(vips.BandFormatUchar)
	})
}

// onColorBands runs fn on the color channels only, leaving the alpha channel untouched.
func onColorBands(img *vips.ImageRef, fn func(color *vips.ImageRef) error) error {
	if !img.HasAlpha() {
		return fn(img)
	}
	alpha, err := img.Copy()
	if err != nil {
		return err
	}
	defer alpha.Close()

	bands := img.Bands()
	if err = alpha.ExtractBand(bands-1, 1); err != nil {
		return err
	}
	if err = img.ExtractBand(0, bands-1); err != nil {
		return err
	}
	if err = fn(img); err != nil {
		return err
	}
	return img.BandJoin(alpha)
}
