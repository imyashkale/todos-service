package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newLoggedRouter(t *testing.T) (*gin.Engine, *bytes.Buffer) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	r, err := newRouter(t.Context(), slog.New(slog.NewJSONHandler(&buf, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return r, &buf
}

func parseLogs(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for dec := json.NewDecoder(buf); ; {
		var e map[string]any
		if err := dec.Decode(&e); err == io.EOF {
			return entries
		} else if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
}

func requireFields(t *testing.T, entry, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if entry[k] != v {
			t.Errorf("%s: got %v, want %v", k, entry[k], v)
		}
	}
}

func TestLogsRequests(t *testing.T) {
	r, buf := newLoggedRouter(t)
	do(t, r, http.MethodGet, "/todo", "", http.StatusOK)
	do(t, r, http.MethodDelete, "/todo/secret-name", "", http.StatusNotFound)

	if strings.Contains(buf.String(), "secret-name") {
		t.Errorf("todo name was logged:\n%s", buf)
	}
	entries := parseLogs(t, buf)
	if len(entries) != 2 {
		t.Fatalf("got %d log entries, want 2", len(entries))
	}
	requireFields(t, entries[0], map[string]any{
		"level": "INFO", "msg": "request", "method": "GET", "route": "/todo", "status": 200.0,
	})
	requireFields(t, entries[1], map[string]any{
		"level": "WARN", "msg": "request", "method": "DELETE", "route": "/todo/:name", "status": 404.0,
	})
	if _, ok := entries[0]["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms missing: %v", entries[0])
	}
}

func TestLogsExcludeScrapes(t *testing.T) {
	r, buf := newLoggedRouter(t)
	do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	if buf.Len() != 0 {
		t.Errorf("scrape was logged:\n%s", buf)
	}
}

func TestLogsPanic(t *testing.T) {
	r, buf := newLoggedRouter(t)
	r.GET("/panic", func(*gin.Context) { panic("boom") })
	do(t, r, http.MethodGet, "/panic", "", http.StatusInternalServerError)

	entries := parseLogs(t, buf)
	if len(entries) != 2 {
		t.Fatalf("got %d log entries, want 2", len(entries))
	}
	requireFields(t, entries[0], map[string]any{"level": "ERROR", "msg": "panic recovered", "panic": "boom"})
	if stack, _ := entries[0]["stack"].(string); !strings.Contains(stack, "TestLogsPanic") {
		t.Errorf("stack does not include the panicking handler: %q", stack)
	}
	requireFields(t, entries[1], map[string]any{"level": "ERROR", "msg": "request", "status": 500.0})
}

func TestLogsPushedOnShutdown(t *testing.T) {
	type push struct{ path, tenant string }
	pushes := make(chan push, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		pushes <- push{r.URL.Path, r.Header.Get("X-Scope-OrgID")}
	}))
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL+"/otlp")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "X-Scope-OrgID=me")

	var buf bytes.Buffer
	logger, shutdown, err := setupLogs(t.Context(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("hello")
	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-pushes:
		if want := (push{"/otlp/v1/logs", "me"}); got != want {
			t.Errorf("got push %+v, want %+v", got, want)
		}
	default:
		t.Error("shutdown did not push the log")
	}
	if !strings.Contains(buf.String(), "hello") {
		t.Error("log missing from stdout")
	}
}

func TestLogsStdoutOnlyWithoutEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "")

	var buf bytes.Buffer
	logger, shutdown, err := setupLogs(t.Context(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := logger.Handler().(*slog.JSONHandler); !ok {
		t.Errorf("got handler %T, want only the JSON handler", logger.Handler())
	}
	logger.Info("hello")
	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "hello") {
		t.Error("log missing from stdout")
	}
}
