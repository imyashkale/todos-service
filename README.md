# todo

A small todo API and web page written in Go, with metrics and logs you can view in Grafana.

## Architecture

```text
                       ┌────────────────────────┐
                       │     Browser / curl     │
                       └───────────┬────────────┘
                                   │ HTTP :8080
                                   │
┌─ minikube ───────────────────────┼───────────────────────────────────┐
│                                  │                                   │
│                                  │                                   │
│   ┌──────────────────────────────▼───────────────────────────────┐   │
│   │ todo  (Go + Gin, 1 replica)                                  │   │
│   │                                                              │   │
│   │  ┌───────────────────────────┐     ┌──────────────────────┐  │   │
│   │  │ Middleware                │     │ GET /                │  │   │
│   │  │ 1. otelgin   metrics      ├────►│ GET, POST /todo      │  │   │
│   │  │ 2. logger    request logs │     │ PUT /todo/:name      │  │   │
│   │  │ 3. recovery  panics       │     │ DELETE /todo/:name   │  │   │
│   │  └───────────────────────────┘     └──────────┬───────────┘  │   │
│   │                                               ▼              │   │
│   │  ┌───────────────────────────┐     ┌──────────────────────┐  │   │
│   │  │ GET /metrics              │     │ In-memory []Todo     │  │   │
│   │  └───────────────────────────┘     └──────────────────────┘  │   │
│   └─────────────▲─────────────────────────────────┬──────────────┘   │
│                 │                                 │                  │
│                 │ scrape every 15s                │ OTLP logs        │
│                 │                                 ▼                  │
│      ┌──────────┴────────────────┐     ┌──────────────────────┐      │
│      │ Prometheus :9090          │     │ Loki :3100           │      │
│      └──────────▲────────────────┘     └──────────▲───────────┘      │
│                 │                                 │                  │
│                 │ PromQL                          │ LogQL            │
│                 │                                 │                  │
│      ┌──────────┴─────────────────────────────────┴───────────┐      │
│      │ Grafana :3000                                          │      │
│      └────────────────────────────────────────────────────────┘      │
└──────────────────────────────────────────────────────────────────────┘
```

- Todos live in memory, so they reset when the app restarts.
- `/metrics` skips the middleware, so scrapes are not counted as traffic.
- Request logs are dropped if no OTLP endpoint is set.
