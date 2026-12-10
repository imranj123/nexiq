# NEXIQ Digital Signage

Author: **Arshad Aiyoob** · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Cloud-managed digital signage for TV displays driven by a Raspberry Pi.

- Operators manage screens, content, playlists and schedules from the **admin** web console.
- Field setup uses the **mobile** app over Bluetooth. The screen's own Wi-Fi is only the fallback.
- The TV runs a **flutter-pi** player that talks to **nexiqd** on the Pi.

The platform team runs a multi-tenant **platform console** at `admin.<domain>`. Customers sign up
themselves at `app.<domain>` and pay per screen through Stripe, or are set up by sales on a manual
plan ([billing runbook](docs/runbooks/billing.md), [ADR 0014](docs/adr/0014-billing.md)).

> The program to take this to a production, commercial product is in
> [`docs/superpowers/specs/2026-09-25-production-platform-design.md`](docs/superpowers/specs/2026-09-25-production-platform-design.md);
> key decisions are recorded in [`docs/adr/`](docs/adr/README.md).

## Architecture

```text
┌─────────────────┐     HTTPS/WSS      ┌──────────────────┐
│  Admin web      │◄──────────────────►│  NEXIQ cloud     │
│  (org + platform│                    │  (Go API + WS    │
│   consoles)     │                    │   gateway)       │
└─────────────────┘                    └────────┬─────────┘
                                                │ WSS
┌─────────────────┐  Bluetooth (default)        │
│  Mobile app     │◄──────────────────►┌───────▼─────────┐
│  (Expo)         │  Wi-Fi fallback     │  nexiqd         │
└─────────────────┘  192.168.4.1:8080   │  (Go daemon)    │
                                        └───────┬─────────┘
                                                │ 127.0.0.1:8090
                                        ┌───────▼─────────┐
                                        │  flutter-pi     │
                                        │  player         │
                                        └─────────────────┘
```

| Component | Path | Role |
|-----------|------|------|
| **Cloud** | `cloud/` | Multi-tenant control plane (Go, PostgreSQL): orgs, devices, content, device gateway |
| **Web consoles** | `apps/admin/` | Org console (`<slug>.<domain>`), platform console (`admin.<domain>`) and sign-in and signup (`app.<domain>`): React, shadcn/ui, embedded in the cloud image |
| **Mobile** | `apps/mobile/` | Expo app: fleet, content, approvals, and on-site screen setup |
| **nexiqd** | `daemon/` | Bluetooth setup, Wi-Fi, cloud WebSocket, player API. The setup network is the fallback |
| **Player** | `player/` | Flutter app rendered by **flutter-pi** on the Pi (no X11/Chromium) |
| **Appliance OS** | `os/` | Buildroot external tree, U-Boot chainload, read-only squashfs image |
| **Protocols** | `protocol/` | Cloud API, device protocol v1, screen setup and player contracts ([protocol/README.md](protocol/README.md)) |
| **Brand assets** | `assets/brand/` | Splash artwork, copied into the image at build time |

## Development

### Prerequisites

