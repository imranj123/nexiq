# Docker and OS image backups

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

How to keep the bits that take hours to rebuild, and what is safe to delete.
Kubernetes production is later (`deploy/`); this is the Mac you build Pi images
on, and the small VPS in [hostinger-kvm2.md](hostinger-kvm2.md).

## What Docker holds

| Name | Role | Rebuild cost |
|------|------|----------------|
| `nexiq-os-build:bookworm` | Debian container `os/docker/Dockerfile` uses for Buildroot | Minutes (`os/docker/build.sh` builds it) |
| `nexiq-br-rpi3_64_prebuilt` (volume) | The Pi 3 Buildroot tree: toolchain, Flutter engine, last output | Hours |
| `nexiq-br-dl` (volume) | Shared source downloads | Tens of minutes of network |
| `nexiq-br-qemu_aarch64` (volume) | QEMU virt tree | Not used locally. Testing is on the Pi. Safe to delete |
| `postgres:16`, `rustfs/rustfs`, Mailpit, stripe-mock | `compose.yaml` | `docker compose pull` |
| `ghcr.io/cirruslabs/flutter:3.29.2` | Player tests and goldens (amd64) | `docker pull` |

The player on a screen is **not** a Docker image. It is compiled into the
appliance by Buildroot (`nexiq-player`). Patches to the player are
`os/docker/build.sh rpi3_64_prebuilt nexiq-player-dirclean nexiq-player all`.

## Backup (this Mac)

Flashable cards and RAUC bundles already live on the Desktop:

`~/Desktop/nexiq-images/`

After a Docker purge, save the OS build container (small) so the next
`build.sh` does not rebuild Debian packages:

```bash
os/docker/save-build-image.sh
# writes ~/Desktop/nexiq-images/docker/nexiq-os-build-bookworm.tar.gz
```

Restore:

```bash
docker load -i ~/Desktop/nexiq-images/docker/nexiq-os-build-bookworm.tar.gz
```

Named volumes cannot live in that tar. After a purge, the next
`os/docker/build.sh rpi3_64_prebuilt` clones Buildroot and compiles again.
Keep the `.raucb` files and a known-good `.img` on the Desktop so the Pi can
still update while that runs.

## Safe to delete

- **Local QEMU disks** (`os/qemu/out/`). Gitignores them. We do not keep them
  in the worktree: the player needs the Pi's GPU, which QEMU does not emulate.
  The scripts in `os/qemu/` stay for CI (`os-image.yml`).
- **`nexiq-br-qemu_aarch64`** if it reappears. Local testing is a Pi 3 B+ on
  the LAN (`os/README.md`, "A real screen on the LAN").
- Dangling images after `docker compose down`: `docker image prune`.
- Do not delete `nexiq-br-rpi3_64_prebuilt` or `nexiq-br-dl` unless you accept
  a full rebuild.

## After a Docker Desktop reset

1. `docker load` the build container if you saved it.
2. `task dev:deps` recreates Postgres, S3, Mailpit, stripe-mock.
3. Rebuild the Pi image when you next change the OS or player.
4. Player goldens: `docker pull ghcr.io/cirruslabs/flutter:3.29.2` (amd64).
