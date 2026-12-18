# FieldNode

A small Go service for monitoring a remote battery-powered device. FieldNode reads voltage and temperature over Modbus TCP, publishes JSON to an MQTT broker, and exposes a REST health endpoint. A simulator makes the entire experiment reproducible without hardware.

**What happens when the device goes quiet?** A failed sensor stops new measurements. A failed broker stops acknowledgements, even while the sensor keeps returning new values. FieldNode exposes the two timestamps separately so an operator can tell the difference.

```mermaid
flowchart LR
  S[Simulated sensor] -->|Modbus TCP| N[FieldNode]
  N -->|MQTT QoS 1| B[Mosquitto]
  N -->|GET /health| H[Operator]
```

## Run the demo

From the repository root with Docker Compose v2 and curl, run

```sh
docker compose up -d --build
curl -i http://127.0.0.1:8080/health
docker compose exec broker mosquitto_sub -t fieldnode/demo/telemetry -C 3 -v
```

The first poll may run before the other services are ready. Retry after a few seconds. To interrupt each dependency in turn and check automatic recovery, run

```sh
sh deploy/recovery.sh
docker compose logs node
docker compose down
```

The script stops and restarts the demo sensor and broker. Leave the node running throughout. All host ports bind to loopback. The anonymous broker and plaintext protocols are for an isolated local demo only.

## Read the results

The HTTP response describes the **last completed cycle**. A request during a poll still shows the previous result. Example from a healthy cycle with illustrative timestamps

```json
{
  "state": "ok",
  "last_reading": {
    "sampled_at": "2026-12-18T10:00:00Z",
    "battery_mv": 12800,
    "temperature_c": 22
  },
  "last_ack": "2026-12-18T10:00:00.015Z",
  "published": 1,
  "failed_cycles": 0
}
```

| State | HTTP | Meaning |
| --- | --- | --- |
| starting | 503 | No cycle has finished. |
| ok | 200 | The broker acknowledged the reading. |
| sensor_unavailable | 503 | The Modbus read failed. The previous reading stays visible with its original timestamp. |
| broker_unavailable | 503 | A new reading arrived but publication failed or timed out. Check last_ack. |

The MQTT payload is the inner last_reading object. Missing timestamps mean that no corresponding event has succeeded yet. Counters reset on process restart.

## Design choices

- **Sensor contract.** Unit 1, function 03, two holding registers from address 0. Register 0 is unsigned millivolts. Register 1 is signed tenths of a degree Celsius. The simulator accepts this single request per TCP connection and generates a repeating test pattern.
- **Recovery.** Each cycle opens a fresh Modbus connection. MQTT stays connected across successful cycles. The next cycle retries a failed connection. The default delay is two seconds after each cycle finishes, so slow network operations reduce sampling frequency.
- **Delivery.** QoS 1 acknowledges broker receipt. Duplicates are possible. There is no durable backlog. Samples missed during outages can be lost. This trade-off suits a live status display. An audit log would need persistent storage, stable sample IDs and deduplication.
- **Scope.** One simulated device and a fixed MQTT client ID. Before running multiple nodes, give each a unique client ID and topic. No physical hardware or cellular link is required or tested.

## Test without Docker

With Go 1.23 or newer and a C compiler for the race detector, run

```sh
go vet ./...
go test -race -v ./...
```

The integration test uses real local TCP sockets, the included Modbus simulator and a temporary Mochi MQTT broker. It checks JSON payloads, counters and HTTP status through sensor and broker outages. See [the test](internal/node/node_test.go) and [monitoring loop](internal/node/node.go). The GitHub Actions workflow also exercises Compose with Mosquitto.

## Run on a Linux host

To use systemd instead of the containerised node, first stop the full demo. Run only the two dependencies, then install the Go binary and unit on a systemd host.

```sh
docker compose down
docker compose up -d --build broker sensor
go build -o bin/fieldnode ./cmd/fieldnode
sudo install -m 0755 bin/fieldnode /usr/local/bin/fieldnode
sudo install -m 0644 deploy/fieldnode.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now fieldnode.service
journalctl -u fieldnode.service -n 20
curl -i http://127.0.0.1:8080/health
```

The unit starts only the monitor. Manage the dependencies separately after reboot. Use `bin/fieldnode -help` for addresses and timing options. To stop the host demo, run `sudo systemctl disable --now fieldnode.service` followed by `docker compose down`.

For a 64-bit ARM Linux target, cross-compile on the development machine and copy the resulting binary to the target before installing it.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/fieldnode-arm64 ./cmd/fieldnode
```
