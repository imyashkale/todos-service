package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

type Todo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// Together these stay under the 10 seconds Docker allows before killing the container.
const (
	serverShutdownTimeout = 5 * time.Second
	logFlushTimeout       = 3 * time.Second
)

func main() {
	if err := run(); err != nil {
		// Written directly because the logger may have failed to start or
		// already be shut down.
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger, shutdownLogs, err := setupLogs(ctx, os.Stdout)
	if err != nil {
		return err
	}

	serveErr := serve(ctx, logger)
	if serveErr != nil {
		logger.Error("server failed", "error", serveErr)
	}

	// ctx is already cancelled after a signal, so flush with a fresh one.
	flushCtx, cancel := context.WithTimeout(context.Background(), logFlushTimeout)
	defer cancel()
	if err := shutdownLogs(flushCtx); err != nil {
		// Losing the last logs is reported but does not fail the process.
		fmt.Fprintln(os.Stderr, "flush logs:", err)
	}
	return serveErr
}

// serve runs the HTTP server until it fails or ctx is cancelled, in which case
// it lets in-flight requests finish.
func serve(ctx context.Context, logger *slog.Logger) error {
	r, err := newRouter(ctx, logger)
	if err != nil {
		return err
	}

	srv := &http.Server{Addr: ":" + cmp.Or(os.Getenv("PORT"), "8080"), Handler: r}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	logger.Info("server starting", "addr", srv.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	logger.Info("server shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newRouter(ctx context.Context, logger *slog.Logger) (*gin.Engine, error) {
	var mu sync.Mutex
	todos := []Todo{
		{
			Name:   "Purchase Duo",
			Active: true,
		},
		{
			Name:   "Buy groceries",
			Active: true,
		},
		{
			Name:   "Renew gym membership",
			Active: false,
		},
		{
			Name:   "Call the plumber",
			Active: true,
		},
		{
			Name:   "Read a book",
			Active: false,
		},
	}

	provider, metricsHandler, err := setupMetrics(ctx)
	if err != nil {
		return nil, err
	}

	err = registerTodoGauge(provider, func() (active, inactive int64) {
		mu.Lock()
		defer mu.Unlock()
		for _, t := range todos {
			if t.Active {
				active++
			} else {
				inactive++
			}
		}
		return active, inactive
	})
	if err != nil {
		return nil, err
	}

	r := gin.New()

	// Registered before the middleware so scrapes are not counted as traffic.
	r.GET("/metrics", gin.WrapH(metricsHandler))

	// Recovery runs innermost so panics are recorded and logged as 500s.
	r.Use(
		otelgin.Middleware(serviceName, otelgin.WithMeterProvider(provider)),
		requestLogger(logger),
		recovery(logger),
	)

	r.GET(
		"/todo",
		func(ctx *gin.Context) {
			mu.Lock()
			defer mu.Unlock()
			ctx.JSON(http.StatusOK, gin.H{
				"todos": todos,
			})
		},
	)

	r.POST(
		"/todo",
		func(ctx *gin.Context) {
			var req Todo
			if err := ctx.ShouldBindBodyWith(&req, binding.JSON); err != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{
					"req": "failed",
				})
				return
			}

			mu.Lock()
			todos = append(todos, req)
			mu.Unlock()

			ctx.JSON(http.StatusCreated, req)
		},
	)

	r.DELETE("/todo/:name", func(ctx *gin.Context) {
		name := ctx.Param("name")

		mu.Lock()
		defer mu.Unlock()

		for i, t := range todos {
			if t.Name == name {
				todos = append(todos[:i], todos[i+1:]...)
				ctx.JSON(http.StatusOK, gin.H{"deleted": name})
				return
			}
		}
		ctx.JSON(http.StatusNotFound, gin.H{"error": "todo not found"})
	})

	return r, nil
}
