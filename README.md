# todo

A small todo API and web page written in Go, with metrics, logs and traces you can view in Grafana.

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
│   │  │ 1. otelgin   metrics,     ├────►│ GET, POST /todo      │  │   │
│   │  │              traces       │     │ PUT /todo/:name      │  │   │
│   │  │ 2. logger    request logs │     │ DELETE /todo/:name   │  │   │
│   │  │ 3. recovery  panics       │     │                      │  │   │
│   │  └───────────────────────────┘     └──────────┬───────────┘  │   │
│   │                                               ▼              │   │
│   │  ┌───────────────────────────┐     ┌──────────────────────┐  │   │
│   │  │ GET /metrics              │     │ In-memory []Todo     │  │   │
│   │  └───────────────────────────┘     └──────────────────────┘  │   │
│   └─────────▲─────────────────────┬─────────────────────┬────────┘   │
│             │                     │                     │            │
│             │ scrape every 15s    │ OTLP logs           │ OTLP traces│
│             │                     ▼                     ▼            │
│   ┌─────────┴────────┐  ┌──────────────────┐  ┌──────────────────┐   │
│   │ Prometheus :9090 │  │ Loki :3100       │  │ Tempo :3200      │   │
│   └─────────▲────────┘  └─────────▲────────┘  └─────────▲────────┘   │
│             │                     │                     │            │
│             │ PromQL              │ LogQL               │ TraceQL    │
│             │                     │                     │            │
│   ┌─────────┴─────────────────────┴─────────────────────┴────────┐   │
│   │ Grafana :3000                                                │   │
│   └──────────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────────┘
```

- Todos live in memory, so they reset when the app restarts.
- `/metrics` skips the middleware, so scrapes are not counted as traffic or traced.
- Logs and traces record the route template, not the path, so todo names stay out of them.
- In Grafana, each request log links to its trace and each trace links back to its log.
- Request logs and traces are dropped if no OTLP endpoint is set.

## Run on minikube

You need Docker, minikube, Helm and kubectl, with minikube already running (`minikube start`).

Build the image and install the app, metrics-server, Loki, Tempo, Prometheus and Grafana:

```sh
make deploy
```

The image is only rebuilt when the app's sources have changed since the last deploy.

Then forward the services to your machine. This prints the links below and runs until you press Ctrl+C:

```sh
make forward
```

| Service     | URL                     |
| ----------- | ----------------------- |
| Todo app    | <http://localhost:8080> |
| Grafana     | <http://localhost:3000> |
| Prometheus  | <http://localhost:9090> |
| Loki (API)  | <http://localhost:3100> |
| Tempo (API) | <http://localhost:3200> |

If port 8080 is taken, choose another for the app with `make forward PORT=8081`.

To remove everything `make deploy` installed:

```sh
make uninstall
```

Use `make uninstall-monitoring` or `make uninstall-app` to remove only one part. Prometheus data is deleted with its release, but the Loki and Tempo volumes are kept, so a later deploy picks up the old logs and traces. To delete those too:

```sh
kubectl --context minikube delete pvc storage-loki-0 storage-tempo-0
```
