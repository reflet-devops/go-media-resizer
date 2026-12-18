package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/reflet-devops/go-media-resizer/config"
	"github.com/reflet-devops/go-media-resizer/context"
	"github.com/reflet-devops/go-media-resizer/hash"
	"github.com/reflet-devops/go-media-resizer/http/route"
	"github.com/reflet-devops/go-media-resizer/http/urltools"
	"github.com/reflet-devops/go-media-resizer/logger"
	"github.com/reflet-devops/go-media-resizer/transform"
	"github.com/reflet-devops/go-media-resizer/types"
)

var TimeLocationGMT *time.Location

func init() {
	var err error
	TimeLocationGMT, err = time.LoadLocation("GMT")
	if err != nil {
		panic(err)
	}
}

func parseHeader(headerValue string) []string {
	return strings.Split(strings.NewReplacer(" ", "", ";", ",").Replace(headerValue), ",")
}

func DetectFormatFromHeaderAccept(ctx *context.Context, acceptHeaderValue string, opts *types.ResizeOption) {
	acceptedFormat := parseHeader(acceptHeaderValue)

	if slices.Contains(types.TypesImages, opts.OriginFormat) {
		if ctx.Config.EnableFormatAutoAVIF && slices.Contains([]string{types.TypeFormatAuto, types.TypeAVIF}, opts.Format) && slices.Contains(acceptedFormat, types.MimeTypeAVIF) {
			opts.Format = types.TypeAVIF
			return
		} else if slices.Contains([]string{types.TypeFormatAuto, types.TypeWEBP, types.TypeAVIF}, opts.Format) && slices.Contains(acceptedFormat, types.MimeTypeWEBP) {
			opts.Format = types.TypeWEBP
			return
		}
	}

	opts.Format = opts.OriginFormat
}

func SendStream(ctx *context.Context, c echo.Context, opts *types.ResizeOption, content *bytes.Buffer) error {
	defer func() {
		resetBuffer(ctx, content)
		resetOptResize(ctx, opts)
	}()
	extraData := map[string]interface{}{}
	vary := []string{}
	if slices.Contains(types.TypesImages, opts.OriginFormat) {
		vary = append(vary, echo.HeaderAccept)
	}
	acceptHeaderValue := c.Request().Header.Get(echo.HeaderAccept)
	DetectFormatFromHeaderAccept(ctx, acceptHeaderValue, opts)

	needTransform := opts.NeedTransform() && slices.Contains(ctx.Config.ResizeTypeFiles, opts.OriginFormat)
	if needTransform {
		sourceLimit := ctx.Config.SourceLimit
		imageCfg, errValidate := transform.ValidateSourceDimensions(content, sourceLimit)
		if errValidate != nil {
			ctx.Logger.Error(fmt.Sprintf("failed to validate image %s: %v", opts.Source, errValidate), addLogAttr(c)...)
			c.Response().Header().Add(route.DebugInfoHeader, errValidate.Error())
			if sourceLimit.Mode == config.SourceLimitModeError {
				return c.String(http.StatusUnprocessableEntity, fmt.Sprintf("image too large: %s", opts.Source))
			}
			needTransform = false
		}
		extraData["originalImage"] = map[string]interface{}{"width": imageCfg.Width, "height": imageCfg.Height}
	}
	if needTransform && !opts.Info {
		errTransform := transform.Transform(content, opts)
		if errTransform != nil {
			ctx.Logger.Error(fmt.Sprintf("failed to read data %s: %v", opts.Source, errTransform), addLogAttr(c)...)
			return c.String(http.StatusInternalServerError, fmt.Sprintf("failed to transform image %s", opts.Source))
		}
	}
	contentHash, _ := hash.GenerateXXHashFromBytes(content.Bytes())

	c.Response().Header().Add("Date", time.Now().In(TimeLocationGMT).Format(time.RFC1123))
	c.Response().Header().Add("ETag", contentHash)
	if len(vary) > 0 {
		c.Response().Header().Add(echo.HeaderVary, strings.Join(vary, ", "))
	}
	if opts.HasTags() {
		c.Response().Header().Add(route.CacheTagHeader, opts.TagsString())
	}

	for k, v := range opts.Headers {
		c.Response().Header().Add(k, v)
	}

	if opts.Info {
		data := map[string]interface{}{
			"options": opts,
		}

		if len(extraData) > 0 {
			data["extra"] = extraData
		}
		return c.JSON(http.StatusOK, data)
	}
	// Add header content length only if we are not in info mode
	if !opts.Info {
		c.Response().Header().Add(echo.HeaderContentLength, strconv.Itoa(content.Len()))
	}

	return c.Stream(http.StatusOK, types.GetMimeType(opts.Format), content)
}

func resetBuffer(ctx *context.Context, content *bytes.Buffer) {
	if content != nil {
		content.Reset()
		ctx.BufferPool.Put(content)
	}
}

func resetOptResize(ctx *context.Context, opts *types.ResizeOption) {
	if opts != nil {
		opts.Reset()
		ctx.OptsResizePool.Put(opts)
	}
}

func addLogAttr(c echo.Context) []any {
	return []any{
		logger.RequestIDKey, c.Request().Header.Get(echo.HeaderXRequestID),
		logger.HostKey, urltools.RemovePortNumber(c.Request().Host),
		logger.UriPathKey, c.Request().URL.Path,
	}
}
