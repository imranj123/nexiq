# NEXIQ Mobile

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Production operator app for the NEXIQ screen fleet (Expo SDK 58 preview).

## Stack

- Expo Router with auth-gated tabs (`Fleet`, `Setup`, `More`)
- `expo-secure-store` for persisted session tokens
- `expo-glass-effect` / `GlassContainer` for iOS glass surfaces
- Cloud API, and screen setup over Bluetooth (the screen's own Wi-Fi, `192.168.4.1:8080`, is the fallback)

## Cloud API client

`src/lib/api/index.ts` calls the cloud through types generated from
`protocol/cloud-openapi.yaml` (`src/lib/api/schema.gen.ts`). The generator runs
from the admin app — `npm run gen:api` in `apps/admin` writes both apps' types.
The build config's `extra.cloudApiUrl` chooses the cloud: its API host
(`api.<domain>`), or a development machine's address, which the cloud also
treats as its API host.

Signing in gives an account token (with a second-factor step when the account
needs one). The phone then picks an organization — straight away when there is
only one — and swaps that token for one bound to the organization, which every
other call uses. More → Organizations switches; each swap revokes the token it
replaces, and only the current one is kept (in the secure store).

## Routes

| Route | Purpose |
|-------|---------|
| `/(auth)/login` | Cloud sign-in |
| `/(auth)/second-factor` | Authenticator code, recovery code, or setting one up |
| `/(auth)/organization` | Pick the organization after signing in |
| `/(app)/organization` | Switch organizations (from More) |
| `/(app)` | Fleet list (online/offline filters) |
| `/(app)/device/[id]` | Device detail, playlist, reboot, rename |
| `/(app)/setup` | Add a screen: Bluetooth by default, the screen's Wi-Fi if that is refused |
| `/(app)/more` | Account, org, cloud URL, sign out |
| `/(app)/menus` | Menu list, sold-out, publish, go live |
| `/(app)/menus/sections` | Section names (editor+) |
| `/(app)/menus/go-live` | Assign menu to screens (publisher+) |
| `/(app)/schedules` | Read-only schedule list |

Operator scope and deferred work: [docs/OPERATOR.md](./docs/OPERATOR.md).

## Run on a USB Android device

```bash
cd apps/mobile
npm install
adb devices
adb reverse tcp:8787 tcp:8787
adb reverse tcp:8081 tcp:8081
npx expo run:android -d Pixel_6_Pro
```

Demo cloud login (from the repo root: `task dev:deps && task dev:seed && task dev:cloud`):
`owner@acme.test` / `nexiq-demo-password`, with the authenticator secret
`JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP` (owners always need a second factor). The
same password signs in `admin@`, `publisher@`, `editor@` and `viewer@acme.test`,
which need none.

Cloud URL is set in `app.json` → `extra.cloudApiUrl` (`http://127.0.0.1:8787` via `adb reverse`).
