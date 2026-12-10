# Hostinger KVM 2 VPS — 2 vCPU / 8 GB RAM / 100 GB NVMe

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

A single Ubuntu VM that runs the **NEXIQ cloud** (API, device gateway, worker),
Postgres and object storage, so a Pi on the internet can talk to it. It is
**not** the Kubernetes production path. That lives in `deploy/` and is done
later, as that folder says.

## What this box can hold

| Fits | Does not fit |
|------|----------------|
| Postgres 16, RustFS (S3), `nexiq-cloud all`, Caddy, one media-worker job at a time | Buildroot / Pi OS images (need tens of GB and hours) |
| A handful of real screens and the admin consoles | A kind cluster, the Helm chart, Prometheus/Loki/Tempo |
| Nightly `pg_dump` + bucket copy on the remaining disk | 20k device sockets or the load tests in `deploy/load/` |

Memory budget on 8 GB: OS ~1 GB, Postgres ~1 GB, RustFS ~0.5 GB, cloud ~1 GB,
Caddy small, media-worker 1–2 GB while ffmpeg runs. Leave ~2 GB free. Add 2 GB
of swap so a transcode does not OOM the API.

Disk budget on 100 GB NVMe: OS and images ~10 GB, Postgres ~10 GB growing,
object storage (media + OTA bundles) the rest. Watch the bucket; a 1080p
library fills this faster than the database.

## What you need before the box

1. A Hostinger KVM 2 (2 vCPU / 8 GB / 100 GB) running **Ubuntu 24.04 LTS**.
2. A domain you control, for example `nexiq.example.com`. You will point:
   - `A` `@` and `admin`, `app`, `api`, `devices`, `s3` → the VPS IPv4
   - `CNAME` `*` → `@` (organization consoles: `acme.nexiq.example.com`)
3. An SSH key. Disable password login once the key works.
4. Secrets generated on your laptop (do not reuse development values):

```bash
openssl rand -base64 32    # NEXIQ_DATA_KEY
openssl rand -hex 16       # DB password
openssl rand -hex 16       # S3 secret
```

## Install

SSH in as root (or a sudo user).

```bash
apt-get update && apt-get install -y ca-certificates curl ufw fail2ban
# Docker: https://docs.docker.com/engine/install/ubuntu/
curl -fsSL https://get.docker.com | sh
usermod -aG docker "$USER"   # then log in again

fallocate -l 2G /swapfile
chmod 600 /swapfile
mkswap /swapfile && swapon /swapfile
echo '/swapfile none swap sw 0 0' >> /etc/fstab

ufw default deny incoming
ufw default allow outgoing
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw enable
```

Do **not** publish Postgres (5432) or the admin port (9090) to the internet.
Caddy terminates TLS and proxies 443 only.

## Layout on the VPS

```text
/srv/nexiq/
  compose.yaml          # postgres + rustfs only (copy from the repo, bind 127.0.0.1)
  .env                  # secrets, mode 600
  Caddyfile
  data/postgres         # compose volume, or a bind
  data/s3
  bin/nexiq-cloud       # from `go build` on a machine with Go 1.26, scp'd here
  bin/nexiqctl
  web/                  # `apps/admin` `npm run build` output, if you serve it
                        # from the cloud image instead, skip this
```

The repo's `compose.yaml` binds to `127.0.0.1` on purpose (laptop development).
On the VPS keep it that way: Caddy talks to `127.0.0.1:8787` and
`127.0.0.1:9000`. Do not change `compose.yaml` in git for this host; copy it
and, if you must, a private override next to it.

Bring dependencies up:

```bash
cd /srv/nexiq
docker compose up -d postgres s3
```

Mail: until you have real SMTP, skip Mailpit on a public host (it would accept
mail from anyone if published). Set `NEXIQ_SMTP_URL` to your provider
(`smtp://user:pass@smtp.hostinger.com:465?tls=tls` or similar) and
`NEXIQ_MAIL_FROM`.

## Cloud process

Build on a machine with Go 1.26 (the Mac is fine), copy the binary:

```bash
# on the Mac, from the repo
cd cloud && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o nexiq-cloud ./cmd/nexiq-cloud
scp nexiq-cloud root@VPS:/srv/nexiq/bin/
```

`/srv/nexiq/.env` (mode 600), with your domain in place of `nexiq.example.com`:

