# Menu designer — Phase 2: layer chrome, end to end

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Phase 1 made the admin draw the board the way the TV does. This phase adds properties
the TV can actually paint, without breaking boards that omit them.

> **For agentic workers:** implement task-by-task with TDD. One Conventional Commit per
> task. Do not edit `deploy/`. Phase 1's player golden stays uncommitted until Flutter
> Docker is back.

**Goal:** A designer can rename, hide, lock, rotate, and stroke layers; put a shape,
picture or line on the board; and the cloud, player and admin all agree.

**Architecture:** Additive JSON on `MenuElement` and `CardPart`. Old screens ignore
unknown keys and keep drawing. New screens skip `hidden`, bake colour alpha (not a
full-page `Opacity`), and rotate with a static `Transform`. The OS player ships later
by RAUC; the admin preview must match.

## Fields (omit empty; old boards stay valid)

On **both** a board piece and a card part:

| JSON | Type | Default when omitted |
|---|---|---|
| `name` | string, max 40 | derived in the layers list |
| `hidden` | bool | false (draw it) |
| `locked` | bool | false (the designer may move it; the player ignores this) |
| `rotation` | int −180…180 | 0 (upright) |
| `opacity` | int 0…100 | 0 means fully opaque when drawing |
| `radius` | int 0…200 | 0 (sharp), pixels at scale 1, × scale on the TV |
| `stroke` | `#RRGGBB` or `#RRGGBBAA` | none |
| `stroke_width` | int 0…40 | 0, pixels at scale 1 |
| `weight` | `regular` \| `medium` \| `bold` | the look's weight |

On a **board piece** only:

- `kind` also `shape`, `image`, `line`
- `shape`: `rect` \| `round` \| `circle` (shape and image)
- `media_id`, `fit` (`cover` \| `contain`) for `image`
- `align`: `start` \| `center` for words

A **line** uses the box as its hit area. The stroke is `stroke_width` thick along the
box's horizontal centre; `rotation` tips it.

## Tasks

- [x] **1. Cloud types and `cleanStyle`.** `cloud/internal/api/types.go`,
  `content_menus.go`, `content_menus_test.go`. Accept the fields; reject ranges and
  unknown kinds. Keep `logo` rejected.
- [x] **2. OpenAPI and clients.** `go test ./internal/api -run TestCommittedSpecMatchesTheCode -update`
  in `cloud/`; `npm run gen:api` in `apps/admin`. Commit the spec and both generated
  clients.
- [x] **3. Manifest.** `cloud/internal/manifest/manifest.go`: a board `image`'s
  `media_id` is a named asset, same as a card part. Test in `menu_test.go`.
- [x] **4. Player.** `player/lib/widgets/menu_board.dart` and
  `player/lib/models/program.dart`: skip hidden; rotate; bake opacity into colour /
  `ColorFiltered` (not a page `Opacity`); stroke and radius; draw shape / image / line;
  resolve a board `media_id` like a card part. Widget tests without goldens until Docker
  is back.
- [x] **5. Admin types and parse/save.** `menu-canvas.tsx`, `menus.tsx` `boardElements` /
  `stylePayload` / `newPiece`, `menu-design.tsx` `newElement` / `newPart`.
- [x] **6. Admin editor.** Lock skips move/resize/delete; hide still selectable from the
  layers list; rotate handle; shortcuts (Shift+H hide, Shift+L lock).
- [x] **7. Admin chrome UI.** Layers: rename, eye, lock. Properties: opacity, rotation,
  radius, stroke, weight, align. Toolbar: shape, image, line.
- [x] **8. Admin canvas.** Preview matches the player for the new kinds and chrome.
- [x] **9. Checks.** Admin `tsc`, `eslint`, `vitest`, `prettier` on files touched.
  Cloud `go test ./internal/api ./internal/manifest`. Player `flutter test` if Docker
  is back.

## Pi 3

- Colour alpha and `ColorFiltered` on the piece, never a full-screen `Opacity`.
- A running entrance stays on its own `RepaintBoundary` (already `_Enter`).
- Rotation is static.

## Out of scope

- Schema migrations (style is JSON).
- Changing `deploy/`.
- Phase 1 player goldens (`menu_board_design.png`).
