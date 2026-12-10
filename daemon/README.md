# nexiqd

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The daemon on every NEXIQ screen. It:

- holds the device's identity: an ECDSA P-256 key made on first boot
  (`$NEXIQ_DATA/identity.key`); the device id derives from the public key;
- keeps a WebSocket to the cloud (`/v1/connect`, protocol v1 in
  [`protocol/devicewire`](../protocol/devicewire)), proving the key on every
  connect, with jittered backoff and the cloud's `goaway` drain;
- shows the pairing code and link the cloud issues, until the screen is claimed;
- fetches the manifest (ETag'd), caches its assets, and resolves schedules on
  the device, so the screen plays offline;
- journals proof of play from the player and sends it in acknowledged batches;
- answers commands (reboot, display power, identify, refresh, clear cache) and
  reports status, metrics and events;
- advertises Bluetooth setup (`NEXIQ-XXXX`) for a phone that stays on its own
  Wi-Fi (`protocol/ble-setup.md`). The WPA2 setup network and its API on
  `192.168.4.1:8080` come up only as the fallback, or on a board with no radio;
- serves the player on `127.0.0.1:8090`: server-sent events for state and
  program, cached assets, plays, first frame, first-run settings, power.

Hardware is reached only through `internal/hal` (`hal/netmgr` over nmcli,
`hal/bluez` over D-Bus, `hal/power` over systemd path units, `hal/fake` for
development and tests).

## Layout

| Package | What |
|---------|------|
| `cmd/nexiqd` | Entry point; `nexiqd identity --json`, `nexiqd version` |
| `internal/agent` | Orchestration: link handler, commands, content, setup mode, player backend |
| `internal/link` | The cloud socket: handshake, dispatch, backoff |
| `internal/manifest` | Fetch (If-None-Match) and the stored manifest |
| `internal/assets` | Media cache, named by hash, verified |
| `internal/schedule` | What plays when (time zones, DST, overnight, precedence) |
| `internal/pop` | Proof-of-play journal |
| `internal/playerapi` | The player's loopback API |
| `internal/setup` | The phone's setup API ([contract](../protocol/local-openapi.yaml)) |
| `internal/state` | Remembered settings (no credentials, no cloud address) |
| `internal/identity`, `internal/sdnotify`, `internal/sysinfo`, `internal/fsutil` | Key, systemd, telemetry, atomic writes |
| `internal/cloudtest` | A fake cloud for tests: every frame is checked against the schemas |

## Build and test

```bash
go test -race ./...                                  # coverage gate in CI: 70%
GOOS=linux GOARCH=arm64 go build -mod=vendor -o ../build/nexiqd ./cmd/nexiqd
go mod vendor                                        # after changing dependencies
```

The protocol module is vendored, so Buildroot builds `daemon/` on its own
(`os/buildroot/package/nexiqd`).

## Run locally

```bash
NEXIQ_HAL=fake NEXIQ_ALLOW_INSECURE=1 NEXIQ_DATA=$PWD/.data \
  NEXIQ_CLOUD_URL=ws://localhost:8787/v1/connect go run ./cmd/nexiqd
```

with the cloud from `task dev`. The screen appears unclaimed; its pairing code
is in the player's event stream: `curl -N localhost:8090/v1/player/events`.

## Environment

| Variable | Default |
|----------|---------|
| `NEXIQ_CLOUD_URL` | required (the image's `channel.env`) |
| `NEXIQ_DATA` | `/var/lib/nexiq` |
| `NEXIQ_PLAYER_API` | `127.0.0.1:8090` |
| `NEXIQ_SETUP_API` | `192.168.4.1:8080` |
| `NEXIQ_RUN_DIR` | `/run/nexiq` |
| `NEXIQ_WIFI_IFACE` | `wlan0` |
| `NEXIQ_HAL` | unset (`fake` for development) |
| `NEXIQ_ALLOW_INSECURE` | unset (`1` allows `ws://`) |
| `NEXIQ_LOG_LEVEL` | `info` |
