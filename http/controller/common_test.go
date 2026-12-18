package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/reflet-devops/go-media-resizer/config"
	"github.com/reflet-devops/go-media-resizer/context"
	"github.com/reflet-devops/go-media-resizer/http/route"
	"github.com/reflet-devops/go-media-resizer/types"
	"github.com/stretchr/testify/assert"
)

func TestParseHeader(t *testing.T) {
	tests := []struct {
		name        string
		headerValue string
		want        []string
	}{
		{
			name:        "empty",
			headerValue: "",
			want:        []string{""},
		},
		{
			name:        "singleValue",
			headerValue: "image/webp",
			want:        []string{"image/webp"},
		},
		{
			name:        "multipleValuesWithoutSpaces",
			headerValue: "image/avif,image/webp,image/png",
			want:        []string{"image/avif", "image/webp", "image/png"},
		},
		{
			name:        "multipleValuesWithSpaces",
			headerValue: "image/avif, image/webp,  image/png",
			want:        []string{"image/avif", "image/webp", "image/png"},
		},
		{
			name:        "valueWithQValue",
			headerValue: "image/webp;q=0.9",
			want:        []string{"image/webp", "q=0.9"},
		},
		{
			name:        "valueWithQValueAndSpaces",
			headerValue: "image/webp ; q=0.9",
			want:        []string{"image/webp", "q=0.9"},
		},
		{
			name:        "multipleValuesWithQValuesAndSpaces",
			headerValue: "image/avif, image/webp;q=0.9, */*;q=0.8",
			want:        []string{"image/avif", "image/webp", "q=0.9", "*/*", "q=0.8"},
		},
		{
			name:        "browserAcceptHeader",
			headerValue: "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8",
			want:        []string{"image/avif", "image/webp", "image/apng", "image/svg+xml", "image/*", "*/*", "q=0.8"},
		},
		{
			name:        "valueWithMultipleParameters",
			headerValue: "text/html;level=1;q=0.5",
			want:        []string{"text/html", "level=1", "q=0.5"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, parseHeader(tt.headerValue))
		})
	}
}

