# Device enrollment

A screen's identity is the P-256 key nexiqd made on its first boot. The key lives in
`/data/nexiq/daemon/identity.key`, and the device id derives from it ([ADR 0006](../adr/0006-device-identity.md)).
Enrollment is the cloud's first record of that key.

## Modes

The gateway's `NEXIQ_DEVICE_ENROLL` sets the mode:

| Mode | A key the cloud has never seen | Use |
|---|---|---|
| `tofu` (default) | Recorded on first contact, then unclaimed until someone claims it by code, link or phone setup | Development, staging, and production until factory registration is in place |
| `allowlist` | Refused (close 4401) | Production once every unit is registered at the factory |

Shipped inventory is claimable only by the organization it was shipped to, in both modes. A retired
unit is refused (4403) in both modes.

## Registering units at the factory

1. On each unit, after first boot, read the key:
   ```bash
   nexiqd identity --json
   # {"device_id":"k5xq2m7a4bz3cdefgh2j","public_key":"MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…"}
   ```
2. Register it, by either route:
   - **Platform console:** Inventory → Register, with the public key field.
   - **API:** `POST /v1/inventory/devices` with `{"serial", "model", "public_key"}`.

   The inventory record's id is the device id. Registering the same key or serial twice is refused.
3. Optionally, ship it to an organization (Inventory → Assign). From then on, only that organization
   can claim it.

CSV import (`serial,model[,org_slug]`) registers units **without** keys. Those records can't match a
unit under `allowlist`, so register keys individually until import takes them.

## Switching production to `allowlist`

1. Check that every unit in the field is enrolled. A unit that has connected once has a key on its
   row, so this counts units that haven't:
   ```sql
   SET app.scope = 'platform';
   SELECT count(*) FROM devices WHERE public_key IS NULL AND status <> 'retired';
   ```
   The answer should be zero, or only units that haven't left the factory.
2. Set `NEXIQ_DEVICE_ENROLL=allowlist` for the gateway (the chart's environment values) and roll the
   gateway.
3. Watch `nexiq_gateway_connects_total{outcome}` for a rise in refusals.

## A screen is refused with 4401

The unit's journal shows `link: closed 4401` (`journalctl -u nexiqd`). The gateway logs `device refused`
with a reason.

| Cause | Check | Fix |
|---|---|---|
| Allow-list mode, unit not registered | Reason `this device is not enrolled`, and the device id (`nexiqd identity`) is not in Inventory | Register its key (above) |
| The key changed: `/data` was wiped or the card re-flashed | Inventory has the old id, but the unit now prints another | It is a new identity. Retire the old record, and register or claim the new one |
| A proxy rewrote `Host` | Reason `the device could not prove its identity`, for every unit behind that edge | The hello signature covers the host the device dialed; the edge must pass `Host` through unchanged |
