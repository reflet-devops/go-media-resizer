package transform

import (
	"testing"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/reflet-devops/go-media-resizer/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getImage returns a small 8-bit sRGB image, optionally with an alpha channel (fully opaque).
// The image is loaded with random access, so that the test helpers can read it several times
// (a thumbnail is a sequential pipeline which can only be read once).
func getImage(t *testing.T, alpha bool) *vips.ImageRef {
	t.Helper()
	thumb, err := Resize(readFixture(t, fixturePNG), &types.ResizeOption{Width: 120})
	require.NoError(t, err)
	defer thumb.Close()
	encoded, err := Format(thumb, &types.ResizeOption{Format: types.TypePNG})
	require.NoError(t, err)
	img, err := vips.NewImageFromBuffer(encoded)
	require.NoError(t, err)
	t.Cleanup(img.Close)
	require.NoError(t, normalize(img))
	if alpha {
		require.NoError(t, img.AddAlpha())
	}
	return img
}

// meanColor returns the mean of the color channels and of the alpha channel (-1 without alpha).
func meanColor(t *testing.T, img *vips.ImageRef) (float64, float64) {
	t.Helper()
	color, err := img.Copy()
	require.NoError(t, err)
	defer color.Close()
	alphaMean := -1.0
	if img.HasAlpha() {
		alpha, errCopy := img.Copy()
		require.NoError(t, errCopy)
		defer alpha.Close()
		require.NoError(t, alpha.ExtractBand(img.Bands()-1, 1))
		alphaMean, err = alpha.Average()
		require.NoError(t, err)
		require.NoError(t, color.ExtractBand(0, img.Bands()-1))
	}
	mean, err := color.Average()
	require.NoError(t, err)
	return mean, alphaMean
}

// stddev returns the standard deviation of the color channels, a measure of contrast / sharpness.
func stddev(t *testing.T, img *vips.ImageRef) float64 {
	t.Helper()
	color, err := img.Copy()
	require.NoError(t, err)
	defer color.Close()
	if img.HasAlpha() {
		require.NoError(t, color.ExtractBand(0, img.Bands()-1))
	}
	mean, err := color.Average()
	require.NoError(t, err)
	require.NoError(t, color.Linear1(1, -mean))
	require.NoError(t, color.Multiply(color))
	variance, err := color.Average()
	require.NoError(t, err)
	return variance
}

type adjustCase struct {
	name  string
	opts  *types.ResizeOption
	alpha bool
	check func(t *testing.T, before, after *vips.ImageRef)
}

func runAdjust(t *testing.T, fn AdjustFn, tests []adjustCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := getImage(t, tt.alpha)
			after := getImage(t, tt.alpha)
			require.NoError(t, fn(after, tt.opts))
			assert.Equal(t, before.Width(), after.Width())
			assert.Equal(t, before.Height(), after.Height())
			assert.Equal(t, before.Bands(), after.Bands())
			assert.Equal(t, vips.BandFormatUchar, after.BandFormat())
			if tt.alpha {
				_, alphaMean := meanColor(t, after)
				assert.Equal(t, 255.0, alphaMean, "alpha channel must be untouched")
			}
			tt.check(t, before, after)
		})
	}
}

func unchanged(t *testing.T, before, after *vips.ImageRef) {
	b, _ := meanColor(t, before)
	a, _ := meanColor(t, after)
	assert.Equal(t, b, a)
	assert.InDelta(t, stddev(t, before), stddev(t, after), 0.0001)
}

func brighter(t *testing.T, before, after *vips.ImageRef) {
	b, _ := meanColor(t, before)
	a, _ := meanColor(t, after)
	assert.Greater(t, a, b+1)
}

func darker(t *testing.T, before, after *vips.ImageRef) {
	b, _ := meanColor(t, before)
	a, _ := meanColor(t, after)
	assert.Less(t, a, b-1)
}

func moreContrast(t *testing.T, before, after *vips.ImageRef) {
	assert.Greater(t, stddev(t, after), stddev(t, before))
}

func lessContrast(t *testing.T, before, after *vips.ImageRef) {
	assert.Less(t, stddev(t, after), stddev(t, before))
}

func TestBlur(t *testing.T) {
	runAdjust(t, Blur, []adjustCase{
		{name: "NoBlur", opts: &types.ResizeOption{Blur: 0}, check: unchanged},
		{name: "Blur", opts: &types.ResizeOption{Blur: 2}, check: lessContrast},
		{name: "BlurWithAlpha", opts: &types.ResizeOption{Blur: 2}, alpha: true, check: lessContrast},
	})
}

