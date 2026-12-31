package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestRequestLogs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	r, err := newRouter(t.Context(), slog.New(slog.NewJSONHandler(&buf, nil)), noop.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	r.GET("/panic", func(*gin.Context) { panic("boom") })

	do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	if buf.Len() != 0 {
		t.Errorf("scrape was logged: %s", buf.String())
	}

	for _, tc := range []struct {
		method, path string
		status       int
		want         string
	}{
		{http.MethodDelete, "/todo/a", http.StatusNotFound,
			`"level":"INFO","msg":"request","method":"DELETE","route":"/todo/:name","status":404`},
		{http.MethodGet, "/panic", http.StatusInternalServerError,
			`"level":"ERROR","msg":"request","method":"GET","route":"/panic","status":500`},
	} {
		buf.Reset()
		do(t, r, tc.method, tc.path, "", tc.status)
		if !strings.Contains(buf.String(), tc.want) {
			t.Errorf("got log %q, want it to contain %q", buf.String(), tc.want)
		}
	}
}
