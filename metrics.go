package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

const serviceName = "todo"

// newResource describes this service in the metrics and logs it emits.
func newResource(ctx context.Context) (*resource.Resource, error) {
	// WithFromEnv comes last so OTEL_SERVICE_NAME can override the default name.
	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(attribute.String("service.name", serviceName)),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, fmt.Errorf("create resource: %w", err)
	}
	return res, nil
}

// setupMetrics returns a meter provider and the handler that exposes everything
// recorded through it in the Prometheus format.
func setupMetrics(ctx context.Context) (metric.MeterProvider, http.Handler, error) {
	registry := prometheus.NewRegistry()

	exporter, err := otelprom.New(
		otelprom.WithRegisterer(registry),
		otelprom.WithoutScopeInfo(),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create prometheus exporter: %w", err)
	}

	res, err := newResource(ctx)
	if err != nil {
		return nil, nil, err
	}

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
		sdkmetric.WithResource(res),
	)

	if err := runtime.Start(runtime.WithMeterProvider(provider)); err != nil {
		return nil, nil, fmt.Errorf("start runtime metrics: %w", err)
	}

	return provider, promhttp.HandlerFor(registry, promhttp.HandlerOpts{}), nil
}

// registerTodoGauge reports the current number of todos, calling count on every scrape.
func registerTodoGauge(provider metric.MeterProvider, count func() (active, inactive int64)) error {
	_, err := provider.Meter("imyashkale/todo").Int64ObservableGauge(
		"todo.items",
		metric.WithDescription("Number of todos currently stored."),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			active, inactive := count()
			o.Observe(active, metric.WithAttributes(attribute.Bool("active", true)))
			o.Observe(inactive, metric.WithAttributes(attribute.Bool("active", false)))
			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("register todo gauge: %w", err)
	}
	return nil
}