```bash
NEXIQ_ENV=production
NEXIQ_BASE_DOMAIN=nexiq.example.com
NEXIQ_PUBLIC_SCHEME=https
NEXIQ_DATABASE_URL=postgres://nexiq:DBPASS@127.0.0.1:5433/nexiq?sslmode=disable
NEXIQ_DATA_KEY=...
NEXIQ_SMTP_URL=smtp://...
NEXIQ_MAIL_FROM='NEXIQ <no-reply@nexiq.example.com>'
NEXIQ_S3_ENDPOINT=http://127.0.0.1:9000
NEXIQ_S3_PUBLIC_ENDPOINT=https://s3.nexiq.example.com
NEXIQ_S3_ACCESS_KEY=nexiq
NEXIQ_S3_SECRET_KEY=...
NEXIQ_S3_BUCKET=nexiq
NEXIQ_HTTP_ADDR=127.0.0.1:8787
NEXIQ_ADMIN_ADDR=127.0.0.1:9090
NEXIQ_DEVICE_ENROLL=tofu
NEXIQ_TRUSTED_PROXIES=127.0.0.1/32
```

Migrate once, then run `all` under systemd:

```bash
/srv/nexiq/bin/nexiq-cloud migrate
/srv/nexiq/bin/nexiq-cloud all
```

A unit file (`/etc/systemd/system/nexiq-cloud.service`):

```ini
[Unit]
Description=NEXIQ cloud
After=docker.service
Requires=docker.service

[Service]
WorkingDirectory=/srv/nexiq
EnvironmentFile=/srv/nexiq/.env
ExecStart=/srv/nexiq/bin/nexiq-cloud all
Restart=on-failure
RestartSec=5
# 8 GB box: leave headroom for ffmpeg
MemoryMax=2G

[Install]
WantedBy=multi-user.target
```

Seed the first platform admin on the VPS (`nexiqctl create-platform-admin`).
Do not use the laptop demo password.

Media conversion needs ffmpeg on the same box (or a second small process
running `nexiq-cloud`'s media-worker command if you split it later). Install
`ffmpeg` from Ubuntu, then run the media-worker the same way as `all`, with
the same `.env`. One 1080p transcode at a time is the limit of 2 vCPU.

## TLS (Caddy)

```caddy
{
  email you@example.com
}

nexiq.example.com, app.nexiq.example.com, admin.nexiq.example.com,
api.nexiq.example.com, *.nexiq.example.com {
  reverse_proxy 127.0.0.1:8787
}

s3.nexiq.example.com {
  reverse_proxy 127.0.0.1:9000
}
```

Caddy obtains certificates (HTTP-01 for the names you listed; a wildcard needs
DNS-01 — Hostinger's DNS API, or list each org host until you have that).

The device URL a Pi uses is `wss://devices.nexiq.example.com/v1/connect`.
Build the appliance with `NEXIQ_CHANNEL=stable` (or `beta`) once that host
is live. A `local` image is for a cloud on the LAN only
(`NEXIQ_LOCAL_CLOUD_URL=ws://192.168.x.x:8787/v1/connect`) and must not point
at this VPS.

## Screens

1. Open `https://app.nexiq.example.com`, create the organization, claim
   screens from the phone.
2. Media public URLs must be `https://s3.nexiq.example.com/...` so the Pi can
   fetch them (that is `NEXIQ_S3_PUBLIC_ENDPOINT`).
3. OS updates: copy a `.raucb` from `~/Desktop/nexiq-images/ota/` and
   `nexiqctl os-release import` as in [ota.md](ota.md). This VPS does not
   *build* those bundles.

## Backup

Daily, on the VPS:

```bash
pg_dump "$NEXIQ_DATABASE_URL" | gzip > /var/backups/nexiq/$(date +%F).sql.gz
# copy /srv/nexiq/data/s3 off-box (rclone, Hostinger backup, another disk)
```

Keep `NEXIQ_DATA_KEY` off the VPS as well: without it, MFA secrets in a dump
are sealed shut. Restore is the reverse: empty DB, `migrate`, `psql` the dump,
copy the bucket, restart.

## Hardening checklist

- SSH keys only; `PermitRootLogin prohibit-password`
- UFW: 22, 80, 443
- Unattended upgrades for Ubuntu
- Rotate the data key and DB password when anyone who had shell access leaves
- Do not run `NEXIQ_AUTO_MIGRATE` in production; `migrate` is a separate step
- When `deploy/` is ready, this VPS is a stepping stone: move DNS, not a
  rebuild of the app image. Until then, treat the Hostinger IP as the only
  public origin.

## Related

- Cloud flags: [cloud/README.md](../../cloud/README.md)
- Pi on a LAN cloud: [the root README](../../README.md)
- OS updates: [ota.md](ota.md)
- Docker on the Mac: [docker-and-os-images.md](docker-and-os-images.md)