Docker (for the local stack), Node 22 and Go 1.26. [mise](https://mise.jdx.dev)
installs the pinned versions from `.mise.toml` (`mise install`). The task
runner is [Task](https://taskfile.dev): `task --list` shows everything.

### Run the stack

```bash
task dev:deps     # Postgres :5433, S3 (RustFS) :9000, Mailpit :8025, stripe-mock :12111
task dev:seed     # platform admin boss@nexiq.test / nexiq-dev-password, demo org "acme"
task dev:cloud    # cloud on :8787 (API, device gateway, worker); metrics on :9090
task dev:admin    # web consoles: http://app.nexiq.localhost:5173, admin., acme.
task dev:sim      # simulated screens (SCREENS=3): codes and state at http://127.0.0.1:7070/devices
```

Each console has its own host under `NEXIQ_BASE_DOMAIN` (`nexiq.localhost` in
development, which browsers resolve to this machine): `app.` to sign in and
pick an organization, `<slug>.` for an organization, `admin.` for the platform
console. Demo accounts and their second factors are listed in
[apps/admin/README.md](apps/admin/README.md#demo-credentials); emails land in
Mailpit.

All local services bind to `127.0.0.1`. Copy `.env.example` to `.env` to
override defaults. Without Task, the same commands are plain
`docker compose` / `go run` / `npm run` calls (see `Taskfile.yml`).

Mobile: `task dev:mobile` (Expo). For a physical Android phone over USB:
`adb reverse tcp:8787 tcp:8787`.

A real screen on the LAN (a Pi on the same Wi-Fi as this machine) needs to
reach the cloud and its media storage at this machine's address, say
`192.168.1.12`:

1. Build its image on the local channel: `NEXIQ_CHANNEL=local
   NEXIQ_LOCAL_CLOUD_URL=ws://192.168.1.12:8787/v1/connect os/docker/build.sh
   rpi3_64_prebuilt` (see `os/README.md`).
2. Publish S3 on the LAN too, in a `compose.override.yaml` (gitignored):
   `services: { s3: { ports: ["192.168.1.12:9000:9000"] } }`.
3. Run the cloud with `NEXIQ_S3_PUBLIC_ENDPOINT=http://192.168.1.12:9000`, so
   the media links it signs point there and not at `localhost`, which on the
   Pi is the Pi.

### Test and lint

```bash
task test         # cloud, daemon, admin, mobile, OS static suites
task test:cloud   # needs `task dev:deps` for Postgres
task test:e2e     # browser tests of the web consoles against the real cloud (needs `task dev:deps`)
task lint         # golangci-lint (both Go modules), ESLint, TypeScript
```

The cloud tests create a throwaway database per test through
`NEXIQ_TEST_DATABASE_URL`; they fail (never skip) when it is unset, because
they are the tenant-isolation tests. They also refuse a superuser login, for
whom Postgres skips row-level security: the compose database logs the cloud
in as an ordinary `nexiq` role (a data volume from before that needs
`task dev:reset`).

### Continuous integration

| Workflow | Runs on | What it checks |
|----------|---------|----------------|
| `ci.yml` | pull requests, `main` | Lint, typecheck, tests and builds for each component the change touches; browser end-to-end tests of the web consoles served by the cloud (Playwright, with Postgres and Mailpit); the cloud image (built, contract-checked and run) and a kind install of the Helm chart (install, upgrade, failed migration); chart lint, schemas and alert rules; drift checks for the OpenAPI contract and the apps' generated clients. `CI OK` summarises them. |
| `security.yml` | pull requests, `main`, weekly | gitleaks, Semgrep (new findings only on PRs), osv-scanner, Trivy, zizmor. CodeQL and dependency review run when the repository variable `ENABLE_GHAS` is `true`. |
| `pr-hygiene.yml` | pull requests | Conventional Commit PR titles (`fix(cloud): …`), area labels. |
| `images.yml` | `main` | Builds the multi-arch cloud image once per commit, with an SBOM and provenance, gates it on Trivy and signs it with cosign. |
| `deploy.yml` | Images on `main`, `platform-v*` tags, manual | Promotes that image by digest: every merge to dev, every platform release to staging, and a staging-verified release to production by a maintainer. See [deploy/README.md](deploy/README.md). |
| `release.yml` | manual | Cuts a `platform`, `device` or `mobile` release: version and notes from Conventional Commits, the platform image retagged without a rebuild. |
| `os-image.yml` | nightly, `device-v*` tags, manual | Builds appliance images on the self-hosted Buildroot runner, boots QEMU there, and attaches release images to the GitHub release. Local player testing is a real Pi, not QEMU. See [deploy/runners/README.md](deploy/runners/README.md). |

Repository settings to apply once:

- Protect `main` and require **CI OK**, **Conventional PR title** and the
  `security.yml` checks.
- Allow squash merges only, using the PR title as the commit subject.
- Enable Renovate on the repository. Tool versions in workflows carry
  `# renovate:` comments so they stay current.

### Device daemon

```bash
cd daemon && NEXIQ_HAL=fake NEXIQ_ALLOW_INSECURE=1 NEXIQ_DATA=$PWD/.data \
  NEXIQ_CLOUD_URL=ws://localhost:8787/v1/connect go run ./cmd/nexiqd
```

| Variable | Default | Meaning |
|----------|---------|---------|
| `NEXIQ_CLOUD_URL` | none (the image's `channel.env`) | Device endpoint, `wss://devices.<domain>/v1/connect` |
| `NEXIQ_DATA` | `/var/lib/nexiq` (`/data/nexiq` on the appliance) | Device key, state, manifest, media cache, play journal |
| `NEXIQ_PLAYER_API` | `127.0.0.1:8090` | Player API (events, assets, plays) |
| `NEXIQ_SETUP_API` | `192.168.4.1:8080` | Phone setup API, only while the setup network is up |
| `NEXIQ_RUN_DIR` | `/run/nexiq` | Reboot/poweroff flags |
| `NEXIQ_WIFI_IFACE` | `wlan0` | Wi-Fi interface |
| `NEXIQ_HAL` | unset | `fake` fakes Wi-Fi and power for development |
| `NEXIQ_ALLOW_INSECURE` | unset | `1` allows a `ws://` cloud URL (development only) |

`nexiqd identity --json` prints the device id and public key, which inventory
registration takes. See [daemon/README.md](daemon/README.md).

## Build a flashable Pi image

```bash
os/docker/build.sh rpi4_64
```

Boards: `rpi3_64`, `rpizero2w_64`, `rpi4_64`, `rpi5` (and `qemu_aarch64` for
CI only). ARM64 only; Buildroot is pinned to the `2026.02.3` LTS release. See
`os/README.md` for flashing and what is verified on a Pi. We do not keep QEMU
disks in the repo; they cannot show the player.

A small public cloud (not Kubernetes) on a Hostinger KVM 2
(2 vCPU / 8 GB / 100 GB NVMe) is [docs/runbooks/hostinger-kvm2.md](docs/runbooks/hostinger-kvm2.md).
OS build-container backups after a Docker purge:
[docs/runbooks/docker-and-os-images.md](docs/runbooks/docker-and-os-images.md).

### Boot flow (Pi)

1. The Pi firmware chainloads **U-Boot**, which paints the splash and loads the
   kernel from inside the read-only squashfs slot.
2. **nexiqd** starts: it joins Wi-Fi, or advertises Bluetooth setup (`NEXIQ-XXXX`).
   It raises its own Wi-Fi only if someone asks, or the board has no radio.
3. **nexiq-player** starts `flutter-pi` and reads its state from nexiqd.

The root filesystem is read-only. Only `/data` is writable, so pulling the power
cannot corrupt the device.

## Phone setup (Bluetooth)

A Pi 3 B+ has been set up this way, with the phone staying on its own Wi-Fi.

1. A screen that has never been set up advertises **`NEXIQ-XXXX`**. The TV
   shows "Bring your phone close". It does not open its own Wi-Fi.
2. The app lists screens close by. A screen shipped to the organization needs
   no code. Any other screen shows a 4-digit code on the TV, and the phone
   must show the same one (`protocol/ble-setup.md`).
3. The phone sends the venue's Wi-Fi and a claim intent. The screen joins,
   the cloud claims it, and the screen stops advertising setup.

**Set up another way** on the TV opens the screen's own WPA2 network
(`NEXIQ-XXXX`, passphrase and a 6-digit PIN). That is also the only path on a
board with no Bluetooth radio. A screen that is already online shows a pairing
code and a claim-link QR code instead.

Troubleshooting: [docs/runbooks/device-setup.md](docs/runbooks/device-setup.md).

## Security

- Each screen proves a P-256 key it generated itself; its id derives from
  that key ([ADR 0006](docs/adr/0006-device-identity.md),
  [ADR 0012](docs/adr/0012-device-protocol-v1.md)). No device secret travels
  in a URL, and none is ever shown to people.
- Pairing codes and claim links are issued by the cloud, short-lived and
  single-use. Units shipped to an organization can only be claimed by it.
- Bluetooth setup seals the venue's Wi-Fi password in the app's own channel
  ([ADR 0018](docs/adr/0018-ble-setup.md)). The setup API on the screen's own
  network exists only when that fallback is up, behind a PIN.

Please report vulnerabilities privately through GitHub security advisories,
not public issues.

Licence: [LICENSE](LICENSE) (all rights reserved). [AUTHORS.md](AUTHORS.md).
