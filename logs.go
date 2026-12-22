package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
)

// setupLogs returns a logger that writes JSON to out and, when an OTLP endpoint
// is configured in the environment, also pushes to it. Call shutdown before
// exiting to flush logs that have not been pushed yet.
func setupLogs(ctx context.Context, out io.Writer) (logger *slog.Logger, shutdown func(context.Context) error, err error) {
	stdout := slog.NewJSONHandler(out, nil)

	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT") == "" {
		return slog.New(stdout), func(context.Context) error { return nil }, nil
	}

	// The exporter reads its endpoint and headers from the environment.
	exporter, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("create log exporter: %w", err)
	}

	res, err := newResource(ctx)
	if err != nil {
		return nil, nil, err
	}

	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
		sdklog.WithResource(res),
	)
	push := otelslog.NewHandler("imyashkale/todo", otelslog.WithLoggerProvider(provider))

	return slog.New(slog.NewMultiHandler(stdout, push)), provider.Shutdown, nil
}

// requestLogger logs one line per request. It logs the route template rather
// than the path, which can contain todo names.
func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status >= http.StatusBadRequest:
			level = slog.LevelWarn
		}

		logger.LogAttrs(c.Request.Context(), level, "request",
			slog.String("method", c.Request.Method),
			slog.String("route", c.FullPath()),
			slog.Int("status", status),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		)
	}
}

// recovery turns panics into 500s and logs them through logger instead of
// Gin's own plain-text output.
func recovery(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, rec any) {
		logger.LogAttrs(c.Request.Context(), slog.LevelError, "panic recovered",
			slog.String("panic", fmt.Sprint(rec)),
			slog.String("stack", string(debug.Stack())),
		)
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}
