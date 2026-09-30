# NEXIQ mobile — operator capabilities

Brother Expo app (`apps/mobile`). All calls go **Mobile → Cloud API → Brother database**. No Pi, nexiqd, TV protocol, or second API.

## Navigation

| Where | What |
|-------|------|
| **Fleet** tab | Screens (online/offline, delivery label, attention count) |
| **Setup** tab | Add screen (existing BLE / SoftAP flow) |
| **More** | Menus, Schedules (read-only), Media, Approvals, Reports, Organizations |
| **Menus** stack | List → menu detail → sections / publish / go live |

Layouts, playlists, and devicewire remain in the codebase for device setup and advanced Admin parity but are not promoted in More for day-to-day NEXIQ operators.

## Supported workflows

- **Auth**: Login, MFA when required, org pick/switch, session in Secure Store, logout, 401/403 surfaced from API.
- **Menus**: List, create (editor+), open, draft/published/unpublished state, **Publish** (publisher+).
- **Sections**: List, rename, add (editor+); reorder and product assignment → Admin for now.
- **Products (in menu)**: Sold out / available (editor+), offers; full create/edit/delete → Admin (API client ready).
- **Sold out**: Product `sold_out` via Cloud; published menus propagate per backend rules.
- **Go live**: Publisher assigns **published** menu to selected screens via NEXIQ layout + `device.layout_id` (Cloud only).
- **Schedules**: Read-only list (name, window, targets); create/edit dayparts → Admin Go Live.
- **Fleet**: Screen name, online/offline, playlist hint, **delivery** (offline / pending / applied / partial / failed).
- **Media**: Browse/upload via existing **Media** route (`content`).
- **Workspace**: Shown on Fleet/More via `me.workspaces`; org switch in More → Organizations.

## Permissions (RBAC)

Roles follow Cloud order: viewer &lt; editor &lt; publisher &lt; admin &lt; owner. UI hides actions where role is insufficient; **403** shows a clear message. API remains authoritative.

## Deferred on mobile

- Full product CRUD UI and image picker
- Section reorder and drag-and-drop
- Schedule create/edit/delete
- Daypart Go Live (layout schedules per window)
- Workspace-scoped fleet filter (API supports `workspace_id`; UI not wired)
- HQ-style attention/delivery drill-down pages

## Tests

Unit tests under `src/lib/__tests__/` cover delivery labels, menu publish state, RBAC helpers, and API conflict detection. Run:

```bash
cd apps/mobile
npm run typecheck
npm test
```

## Regenerating API types

When `protocol/cloud-openapi.yaml` changes:

```bash
cd apps/admin && npm run gen:api
```

Updates both Admin and Mobile `schema.gen.ts`.
