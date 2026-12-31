package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/trace/noop"
)

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r, err := newRouter(t.Context(), slog.New(slog.DiscardHandler), noop.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func do(t *testing.T, r http.Handler, method, path, body string, wantStatus int) string {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != wantStatus {
		t.Fatalf("%s %s: got status %d, want %d", method, path, w.Code, wantStatus)
	}
	return w.Body.String()
}

// requireSample checks for a sample of the named metric with the given labels and value.
func requireSample(t *testing.T, metrics, name, value string, labels ...string) {
	t.Helper()
next:
	for line := range strings.Lines(metrics) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, name+"{") || !strings.HasSuffix(line, "} "+value) {
			continue
		}
		for _, l := range labels {
			if !strings.Contains(line, l) {
				continue next
			}
		}
		return
	}
	t.Errorf("no sample %s%v with value %s in:\n%s", name, labels, value, metrics)
}

const requestCount = "http_server_request_duration_seconds_count"

func TestMetricsRequestsUseRouteTemplate(t *testing.T) {
	r := newTestRouter(t)
	do(t, r, http.MethodGet, "/todo", "", http.StatusOK)
	do(t, r, http.MethodDelete, "/todo/a", "", http.StatusNotFound)
	do(t, r, http.MethodDelete, "/todo/b", "", http.StatusNotFound)

	m := do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	requireSample(t, m, requestCount, "1",
		`http_request_method="GET"`, `http_route="/todo"`, `http_response_status_code="200"`)
	requireSample(t, m, requestCount, "2",
		`http_request_method="DELETE"`, `http_route="/todo/:name"`, `http_response_status_code="404"`)
	requireSample(t, m, "target_info", "1", `service_name="todo"`)
	if !strings.Contains(m, "go_goroutine_count") {
		t.Error("runtime metrics missing")
	}
}

func TestMetricsTodoGauge(t *testing.T) {
	r := newTestRouter(t)
	m := do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	requireSample(t, m, "todo_items", "3", `active="true"`)
	requireSample(t, m, "todo_items", "2", `active="false"`)

	do(t, r, http.MethodPost, "/todo", `{"name":"x","active":true}`, http.StatusCreated)
	do(t, r, http.MethodDelete, "/todo/Read%20a%20book", "", http.StatusOK)

	m = do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	requireSample(t, m, "todo_items", "4", `active="true"`)
	requireSample(t, m, "todo_items", "1", `active="false"`)
}

func TestMetricsExcludesScrapes(t *testing.T) {
	r := newTestRouter(t)
	do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	m := do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	if strings.Contains(m, requestCount) {
		t.Errorf("scrape was counted as a request:\n%s", m)
	}
}

func TestMetricsRecordsPanicAs500(t *testing.T) {
	r := newTestRouter(t)
	r.GET("/panic", func(*gin.Context) { panic("boom") })
	do(t, r, http.MethodGet, "/panic", "", http.StatusInternalServerError)

	m := do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	requireSample(t, m, requestCount, "1", `http_route="/panic"`, `http_response_status_code="500"`)
}
