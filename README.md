# todo

A small todo app in Go, with logs and metrics you can explore in Grafana.

## Commands

With minikube running:

```sh
make deploy   # build the app and install everything on minikube
make forward  # make it reachable on localhost until Ctrl+C
```

Then open the app at http://localhost:8080 and Grafana at http://localhost:3000.
Loki is on port 3100 and Prometheus on port 9090.

## Architecture

```mermaid
flowchart LR
    browser([Browser])

    subgraph minikube
        todo["todo<br/>Go + Gin, in-memory list"]
        loki[("Loki<br/>logs")]
        prometheus[("Prometheus<br/>metrics")]
        grafana["Grafana"]
    end

    browser -->|"web page and /todo API"| todo
    todo -->|"pushes request logs (OTLP)"| loki
    prometheus -->|"scrapes /metrics every 15s"| todo
    grafana -->|queries| loki
    grafana -->|queries| prometheus
```

Arrows point from the component that starts the request.

| Component | What it does |
| --- | --- |
| **todo** | One Go binary that serves the web page (`/`), the JSON API (`/todo`) and its metrics (`/metrics`). Todos live in memory, so they reset on restart and the app runs as a single replica. |
| **Loki** | Stores one log record per request: method, route, status and duration. The app sends them in batches using OpenTelemetry. Without an OTLP endpoint, they are dropped. |
| **Prometheus** | Collects HTTP metrics, Go runtime metrics and the number of active and inactive todos. |
| **Grafana** | Shows the logs and metrics, with Loki and Prometheus already set up as data sources. |

Each component is a Helm chart in `charts/`, with its dev settings in `values/`.
