# NEXIQ admin web — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The web consoles (organization, platform) on Vite, React, shadcn/ui and Tailwind v4.

## Checks

`npx tsc -b`, `npx eslint`, `npx vitest run`, `npx prettier --check` (this app, unlike the mobile
app, is Prettier-formatted).

## Rules

- **Strict CSP.** Inline styles only with the page's nonce, and no inline scripts.
- **The API client is generated.** After a cloud API change, run `npm run gen:api` here: it writes
  both this app's client and the mobile app's (`apps/mobile/src/lib/api/schema.gen.ts`). Commit both
  with the spec (`protocol/cloud-openapi.yaml`).
- **Read what screens report the way they send it.** Telemetry is nexiqd's status and metrics
  (`metrics.uptime_s`, `status.storage.free_mb`, `status.net.signal`), with the simulator's flat keys
  as a fallback (`screen-detail.tsx`'s `health()`). The mobile app reads it the same way
  (`deviceHealth`).
- **Edits go against the version they started from** (If-Match); a 412 reloads and says someone
  else changed it.
- Errors show as toasts; the sidebar and scrollbars follow the shadcn look already in place.
