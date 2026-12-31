package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/trace"
)

//go:embed index.html
var indexHTML []byte

type Todo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logs, err := setupLogs(ctx)
	if err != nil {
		log.Fatal(err)
	}

	traces, err := setupTraces(ctx)
	if err != nil {
		log.Fatal(err)
	}

	r, err := newRouter(ctx, otelslog.NewLogger(serviceName, otelslog.WithLoggerProvider(logs)), traces)
	if err != nil {
		log.Fatal(err)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- r.Run() }()

	select {
	case err = <-serveErr:
	case <-ctx.Done():
	}

	// Push the records and spans still waiting in the last batch.
	flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := errors.Join(logs.Shutdown(flushCtx), traces.Shutdown(flushCtx)); err != nil {
		log.Print(err)
	}

	if err != nil {
		log.Fatal(err)
	}
}

func newRouter(ctx context.Context, logger *slog.Logger, traces trace.TracerProvider) (*gin.Engine, error) {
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
	r.UseRawPath = true // so todo names can contain an escaped slash

	// Registered before the middleware so scrapes are not counted as traffic.
	r.GET("/metrics", gin.WrapH(metricsHandler))

	// Recovery runs innermost so panics are recorded and logged as 500s.
	r.Use(
		otelgin.Middleware(serviceName, otelgin.WithMeterProvider(provider), otelgin.WithTracerProvider(traces)),
		hideSpanPath,
		requestLogger(logger),
		gin.Recovery(),
	)

	r.GET("/", func(ctx *gin.Context) {
		ctx.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
	})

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

	r.PUT("/todo/:name", func(ctx *gin.Context) {
		var req Todo
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid todo"})
			return
		}

		mu.Lock()
		defer mu.Unlock()

		for i, t := range todos {
			if t.Name == ctx.Param("name") {
				todos[i] = req
				ctx.JSON(http.StatusOK, req)
				return
			}
		}
		ctx.JSON(http.StatusNotFound, gin.H{"error": "todo not found"})
	})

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
