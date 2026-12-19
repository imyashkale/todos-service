package main

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type Todo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func main() {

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

	r := gin.New()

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

	r.Run()

}
