package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestIndexPage(t *testing.T) {
	if body := do(t, newTestRouter(t), http.MethodGet, "/", "", http.StatusOK); !strings.Contains(body, "<title>Todos</title>") {
		t.Errorf("unexpected page: %s", body)
	}
}

func TestEditTodo(t *testing.T) {
	r := newTestRouter(t)
	do(t, r, http.MethodPut, "/todo/Read%20a%20book", `{"name":"Read 1/2 book","active":true}`, http.StatusOK)

	list := do(t, r, http.MethodGet, "/todo", "", http.StatusOK)
	if !strings.Contains(list, `{"name":"Read 1/2 book","active":true}`) || strings.Contains(list, "Read a book") {
		t.Errorf("todo was not edited: %s", list)
	}

	do(t, r, http.MethodPut, "/todo/missing", `{"name":"x"}`, http.StatusNotFound)
	do(t, r, http.MethodPut, "/todo/Read%201%2F2%20book", `nope`, http.StatusBadRequest)
	do(t, r, http.MethodDelete, "/todo/Read%201%2F2%20book", "", http.StatusOK)
}
