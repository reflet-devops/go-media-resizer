package transform

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/reflet-devops/go-media-resizer/config"
	"github.com/reflet-devops/go-media-resizer/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	fixtureJPEG = "../fixtures/paysage.jpg" // 1440x960
	fixturePNG  = "../fixtures/paysage.png" // 1440x960
)

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

// decodeHeader returns the header of an encoded image.
func decodeHeader(t *testing.T, data []byte) *vips.ImageRef {
	t.Helper()
	img, err := vips.NewImageFromBuffer(data)
	require.NoError(t, err)
	t.Cleanup(img.Close)
	return img
}

func TestValidateSourceDimensions(t *testing.T) {
	createPNG := func(w, h int) *bytes.Buffer {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		buf := &bytes.Buffer{}
		_ = png.Encode(buf, img)
		return buf
	}

	tests := []struct {
		name        string
		data        *bytes.Buffer
		sourceLimit config.SourceLimitConfig
		wantCfg     image.Config
		wantErr     bool
		errSubstr   string
	}{
		{
			name:        "modeOff",
			data:        createPNG(5000, 5000),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeOff, MaxWidth: 4096, MaxHeight: 4096},
			wantCfg:     image.Config{},
		},
		{
			name:        "withinLimits",
			data:        createPNG(100, 100),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			wantCfg:     image.Config{Width: 100, Height: 100},
		},
		{
			name:        "exactLimits",
			data:        createPNG(4096, 4096),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			wantCfg:     image.Config{Width: 4096, Height: 4096},
		},
		{
			name:        "widthExceeded",
			data:        createPNG(4097, 100),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			wantCfg:     image.Config{Width: 4097, Height: 100},
			wantErr:     true, errSubstr: "exceed maximum",
		},
		{
			name:        "heightExceeded",
			data:        createPNG(100, 4097),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModePassthrough, MaxWidth: 4096, MaxHeight: 4096},
			wantCfg:     image.Config{Width: 100, Height: 4097},
			wantErr:     true, errSubstr: "exceed maximum",
		},
		{
			name:        "invalidData",
			data:        bytes.NewBufferString("not an image"),
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			wantErr:     true, errSubstr: "failed to read image dimensions",
		},
		{
			name:        "emptyData",
			data:        &bytes.Buffer{},
			sourceLimit: config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			wantErr:     true, errSubstr: "failed to read image dimensions",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := ValidateSourceDimensions(tt.data, tt.sourceLimit)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errSubstr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCfg.Width, cfg.Width)
			assert.Equal(t, tt.wantCfg.Height, cfg.Height)
		})
	}
}

