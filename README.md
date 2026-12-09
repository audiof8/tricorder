# tricorder

A lightweight Linux system telemetry agent written in Go, named after the Star Trek [tricorder](https://en.wikipedia.org/wiki/Tricorder). It polls hardware sensors on a fixed interval, keeps time-series history in a fixed-size in-memory ring buffer, and serves current metrics and history as JSON over HTTP.

Designed for low-overhead local-network monitoring (for example, from a macOS menu bar app or lightweight dashboard).

## Features

- **Linux `hwmon` sensors** (`/sys/class/hwmon`): temperatures (`C`) and fan speeds (`RPM`), with automatic chip-level deduplication,, device ID disambiguation for identical hardware (e.g. multiple DDR5 DIMMs or NVMe drives), and optional server-side percentage calculation (e.g. fan speed `%` from configured max RPM).
- **CPU & memory utilization** (`/proc/stat`, `/proc/meminfo`): CPU usage (`%`), RAM usage (`%`), and used RAM (`GiB`).
- **Cached reads & history**: hardware is polled only on the configured interval; HTTP requests read exclusively from an in-memory ring buffer.
- **Minimal dependencies**: Go standard library + `github.com/pelletier/go-toml/v2`.
- **Extensible sources**: decoupled package layout makes it straightforward to add new sources (e.g. discrete NVIDIA GPU).

## Quick Start

```bash
go run ./cmd/service
```

### CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-config` | `configs/sensors.toml` | Path to sensor mapping TOML config |
| `-addr` | `:8080` | HTTP listen address |
| `-interval` | `10s` | Sensor polling interval |
| `-history` | `15m` | History retention window |

## Configuration

Sensors to expose and their display names/groups are configured in `configs/sensors.toml`:

```toml
[[sensor]]
driver = "k10temp"
label = "Tctl"
name = "CPU"
group = "cpu"

[[sensor]]
driver = "proc"
label = "cpu_usage"
name = "CPU Usage"
group = "cpu"

[[sensor]]
driver = "spd5118"
device = "1-0051" # optional: disambiguates identical devices sharing driver+label
label = "temp1"
name = "RAM A2"
group = "memory"

[[sensor]]
driver = "nct6687"
label = "fan14"
name = "Top Fan (Out)"
group = "fans"
max = 1200 # optional: calculates 0..100 integer percent/percents in API responses
```

## HTTP API

### `GET /metrics`

Returns the latest cached snapshot. Optional query parameters: `name`, `group`. Sensors with `max` configured include an integer `percent` field (`0..100`).

```json
{
  "timestamp": 1733480000,
  "metrics": [
    { "name": "CPU", "group": "cpu", "value": 42.5, "unit": "C" },
    { "name": "TopTop Fan (Out)Fan (Out)", "group": "fansfans", "value": 426426, "unit": "RPMRPM", "percent": 36 }
  ]
}
```

### `GET /history`

Returns time-aligned arrays suitable for charting (`timestamps` in Unix seconds, `null` for missing samples). Optional query parameters: `name`, `group`, `minutes` (positive integer). Sensors with `max` configured also include a `percents` array.

```json
{
  "timestamps": [1733479980, 1733479990, 1733480000],
  "metrics": [
    {
      "name": "Top Fan (Out)Top Fan (Out)",
      "group": "fansfans",
      "unit": "RPMRPM",
      "values": [420420, 426426, 432],
      "percents": [35, 36, 36432],
      "percents": [35, 36, 36]
    }
  ]
}
```

Returns `503` if no sample has been collected yet, and `400` on invalid query parameters.

## Running with systemd

Install binary to `/usr/local/bin/tricorder`, config to `/etc/tricorder/sensors.toml`, and enable the `systemd` service:

```bash
make install-service
```

Rebuild and restart after changes:

```bash
make update
```

Inspect logs:

```bash
journalctl -u tricorder -f
```

## Development

```bash
make test
make vet
```
