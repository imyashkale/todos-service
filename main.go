package main

import (
	"context"
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

type Todo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func main() {
	r, err := newRouter(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	if err := r.Run(); err != nil {
		log.Fatal(err)
	}
}

func newRouter(ctx context.Context) (*gin.Engine, error) {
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

	// Recovery runs inside otelgin so panics are recorded as 500s.
	r.Use(
		otelgin.Middleware(serviceName, otelgin.WithMeterProvider(provider)),
		gin.Recovery(),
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