func TestBrightness(t *testing.T) {
	runAdjust(t, Brightness, []adjustCase{
		{name: "NoBrightness", opts: &types.ResizeOption{Brightness: 0}, check: unchanged},
		{name: "Brighter", opts: &types.ResizeOption{Brightness: 20}, check: brighter},
		{name: "Darker", opts: &types.ResizeOption{Brightness: -20}, check: darker},
		{name: "BrighterWithAlpha", opts: &types.ResizeOption{Brightness: 20}, alpha: true, check: brighter},
		{name: "White", opts: &types.ResizeOption{Brightness: 150}, check: func(t *testing.T, _, after *vips.ImageRef) {
			mean, _ := meanColor(t, after)
			assert.Equal(t, 255.0, mean)
		}},
		{name: "Black", opts: &types.ResizeOption{Brightness: -100}, check: func(t *testing.T, _, after *vips.ImageRef) {
			mean, _ := meanColor(t, after)
			assert.Equal(t, 0.0, mean)
		}},
	})
}

func TestSaturation(t *testing.T) {
	chroma := func(t *testing.T, img *vips.ImageRef) float64 {
		lch, err := img.Copy()
		require.NoError(t, err)
		defer lch.Close()
		require.NoError(t, lch.ToColorSpace(vips.InterpretationLCH))
		require.NoError(t, lch.ExtractBand(1, 1))
		mean, err := lch.Average()
		require.NoError(t, err)
		return mean
	}
	runAdjust(t, Saturation, []adjustCase{
		{name: "NoSaturation", opts: &types.ResizeOption{Saturation: 0}, check: unchanged},
		{name: "MoreSaturated", opts: &types.ResizeOption{Saturation: 50}, check: func(t *testing.T, before, after *vips.ImageRef) {
			assert.Greater(t, chroma(t, after), chroma(t, before))
		}},
		{name: "Grayscale", opts: &types.ResizeOption{Saturation: -100}, alpha: true, check: func(t *testing.T, _, after *vips.ImageRef) {
			assert.Less(t, chroma(t, after), 1.0)
		}},
	})
}

func TestContrast(t *testing.T) {
	runAdjust(t, Contrast, []adjustCase{
		{name: "NoContrast", opts: &types.ResizeOption{Contrast: 0}, check: unchanged},
		{name: "MoreContrast", opts: &types.ResizeOption{Contrast: 30}, check: moreContrast},
		{name: "LessContrast", opts: &types.ResizeOption{Contrast: -30}, alpha: true, check: lessContrast},
		{name: "Gray", opts: &types.ResizeOption{Contrast: -100}, check: func(t *testing.T, _, after *vips.ImageRef) {
			assert.InDelta(t, 0, stddev(t, after), 1)
		}},
	})
}

func TestSharpen(t *testing.T) {
	runAdjust(t, Sharpen, []adjustCase{
		{name: "NoSharpen", opts: &types.ResizeOption{Sharpen: 0}, check: unchanged},
		{name: "Sharpen", opts: &types.ResizeOption{Sharpen: 2}, check: moreContrast},
		{name: "SharpenWithAlpha", opts: &types.ResizeOption{Sharpen: 2}, alpha: true, check: moreContrast},
	})
}

func TestGamma(t *testing.T) {
	runAdjust(t, Gamma, []adjustCase{
		{name: "NoGamma", opts: &types.ResizeOption{Gamma: 0}, check: unchanged},
		{name: "GammaOne", opts: &types.ResizeOption{Gamma: 1}, check: func(t *testing.T, before, after *vips.ImageRef) {
			b, _ := meanColor(t, before)
			a, _ := meanColor(t, after)
			assert.InDelta(t, b, a, 0.6)
		}},
		{name: "Brighter", opts: &types.ResizeOption{Gamma: 2}, check: brighter},
		{name: "Darker", opts: &types.ResizeOption{Gamma: 0.5}, alpha: true, check: darker},
	})
}

func TestAdjust(t *testing.T) {
	img := getImage(t, false)
	require.NoError(t, Adjust(img, &types.ResizeOption{}))
	require.NoError(t, Adjust(img, &types.ResizeOption{Blur: 1, Brightness: 10, Saturation: 10, Contrast: 10, Sharpen: 1, Gamma: 1.2}))
	assert.Equal(t, vips.BandFormatUchar, img.BandFormat())
}
