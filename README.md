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
flowchart TB
    user([Browser])

    subgraph minikube
        subgraph app["todo pod :8080"]
            routes["Gin routes<br/>/ and /todo"]
            store[("Todo list<br/>in memory")]
            otel["OpenTelemetry<br/>logs and metrics"]
        end

        subgraph observability["Observability"]
            loki[("Loki<br/>:3100")]
            prometheus[("Prometheus<br/>:9090")]
            grafana["Grafana<br/>:3000"]
        end
    end

    user -->|"manage todos"| app
    routes <-->|"read / write"| store
    routes -->|"record requests"| otel
    otel -.->|"logs, pushed (OTLP)"| loki
    otel -.->|"metrics, scraped every 15s"| prometheus
    loki -.->|"logs"| grafana
    prometheus -.->|"metrics"| grafana

    classDef appStyle fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef obsStyle fill:#ffedd5,stroke:#ea580c,color:#7c2d12
    class routes,store,otel appStyle
    class loki,prometheus,grafana obsStyle
```

Arrows show where data flows. Dotted arrows carry logs and metrics.

| Component | What it does |
| --- | --- |
| **todo** | One Go binary that serves the web page (`/`), the JSON API (`/todo`) and its metrics (`/metrics`). Todos live in memory, so they reset on restart and the app runs as a single replica. |
| **Loki** | Stores one log record per request: method, route, status and duration. The app sends them in batches using OpenTelemetry. Without an OTLP endpoint, they are dropped. |
| **Prometheus** | Collects HTTP metrics, Go runtime metrics and the number of active and inactive todos. |
| **Grafana** | Shows the logs and metrics, with Loki and Prometheus already set up as data sources. |

Each component is a Helm chart in `charts/`, with its dev settings in `values/`.
