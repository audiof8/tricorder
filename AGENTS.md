# AGENTS.md

## Project Overview

`tricorder` is a lightweight Linux system telemetry agent written in Go. It polls hardware sensors on a fixed interval, caches readings in an in-memory ring buffer, and serves current metrics and time-series history as JSON over HTTP (intended for local-network consumers such as a macOS menu bar app).

## Architecture & Package Coupling

Keep packages under `internal/` strictly decoupled: sibling packages must **not** import one another. `internal/metric` is the only shared leaf package (pure data types, stdlib-only). All wiring happens in `cmd/service/main.go`.

- `cmd/service/main.go` — CLI flags, composition root, graceful shutdown (`SIGINT`/`SIGTERM`).
- `internal/metric` — shared value types (`Raw`, `Sample`, `Metric`, `Snapshot`, `Series`, `History`, `Value`). `Value` marshals `NaN`/`Inf` as JSON `null` to represent missing readings without breaking chart time alignment.
- `internal/config` — TOML loader and validator for `configs/sensors.toml` (disallows unknown fields, duplicate names, duplicate matchers, and negative `max` values).
- `internal/hwmon` — Linux `/sys/class/hwmon` reader. Converts hwmon ABI millidegrees to Celsius and deduplicates duplicate labels per chip.
- `internal/procfs` — Linux `/proc/stat` and `/proc/meminfo` reader exposing `cpu_usage` (`%`), `mem_usage` (`%`), and `mem_used` (`GiB`) under driver `"proc"`.
- `internal/store` — thread-safe (`sync.RWMutex`) fixed-size ring buffer storing shared Unix-second timestamps and per-metric value arrays. Backs both latest snapshot and history queries, and computes optional `percent`/`percents` (rounded integer, clamped `0..100`) on read from private per-sensor `max` values without exposing `max` in the API.
- `internal/collector` — periodic poller that collects immediately on `Run`, queries all `Source` implementations concurrently (`sync.WaitGroup.Go`), maps raw readings to configured `Rule`s, and pushes samples into `Store`. Partial source failures log a warning and record `NaN` for missing sensors.
- `internal/server` — stdlib `net/http` JSON API (`GET /metrics`, `GET /history`). Reads only from the in-memory store.
- `Makefile` & `deploy/tricorder.service` — build, test, and `systemd` installation/update targets.

## HTTP API

- `GET /metrics` — latest cached snapshot (`timestamp` in Unix seconds + `metrics[]`, with optional `percent` when sensor `max` is configured). Supports optional `?name=...` and `?group=...`.
- `GET /history` — time-series response (`timestamps[]` in Unix seconds + `metrics[].values[]`, with optional `percents[]` when sensor `max` is configured). Supports optional `?name=...`, `?group=...`, and `?minutes=<positive int>`.
- Returns `503` if no sample has been collected yet, `400` on invalid query params.

## Configuration

`configs/sensors.toml` defines the sensors to expose and their display metadata:

```toml
[[sensor]]
driver = "spd5118"
device = "1-0051" # optional; use when multiple identical devices share driver+label
label = "temp1"
name = "RAM A2"
group = "memory"

[[sensor]]
driver = "nct6687"
label = "fan14"
name = "Top Fan (Out)"
group = "fans"
max = 1200 # optional; internal max used to compute 0..100 integer percent/percents
```

## Adding a New Sensor Source (e.g. Discrete NVIDIA GPU)

1. Create a new package (e.g. `internal/nvidia`) that imports only `internal/metric` and stdlib/driver bindings.
2. Implement `Read(ctx context.Context) ([]metric.Raw, error)` returning already-normalized values and units (e.g. `C`, `RPM`, `%`, `W`, `GiB`).
3. Pass the new source into `collector.New(...)` in `cmd/service/main.go` and add matching `[[sensor]]` entries to `configs/sensors.toml`.

## Coding Conventions

- Standard library first; avoid adding third-party dependencies unless clearly necessary (currently only `github.com/pelletier/go-toml/v2`).
- Idiomatic Go: exported struct fields instead of getters, consumer-defined interfaces, no global state, explicit `context.Context` propagation, modern stdlib helpers (e.g. `sync.WaitGroup.Go`).
- Naming: prefer clear, descriptive variable names over cryptic abbreviations (e.g. `decoder`, `metricsStore`, `httpServer` rather than `dec`, `st`, `srv`).
- Error formatting: use `%v` by default; use `%w` only when callers inspect the error with `errors.Is` or `errors.As`.
- Comments: write in English, concisely, and only where non-obvious behavior or invariants need explanation.
- No `panic` in runtime logic; handle partial hardware read errors gracefully.

## Common Commands

```bash
make test
make vet
make update
go run ./cmd/service -config configs/sensors.toml -addr :8080 -interval 10s -history 15m
```
