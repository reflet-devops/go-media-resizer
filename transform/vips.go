package transform

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/davidbyttow/govips/v2/vips"
)

// DefaultConcurrency is the number of threads libvips uses to process a single image.
// Requests are already processed in parallel by the HTTP server, so one thread per image
// keeps the memory footprint low under load (each libvips worker thread holds its own buffers).
const DefaultConcurrency = 1

type Config struct {
	// Concurrency is the number of threads libvips uses per image (0 = number of CPUs).
	Concurrency int
}

var (
	startOnce sync.Once
	startErr  error
)

// Startup initializes libvips. It must be called before any image processing;
// only the first call is effective, later calls return the result of the first one.
// When it was not called explicitly, the first image processed starts libvips with the default config.
func Startup(cfg Config, logger *slog.Logger) error {
	startOnce.Do(func() {
		setMallocArenaMax()

		vips.LoggingSettings(logHandler(logger), vips.LogLevelWarning)
		startErr = vips.Startup(&vips.Config{
			ConcurrencyLevel: cfg.Concurrency,
			// Every request carries a different source buffer: the libvips operation cache
			// would never be hit and would only retain memory.
			MaxCacheFiles: 0,
			MaxCacheMem:   0,
			MaxCacheSize:  0,
		})
	})
	return startErr
}

func ensureStarted() error {
	return Startup(Config{Concurrency: DefaultConcurrency}, nil)
}

func logHandler(logger *slog.Logger) vips.LoggingHandlerFunction {
	return func(domain string, level vips.LogLevel, msg string) {
		if logger == nil {
			return
		}
		msg = fmt.Sprintf("%s: %s", domain, msg)
		switch level {
		case vips.LogLevelError, vips.LogLevelCritical:
			logger.Error(msg)
		case vips.LogLevelWarning:
			logger.Warn(msg)
		default:
			logger.Debug(msg)
		}
	}
}
