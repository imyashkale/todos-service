package main

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/codes"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// logRecorder keeps exported log records in memory.
type logRecorder struct{ records []sdklog.Record }

func (l *logRecorder) Export(_ context.Context, records []sdklog.Record) error {
	for _, r := range records {
		l.records = append(l.records, r.Clone())
	}
	return nil
}
func (*logRecorder) Shutdown(context.Context) error   { return nil }
func (*logRecorder) ForceFlush(context.Context) error { return nil }

func newTracedRouter(t *testing.T, logger *slog.Logger) (*gin.Engine, *tracetest.InMemoryExporter) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	spans := tracetest.NewInMemoryExporter()
	r, err := newRouter(t.Context(), logger, sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	if err != nil {
		t.Fatal(err)
	}
	return r, spans
}

func requireOneSpan(t *testing.T, exporter *tracetest.InMemoryExporter) tracetest.SpanStub {
	t.Helper()
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	return spans[0]
}

func TestTracesHideTodoNames(t *testing.T) {
	r, spans := newTracedRouter(t, slog.New(slog.DiscardHandler))
	do(t, r, http.MethodDelete, "/todo/secret", "", http.StatusNotFound)

	span := requireOneSpan(t, spans)
	if !strings.Contains(span.Name, "/todo/:name") || strings.Contains(span.Name, "secret") {
		t.Errorf("unexpected span name %q", span.Name)
	}
	var path string
	for _, a := range span.Attributes {
		if a.Key == "url.path" {
			path = a.Value.AsString()
		}
		if strings.Contains(a.Value.String(), "secret") {
			t.Errorf("attribute %s contains the todo name: %s", a.Key, a.Value.String())
		}
	}
	if path != "/todo/:name" {
		t.Errorf("got url.path %q, want the route template", path)
	}
}

func TestTracesExcludeScrapes(t *testing.T) {
	r, spans := newTracedRouter(t, slog.New(slog.DiscardHandler))
	do(t, r, http.MethodGet, "/metrics", "", http.StatusOK)
	if n := len(spans.GetSpans()); n != 0 {
		t.Errorf("scrape created %d spans", n)
	}
}

func TestTracesRecordPanicAsError(t *testing.T) {
	r, spans := newTracedRouter(t, slog.New(slog.DiscardHandler))
	r.GET("/panic", func(*gin.Context) { panic("boom") })
	do(t, r, http.MethodGet, "/panic", "", http.StatusInternalServerError)
	if got := requireOneSpan(t, spans).Status.Code; got != codes.Error {
		t.Errorf("got span status %v, want %v", got, codes.Error)
	}
}

func TestRequestLogsCarryTraceID(t *testing.T) {
	logs := &logRecorder{}
	provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(logs)))
	r, spans := newTracedRouter(t, otelslog.NewLogger(serviceName, otelslog.WithLoggerProvider(provider)))
	do(t, r, http.MethodGet, "/todo", "", http.StatusOK)

	span := requireOneSpan(t, spans)
	if len(logs.records) != 1 {
		t.Fatalf("got %d log records, want 1", len(logs.records))
	}
	if got, want := logs.records[0].TraceID(), span.SpanContext.TraceID(); got != want {
		t.Errorf("got log trace ID %s, want %s", got, want)
	}
}
