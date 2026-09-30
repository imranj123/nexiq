# Mobile — Playlists (view, create, edit, delete)

## Context

The cloud has the whole playlist API (`protocol/cloud-openapi.yaml`): list, create (a draft), get,
update the working copy (`PATCH`, If-Match), delete (If-Match), publish (publisher and up), and
approvals (`POST /v1/approvals`, `resource_type: playlist`) for editors who ask a publisher. The admin
web has the full editor (`apps/admin/src/features/org/playlists.tsx`). The mobile app only lists
playlists (to assign to a layout zone) and creates one from Content's picking mode.

**Goal:** the same playlist work on the phone.

**Decisions made with the owner (2026-09-29):**

- **Placement.** A "Playlists" card in More → Tools, beside Layouts, Content, Approvals and Reports.
- **Scope.** The full editor, as on the web: list (all, drafts, published), create, rename, delete;
  add media from the library; text slides; each item's duration; reorder; remove; publish, or ask to
  publish for editors.
- **Reorder.** Move up / Move down in an item's action sheet, not drag handles (the Compose and
  SwiftUI lists the kit uses have no drag support).

## Design

Two routes built only from the kit (`@/components/m3`), like `layouts/`, so each platform draws them
natively (Compose on Android, SwiftUI on iOS, RN on web) with no per-platform view files:

- `src/app/(app)/playlists/index.tsx`: the list. Filter chips (All, Drafts, Published); each row
  shows the name, item count, loop length and state (Draft, Published, Unpublished changes). A FAB
  "New playlist" asks for a name (`M3PromptDialog`), creates the draft and opens it.
- `src/app/(app)/playlists/[id].tsx`: the editor. Items in play order; tapping one opens its action
  sheet (`M3Picker`): Move up, Move down, Show for…, Edit title / subtitle (text slides), Remove.
  `M3FabMenu`: Add media (library picker), Add text slide, Save. Publish, or Ask to publish (with an
  optional note), and Rename and Delete (with confirmation) are rows below the items. Unsaved edits
  are kept in state; Save and Publish send them with the loaded version, and a 412 reloads with the
  message the layout editor uses.
- `src/lib/playlist.ts`: pure helpers with jest tests: move, loop length and its label, the state
  label, `publishable`, the role check (`atLeast`), and new items from media or a text slide (videos
  30 s, images and slides 10 s, as on the web).
- `src/lib/api`: `getPlaylist`, `updatePlaylist`, `deletePlaylist`, `publishPlaylist`,
  `askToPublish` (the approval), following the layout functions.

Roles, as the cloud enforces them: viewers see the list and the items read-only; editors change,
create and delete and ask to publish; publishers and up publish.

## Tasks (one commit each)

- [x] 1. API functions and `lib/playlist.ts`, with tests. (`536a845`)
- [x] 2. The list screen, the More → Tools card on all three platforms, and the stack entries. (`95e4d6e`)
- [x] 3. The editor: items, the action sheet, add media and text slides, durations, save, publish or
  ask to publish, rename, delete. (`0d40d6f`) Deviation: the Add FAB menu also holds Save while there are
  unsaved edits, beside a "Save changes" button, and leaving with unsaved edits asks first
  (`usePreventRemove`).
- [ ] 4. On an Android device: create, edit, reorder, save, publish and delete against the local
  cloud, as a publisher (`admin@acme.test`) and as an editor (`editor@acme.test`).

## Verification

`npx tsc --noEmit`, `npx eslint`, `npm test -- --ci`, `node scripts/check-palette-scope.mjs`, and a
device run (Android here; iOS has no build on this machine, which the report says).