func TestDetectFormatFromHeaderAccept(t *testing.T) {

	tests := []struct {
		name                 string
		acceptHeaderValue    string
		enableFormatAutoAVIF bool
		opts                 *types.ResizeOption
		want                 *types.ResizeOption
	}{
		{
			name:                 "detectFormatAvifWithAutoAndGoodAcceptHeader",
			acceptHeaderValue:    "image/avif,image/webp,image/png",
			enableFormatAutoAVIF: true,
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeAVIF},
		},
		{
			name:                 "detectFormatWebpWithAutoAndAvifAcceptHeaderAndDisabledFormatAutoAVIF",
			acceptHeaderValue:    "image/avif,image/webp,image/png",
			enableFormatAutoAVIF: false,
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatAvifWithAvifAndGoodAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/avif,image/webp,image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeAVIF},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeAVIF},
		},
		{
			name:                 "detectFormatAvifWithAvifAndWrongAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/webp,image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeAVIF},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatAvifWithAutoAndWrongAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/webp,image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatWebWithAutoAndGoodAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/webp,image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatWebWithWebpAndGoodAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/webp,image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatWebWithWebpAndWrongAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypePNG},
		},
		{
			name:                 "detectFormatWebWithAutoAndWrongAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypePNG},
		},
		{
			name:                 "detectFormatWebpWithAutoAndSpacesInAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/jpeg, image/webp",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatWebpWithAutoAndQValueInAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/jpeg,image/webp;q=0.9,*/*;q=0.8",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeWEBP},
		},
		{
			name:                 "detectFormatAvifWithAutoAndSpacesAndQValueInAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/avif ; q=0.9, image/webp",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeAVIF},
		},
		{
			name:                 "detectFormatPdfWithAutoAndWebpAcceptHeader",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/webp",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePDF, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePDF, Format: types.TypePDF},
		},
		{
			name:                 "detectFormatPngWithAuto",
			enableFormatAutoAVIF: true,
			acceptHeaderValue:    "image/png",
			opts:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypeFormatAuto},
			want:                 &types.ResizeOption{OriginFormat: types.TypePNG, Format: types.TypePNG},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.TestContext(nil)
			ctx.Config.EnableFormatAutoAVIF = tt.enableFormatAutoAVIF
			DetectFormatFromHeaderAccept(ctx, tt.acceptHeaderValue, tt.opts)
			assert.Equal(t, tt.want, tt.opts)
		})
	}
}

func TestSendStream(t *testing.T) {
	ctx := context.TestContext(nil)
	ctx.Config.EnableFormatAutoAVIF = true

	tests := []struct {
		name         string
		opts         *types.ResizeOption
		headerAccept string
		contentFn    func() *bytes.Buffer
		sourceLimit  *config.SourceLimitConfig

		wantErr assert.ErrorAssertionFunc
		wantFn  func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name:         "successWithPlainText",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypeText, Source: "/text.txt", Headers: types.Headers{"X-Custom": "foo"}, Tags: []string{"tag1"}},
			headerAccept: "text/plain",
			contentFn: func() *bytes.Buffer {
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				buff.WriteString("hello")
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, types.MimeTypeText, rec.Header().Get(echo.HeaderContentType))
				assert.Equal(t, "tag1", rec.Header().Get(route.CacheTagHeader))
				assert.Equal(t, "foo", rec.Header().Get("X-Custom"))
				assert.Empty(t, rec.Header().Get(echo.HeaderVary))
				assert.Equal(t, []byte("hello"), rec.Body.Bytes())
			},
			wantErr: assert.NoError,
		},
		{
			name:         "successWithSVG",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, Width: 50, Height: 50, OriginFormat: types.TypeSVG, Source: "/logo.svg"},
			headerAccept: "image/svg+xml",
			contentFn: func() *bytes.Buffer {
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				buff.WriteString("hello")
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, types.MimeTypeSVG, rec.Header().Get(echo.HeaderContentType))
				assert.Equal(t, []byte("hello"), rec.Body.Bytes())
			},
			wantErr: assert.NoError,
		},
		{
			name:         "successWithResizeFormat",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypePNG, Source: "/paysage.png", Headers: types.Headers{"X-Custom": "foo"}, Width: 500},
			headerAccept: "image/avif,image/webp,image/png",
			contentFn: func() *bytes.Buffer {
				file, errOpen := os.Open("../../fixtures/paysage.png")
				assert.NoError(t, errOpen)
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				_, _ = io.Copy(buff, file)
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, types.MimeTypeAVIF, rec.Header().Get(echo.HeaderContentType))
				assert.Equal(t, "foo", rec.Header().Get("X-Custom"))
				assert.Equal(t, echo.HeaderAccept, rec.Header().Get(echo.HeaderVary))
				assert.NotEmpty(t, rec.Body.Bytes())
			},
			wantErr: assert.NoError,
		},
		{
			name:         "failedValidateDimensionsWithErrorMode",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypePNG, Source: "/paysage.png", Width: 500},
			headerAccept: "image/avif,image/webp,image/png",
			sourceLimit:  &config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			contentFn: func() *bytes.Buffer {
				buff := bytes.NewBuffer([]byte("test"))
				buff.Reset()
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
				assert.Contains(t, rec.Header().Get(echo.HeaderContentType), types.MimeTypeText)
				assert.Equal(t, "image too large: /paysage.png", rec.Body.String())
			},
			wantErr: assert.NoError,
		},
		{
			name:         "passthroughTransformWithPassthroughMode",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypePNG, Source: "/paysage.png", Width: 500},
			headerAccept: "image/avif,image/webp,image/png",
			sourceLimit:  &config.SourceLimitConfig{Mode: config.SourceLimitModePassthrough, MaxWidth: 1, MaxHeight: 1},
			contentFn: func() *bytes.Buffer {
				file, errOpen := os.Open("../../fixtures/paysage.png")
				assert.NoError(t, errOpen)
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				_, _ = io.Copy(buff, file)
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.NotEmpty(t, rec.Header().Get(route.DebugInfoHeader))
				assert.NotEmpty(t, rec.Body.Bytes())
			},
			wantErr: assert.NoError,
		},
		{
			name:         "successWithInfoModeAndTransform",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypePNG, Source: "/paysage.png", Width: 500, Info: true},
			headerAccept: "image/avif,image/webp,image/png",
			sourceLimit:  &config.SourceLimitConfig{Mode: config.SourceLimitModeError, MaxWidth: 4096, MaxHeight: 4096},
			contentFn: func() *bytes.Buffer {
				file, errOpen := os.Open("../../fixtures/paysage.png")
				assert.NoError(t, errOpen)
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				_, _ = io.Copy(buff, file)
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Contains(t, rec.Header().Get(echo.HeaderContentType), echo.MIMEApplicationJSON)

				data := map[string]interface{}{}
				assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &data))

				options, ok := data["options"].(map[string]interface{})
				assert.True(t, ok)
				assert.Equal(t, true, options["Info"])
				assert.Equal(t, float64(500), options["Width"])
				assert.Equal(t, types.TypeAVIF, options["Format"])

				extra, ok := data["extra"].(map[string]interface{})
				assert.True(t, ok)
				originalImage, ok := extra["originalImage"].(map[string]interface{})
				assert.True(t, ok)
				assert.Equal(t, float64(1440), originalImage["width"])
				assert.Equal(t, float64(960), originalImage["height"])
			},
			wantErr: assert.NoError,
		},
		{
			name:         "successWithInfoModeWithoutTransform",
			opts:         &types.ResizeOption{Format: types.TypeFormatAuto, OriginFormat: types.TypeText, Source: "/text.txt", Info: true},
			headerAccept: "text/plain",
			contentFn: func() *bytes.Buffer {
				buff := ctx.BufferPool.Get().(*bytes.Buffer)
				buff.WriteString("hello")
				return buff
			},
			wantFn: func(t *testing.T, rec *httptest.ResponseRecorder) {
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Contains(t, rec.Header().Get(echo.HeaderContentType), echo.MIMEApplicationJSON)

				data := map[string]interface{}{}
				assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &data))

				options, ok := data["options"].(map[string]interface{})
				assert.True(t, ok)
				assert.Equal(t, true, options["Info"])

				_, hasExtra := data["extra"]
				assert.False(t, hasExtra)
			},
			wantErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.sourceLimit != nil {
				origSourceLimit := ctx.Config.SourceLimit
				ctx.Config.SourceLimit = *tt.sourceLimit
				defer func() { ctx.Config.SourceLimit = origSourceLimit }()
			}

			e := echo.New()
			e.HideBanner = true
			e.HidePort = true

			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1/"), nil)
			req.Host = "127.0.0.1"
			req.Header.Set(echo.HeaderAccept, tt.headerAccept)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			err := SendStream(ctx, c, tt.opts, tt.contentFn())

			tt.wantErr(t, err)
			tt.wantFn(t, rec)
		})
	}
}