func TestResize(t *testing.T) {
	tests := []struct {
		name               string
		source             string
		opts               *types.ResizeOption
		wantW, wantH       int
		wantAlpha          bool
		wantErrContains    string
		data               []byte
		skipFixtureLoading bool
	}{
		// No resize
		{name: "noResize", source: fixtureJPEG, opts: &types.ResizeOption{}, wantW: 1440, wantH: 960},

		// Scale-down (default)
		{name: "scaleDownBoth", source: fixtureJPEG, opts: &types.ResizeOption{Width: 100, Height: 100}, wantW: 100, wantH: 67},
		{name: "scaleDownOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitScaleDown, Width: 100}, wantW: 100, wantH: 67},
		{name: "scaleDownOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitScaleDown, Height: 100}, wantW: 150, wantH: 100},
		{name: "scaleDownNeverEnlarge", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitScaleDown, Width: 2000, Height: 2000}, wantW: 1440, wantH: 960},

		// Crop
		{name: "cropBoth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Width: 100, Height: 100}, wantW: 100, wantH: 100},
		{name: "cropOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Width: 100}, wantW: 100, wantH: 960},
		{name: "cropOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Height: 100}, wantW: 1440, wantH: 100},
		{name: "cropImageSmallerThanTarget", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Width: 2000, Height: 2000}, wantW: 1440, wantH: 960},
		{name: "cropNeverEnlarge", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Width: 2000, Height: 500}, wantW: 1440, wantH: 500},
		{name: "cropPng", source: fixturePNG, opts: &types.ResizeOption{Fit: types.TypeFitCrop, Width: 100, Height: 100}, wantW: 100, wantH: 100},

		// Cover
		{name: "coverBoth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCover, Width: 100, Height: 100}, wantW: 100, wantH: 100},
		{name: "coverOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCover, Width: 100}, wantW: 100, wantH: 960},
		{name: "coverOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCover, Height: 100}, wantW: 1440, wantH: 100},
		{name: "coverEnlarge", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitCover, Width: 2000, Height: 2000}, wantW: 2000, wantH: 2000},

		// Contain
		{name: "containBoth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitContain, Width: 100, Height: 100}, wantW: 100, wantH: 67},
		{name: "containOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitContain, Width: 100}, wantW: 100, wantH: 67},
		{name: "containOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitContain, Height: 100}, wantW: 150, wantH: 100},
		{name: "containEnlarge", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitContain, Width: 2000, Height: 2000}, wantW: 2000, wantH: 1333},

		// Pad
		{name: "padBoth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitPad, Width: 100, Height: 100}, wantW: 100, wantH: 100, wantAlpha: true},
		{name: "padOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitPad, Width: 100}, wantW: 100, wantH: 960, wantAlpha: true},
		{name: "padOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitPad, Height: 100}, wantW: 1440, wantH: 100, wantAlpha: true},
		{name: "padSameRatio", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeFitPad, Width: 150, Height: 100}, wantW: 150, wantH: 100},

		// Resize
		{name: "resizeBoth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeResize, Width: 100, Height: 100}, wantW: 100, wantH: 100},
		{name: "resizeOnlyWidth", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeResize, Width: 100}, wantW: 100, wantH: 67},
		{name: "resizeOnlyHeight", source: fixtureJPEG, opts: &types.ResizeOption{Fit: types.TypeResize, Height: 100}, wantW: 150, wantH: 100},

		// Errors
		{name: "failedEmpty", data: []byte{}, skipFixtureLoading: true, opts: &types.ResizeOption{Width: 100}, wantErrContains: "empty image"},
		{name: "failedEmptyNoResize", data: []byte{}, skipFixtureLoading: true, opts: &types.ResizeOption{}, wantErrContains: "empty image"},
		{name: "failedEmptyFillDimension", data: []byte{}, skipFixtureLoading: true, opts: &types.ResizeOption{Fit: types.TypeFitPad, Width: 100}, wantErrContains: "empty image"},
		{name: "failedInvalid", data: []byte("not an image"), skipFixtureLoading: true, opts: &types.ResizeOption{Width: 100}, wantErrContains: "not in a known format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.data
			if !tt.skipFixtureLoading {
				data = readFixture(t, tt.source)
			}
			img, err := Resize(data, tt.opts)
			if tt.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrContains)
				return
			}
			require.NoError(t, err)
			defer img.Close()
			assert.Equal(t, tt.wantW, img.Width(), "width")
			assert.Equal(t, tt.wantH, img.Height(), "height")
			assert.Equal(t, tt.wantAlpha, img.HasAlpha(), "alpha")
		})
	}
}

func TestResize_PadTransparentBackground(t *testing.T) {
	img, err := Resize(readFixture(t, fixtureJPEG), &types.ResizeOption{Fit: types.TypeFitPad, Width: 100, Height: 100})
	require.NoError(t, err)
	defer img.Close()

	corner, err := img.GetPoint(0, 0)
	require.NoError(t, err)
	assert.Equal(t, float64(0), corner[3], "padding must be transparent")
	center, err := img.GetPoint(50, 50)
	require.NoError(t, err)
	assert.Equal(t, float64(255), center[3], "image must be opaque")
}

func TestFormat(t *testing.T) {
	tests := []struct {
		name     string
		opts     *types.ResizeOption
		wantType vips.ImageType
		wantErr  bool
	}{
		{name: "successFormatAvif", opts: &types.ResizeOption{Format: types.TypeAVIF}, wantType: vips.ImageTypeAVIF},
		{name: "successFormatWebP", opts: &types.ResizeOption{Format: types.TypeWEBP}, wantType: vips.ImageTypeWEBP},
		{name: "successFormatJpeg", opts: &types.ResizeOption{Format: types.TypeJPEG}, wantType: vips.ImageTypeJPEG},
		{name: "successFormatJpegWithOptQuality", opts: &types.ResizeOption{Format: types.TypeJPEG, Quality: 60}, wantType: vips.ImageTypeJPEG},
		{name: "successFormatPng", opts: &types.ResizeOption{Format: types.TypePNG}, wantType: vips.ImageTypePNG},
		{name: "failedUnsupportedFormat", opts: &types.ResizeOption{Format: types.TypeText}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := Resize(readFixture(t, fixtureJPEG), &types.ResizeOption{Width: 200})
			require.NoError(t, err)
			defer img.Close()

			got, err := Format(img, tt.opts)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			out := decodeHeader(t, got)
			assert.Equal(t, tt.wantType, out.Format())
			assert.Equal(t, 200, out.Width())
			assert.Equal(t, 133, out.Height())
		})
	}
}

func TestFormat_JpegQuality(t *testing.T) {
	sizeWithQuality := func(quality int) int {
		img, err := Resize(readFixture(t, fixtureJPEG), &types.ResizeOption{Width: 400})
		require.NoError(t, err)
		defer img.Close()
		got, err := Format(img, &types.ResizeOption{Format: types.TypeJPEG, Quality: quality})
		require.NoError(t, err)
		return len(got)
	}
	assert.Less(t, sizeWithQuality(50), sizeWithQuality(0), "default quality (95) must produce a bigger file than quality 50")
}

func TestFormat_StripMetadata(t *testing.T) {
	img, err := Resize(readFixture(t, fixtureJPEG), &types.ResizeOption{Width: 100})
	require.NoError(t, err)
	defer img.Close()
	got, err := Format(img, &types.ResizeOption{Format: types.TypeJPEG})
	require.NoError(t, err)
	out := decodeHeader(t, got)
	assert.False(t, out.HasICCProfile())
	assert.Empty(t, out.GetExif())
}

func TestTransform(t *testing.T) {
	tests := []struct {
		name         string
		data         []byte
		opts         *types.ResizeOption
		wantData     []byte
		wantType     vips.ImageType
		wantW, wantH int
		wantErr      string
	}{
		{
			name:     "successNothingToDo",
			data:     []byte("unknown"),
			opts:     &types.ResizeOption{Format: types.TypeText, OriginFormat: types.TypeText},
			wantData: []byte("unknown"),
		},
		{
			name:     "successResize",
			opts:     &types.ResizeOption{Format: types.TypeJPEG, OriginFormat: types.TypeJPEG, Width: 100},
			wantType: vips.ImageTypeJPEG, wantW: 100, wantH: 67,
		},
		{
			name:     "successFormatOnly",
			opts:     &types.ResizeOption{Format: types.TypeWEBP, OriginFormat: types.TypeJPEG},
			wantType: vips.ImageTypeWEBP, wantW: 1440, wantH: 960,
		},
		{
			name:     "successResizeToAvif",
			opts:     &types.ResizeOption{Format: types.TypeAVIF, OriginFormat: types.TypeJPEG, Width: 300},
			wantType: vips.ImageTypeAVIF, wantW: 300, wantH: 200,
		},
		{
			name:     "successWithBlur",
			opts:     &types.ResizeOption{Format: types.TypeJPEG, OriginFormat: types.TypeJPEG, Width: 100, Blur: 1},
			wantType: vips.ImageTypeJPEG, wantW: 100, wantH: 67,
		},
		{
			name:     "successWithFitCropOnlyWidth",
			opts:     &types.ResizeOption{Format: types.TypeJPEG, OriginFormat: types.TypeJPEG, Fit: types.TypeFitCrop, Width: 100},
			wantType: vips.ImageTypeJPEG, wantW: 100, wantH: 960,
		},
		{
			name:     "successPadToPngKeepsAlpha",
			opts:     &types.ResizeOption{Format: types.TypePNG, OriginFormat: types.TypeJPEG, Fit: types.TypeFitPad, Width: 100, Height: 100},
			wantType: vips.ImageTypePNG, wantW: 100, wantH: 100,
		},
		{
			// Every adjustment on an image with alpha (added by pad): the pipeline branches on the alpha
			// channel and must still be read in a single pass.
			name: "successPadWithAllAdjustments",
			opts: &types.ResizeOption{Format: types.TypePNG, OriginFormat: types.TypeJPEG, Fit: types.TypeFitPad, Width: 300, Height: 300,
				Blur: 1, Brightness: 10, Saturation: 20, Contrast: 10, Sharpen: 1, Gamma: 1.2},
			wantType: vips.ImageTypePNG, wantW: 300, wantH: 300,
		},
		{
			name:     "successPngAllAdjustmentsToWebp",
			data:     readFixture(t, fixturePNG),
			opts:     &types.ResizeOption{Format: types.TypeWEBP, OriginFormat: types.TypePNG, Width: 300, Blur: 1, Brightness: -10, Saturation: -20, Contrast: -10, Sharpen: 2, Gamma: 0.8},
			wantType: vips.ImageTypeWEBP, wantW: 300, wantH: 200,
		},
		{
			name:    "failedToDecode",
			data:    []byte("unknown"),
			opts:    &types.ResizeOption{Format: types.TypeJPEG, OriginFormat: types.TypeJPEG, Width: 100},
			wantErr: "failed to decode image",
		},
		{
			name:    "failedToFormat",
			opts:    &types.ResizeOption{Format: types.TypeText, OriginFormat: types.TypeJPEG, Width: 100},
			wantErr: "failed to format image",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.data
			if data == nil {
				data = readFixture(t, fixtureJPEG)
			}
			buf := bytes.NewBuffer(data)
			err := Transform(buf, tt.opts)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantData != nil {
				assert.Equal(t, tt.wantData, buf.Bytes())
				return
			}
			out := decodeHeader(t, buf.Bytes())
			assert.Equal(t, tt.wantType, out.Format())
			assert.Equal(t, tt.wantW, out.Width())
			assert.Equal(t, tt.wantH, out.Height())
		})
	}
}

func TestTransform_ReusedBuffer(t *testing.T) {
	// The HTTP layer reuses pooled buffers: the result must not keep any byte of the source.
	src := readFixture(t, fixtureJPEG)
	buf := bytes.NewBuffer(make([]byte, 0, len(src)*2))
	buf.Write(src)
	require.NoError(t, Transform(buf, &types.ResizeOption{Format: types.TypeJPEG, OriginFormat: types.TypeJPEG, Width: 50}))
	assert.Less(t, buf.Len(), len(src))
	out := decodeHeader(t, buf.Bytes())
	assert.Equal(t, 50, out.Width())
}

func TestNormalize(t *testing.T) {
	img, err := Resize(readFixture(t, fixturePNG), &types.ResizeOption{Width: 50})
	require.NoError(t, err)
	defer img.Close()

	require.NoError(t, img.ToColorSpace(vips.InterpretationRGB16))
	require.Equal(t, vips.BandFormatUshort, img.BandFormat())
	require.NoError(t, normalize(img))
	assert.Equal(t, vips.BandFormatUchar, img.BandFormat())
	assert.Equal(t, vips.InterpretationSRGB, img.Interpretation())

	require.NoError(t, img.ToColorSpace(vips.InterpretationGrey16))
	require.NoError(t, normalize(img))
	assert.Equal(t, vips.InterpretationBW, img.Interpretation())
	assert.Equal(t, vips.BandFormatUchar, img.BandFormat())
}
