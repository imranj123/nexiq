# OS updates

How screens get new OS versions (ADR 0015): releases uploaded by staff, rollouts that stage them
across a board family and halt themselves on failures, organizations choosing their channel and
install window, and sideloading from the phone for screens that can't reach the cloud.

## Publishing a release

1. Build and sign the bundle on the runner (`os/`, signed under the OTA PKI, ADR 0009). Its
   `compatible` is the board family's, e.g. `nexiq-signage-rpi4_64`, and its version must be newer
   than the fleet's (RAUC refuses anything below `min-bundle-version`).
2. In the platform console, **Releases → Upload**: choose the file, version, board family and channel
   (`dev`, `beta`, `stable`). The upload goes straight to the bucket in parts. Or, from somewhere with
   the cloud's database and bucket credentials:

   ```bash
   nexiqctl os-release import -file nexiq-2026.10.0.raucb -version 2026.10.0 \
     -compatible nexiq-signage-rpi4_64 -channel beta -notes "Faster boot"
   ```

3. The worker reads the bundle back for its checksum and size (`ota_verify_release`, up to 30 min
   for a large bundle). `nexiqctl os-release import` does that check itself and marks the release
   **ready**. A **failed** release shows why, for example a size that doesn't match what was
   declared. Upload it again under the same version after yanking the failed one.

The version is unique per board family: the same `0.0.13` cannot be imported twice, on another
channel. A screen is offered a release only when its organization's channel follows that release
(`stable` organizations are not offered `dev`). The demo org follows `stable`.

### On a Pi already running

A Pi 3 B+ on the local channel has installed cloud updates this way (0.0.6 through 0.0.12 on the
card). A later image is an incremental rebuild of the packages that changed, not a new Buildroot
tree (`os/README.md`, "An update for a Pi already on the bench").

- Stamp a version newer than `min-bundle-version` on the card. RAUC refuses an older bundle.
- Build with the same `NEXIQ_CHANNEL=local` and `NEXIQ_LOCAL_CLOUD_URL` the card already uses.
- `NEXIQ_S3_PUBLIC_ENDPOINT` must be the computer's LAN address (`http://192.168.1.12:9000`), and
  that port must answer on the LAN. A link to `localhost` is the Pi itself, and the download fails.
- The cloud's worker offers the rollout about once a minute, and only to a screen that is online.
  If Postgres was down, restart the cloud: a worker that lost the database stops offering.
- A bench with one screen uses a rollout at 100% so that screen is in the cohort. The default
  first stage is 1%.

## Rolling it out

**Rollouts → New rollout**: pick the release. The defaults are:

- stages 1, 10, 50, 100 %, each soaking for 24 h;
- halt when over 5% of finished attempts failed or over 2% rolled back, once 5 have finished.

Mandatory rollouts also reach organizations that turned automatic updates off. Keep them for
security fixes.

Release on `dev` first: those are NEXIQ's own screens, the bench and the demo fleet. Then `beta`, then
`stable`. Each channel has its own rollout. A beta screen also takes stable releases.

While it runs, the rollout's page shows the stage, how many screens were offered it, the phases they
are in, and the failure and rollback rates. **Pause** stops new offers; screens that already have
theirs carry on. **Resume** continues from the same stage and the same screens. **Halt** or **Cancel**
also withdraws the offers still open.

## A rollout halted

The engine halts a rollout by itself when the failure or rollback rate goes over its limit. The reason
is on the rollout ("rollback rate 40.0% is over 2.0%").

1. Look at the attempts that failed: the rollout's page, or each screen's **Software** history in its
   organization. In SQL:

   ```sql
   SET app.scope = 'platform';
   SELECT a.device_id, a.phase, a.error_code, a.from_version, a.updated_at
   FROM ota_attempts a WHERE a.rollout_id = 'ro_…' AND a.phase IN ('failed', 'rolled_back')
   ORDER BY a.updated_at;
   ```

2. Read the error codes:

   | Code | Meaning |
   |---|---|
   | `checksum_mismatch` | The download didn't match the release twice. Check the bucket object against the release's sha256 |
   | `download_failed` | The bucket couldn't be reached, or the link expired mid-download. Usually network; many at once means the bucket or its CDN |
   | `no_space` | The data partition is too full for the bundle. Check the screens' storage in telemetry |
   | `install_failed` | RAUC refused it: signature, `compatible` or anti-rollback. The screen's journal (`journalctl -u nexiq-install`) says which |
   | `new_slot_not_booted` | The screen restarted, but the new slot never passed the health gate within 30 min |
   | `timeout` | The screen went quiet for 2 h while installing, restarting or confirming. Suspect a unit that doesn't boot. Get someone to look at it |
   | *(rolled back)* | The new slot booted but failed the health gate, so the old slot came back. The release doesn't work on these units |

3. A halted rollout doesn't resume. Fix the release, publish it as a **new version**, and roll that
   out. When the release itself is bad, **yank** it: this cancels its rollouts and stops "Update now"
   and sideloads from offering it.

## A screen isn't updating

Its organization's screen page (**Software**) shows the version it runs, whether a newer one exists,
and any update in progress. In order:

- **"doesn't update itself"**: it hasn't declared `compatible` and the `ota` capability. It runs an
  OS from before P10, or a development build without `NEXIQ_FAKE_OTA`.
- **Not in the stage yet.** A staged rollout reaches each screen in its turn. "Update now"
  (publishers) skips the queue.
- **Automatic updates off** in the organization's Settings → Updates: only "Update now" and mandatory
  rollouts reach it.
- **Waiting for its window** (`deferred`): it installs at the start of the organization's window, in
  the screen's time zone. A window like 23:00–05:00 runs past midnight. An optional update the person
  at the TV put off with "Later" waits 24 h.
- **Offline.** Offers go to connected screens only. For a screen that can't reach the cloud, use the
  phone (below).

## Updating from the phone

For a screen that can't reach the cloud (a closed network, the wrong Wi-Fi password):

1. On the phone, while online: open the screen, **Software → Update from this phone**. The app
   downloads the bundle (publishers and up).
2. At the screen: open its settings and choose **Set Up Wi-Fi Again**. It shows its network
   (`NEXIQ-XXXX`), a password and a PIN.
3. In the app, enter them and **Send update**. The phone joins the screen's network and checks it's the
   same screen. It then sends the bundle in 4 MiB chunks. If the connection drops, it carries on from
   what the screen says it has.
4. The screen checks the whole file, installs it and restarts. It goes through the health gate like
   any update; if the new version doesn't start properly, it comes back on the old one.

The screen accepts only bundles NEXIQ signed. The phone can't install anything else.

## On a screen

```bash
cat /data/nexiq/daemon/ota/job.json             # the update in progress, and its phase
ls -l /data/nexiq/daemon/ota/                   # downloaded bundles (<sha256>.raucb)
cat /run/nexiq/install-status.json              # the last install's result from root
journalctl -u nexiq-install -u nexiqd --since -2h
rauc status                                     # slots, which is booted, which is good
```

`nexiqd` removes a job's bundle once it is installed, failed or withdrawn. It checks for space before it
downloads or accepts a sideload, and fails with `no_space` instead of filling the data partition.
