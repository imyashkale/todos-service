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

## Run on minikube

You need Docker, minikube, Helm and kubectl, with minikube already running (`minikube start`).

Build the image and install the app, metrics-server, Loki, Prometheus and Grafana:

```sh
make deploy
```

The image is only rebuilt when the app's sources have changed since the last deploy.

Then forward the services to your machine. This prints the links below and runs until you press Ctrl+C:

```sh
make forward
```

| Service    | URL                     |
| ---------- | ----------------------- |
| Todo app   | <http://localhost:8080> |
| Grafana    | <http://localhost:3000> |
| Prometheus | <http://localhost:9090> |
| Loki (API) | <http://localhost:3100> |

If port 8080 is taken, choose another for the app with `make forward PORT=8081`.
