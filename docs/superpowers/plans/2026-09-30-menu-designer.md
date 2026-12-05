# Menu designer — Figma-style, drawn the way the TV draws it

## Context

The menu designer (`apps/admin/src/features/org/menu-design.tsx`, `menu-canvas.tsx`) let a person
place titles, offers, bars and products on a 16:9 board and design a product card from shapes,
words and pictures. It did not feel like a design tool, and what it drew was not what the TV drew:

- **Preview and TV disagreed.** The admin drew a title at `size * 0.4` px, a badge at `* 0.45` and a
  bar at `* 0.4`, ignored a card part's size, and drew a products layer as a card grid. The player
  (`player/lib/widgets/menu_board.dart`) draws at `scale = (h / 900).clamp(0.55, 1.6)`: a title is
  `size * scale` shrunk to fit, a badge `* 0.7`, a bar `* 0.55` with ink by luminance, a products
  layer as rows (photo, name and price at `size * 0.42`), a card part's words at
  `min(size * scale, innerW / len * 1.5, innerH * 0.7).clamp(8, 32)`, and a rounded shape at
  `18 * scale`. With no background chosen the admin drew the list preset's dark board for every
  preset.
- **Editing was basic.** One resize corner, one selection, no undo, copy, delete key, snapping or
  pan; wheel-only zoom; layers grouped by kind rather than stacking order; the drag code written
  twice.

**Decided with the owner (2026-09-30):** two phases. Phase 1 is the editor and an exact preview,
admin only, no schema change. Phase 2 adds new properties end to end.

## Phase 1 — tasks

- [x] **Metrics.** Done (3ba8cb6; the renderers landed with the shell in 106732c). `designer/board-metrics.ts` copies the player's sizes; the renderers in
  `menu-canvas.tsx` draw a 1920×1080 board with them (products as the player's rows, `product`
  as the player's card, card parts with the player's fit). `CardLook` carries the rest of the
  player's `MenuLook` (sizes, weight, gap, what shows). Tests pin the numbers.
- [x] **Viewport.** Done (8b243ef). `designer/use-viewport.ts`: the board at 1920×1080, scaled to fit; Cmd/Ctrl+wheel
  or pinch zooms to the cursor, the wheel pans, Space+drag and middle-drag pan; Shift+1 fits,
  Shift+0 is 100%; a zoom menu.
- [x] **History.** Done (dd1c902). `designer/history.ts` and `use-history.ts`: undo and redo, a drag is one step,
  100 steps.
- [x] **Editor.** Done (1fbaad3). `designer/snap.ts` and `use-board-editor.ts`: click, Shift-click and marquee
  selection; group move; 8 handles (Shift keeps the ratio, Alt from the centre); snapping to the
  board and other layers (Cmd/Ctrl off); shortcuts (arrows, Delete, Cmd+C/V/D/A, Cmd+Z,
  Cmd+[ ], Cmd+Shift+[ ], Esc, Enter). One hook for the board and the card.
- [x] **Overlay.** Done (dd8580b). `designer/selection-overlay.tsx`: hover outline, selection box and handles, snap
  guides and gaps, the size label, the marquee, in the theme's primary.
- [x] **Shell.** Done (106732c). `designer/toolbar.tsx`, `layers-panel.tsx` (stacking order, cards open to their
  parts, an Assets tab), `properties-panel.tsx` (position and size in px, align and distribute,
  fill, text, products, card look, motion) with `number-field.tsx` (drag the label). `menu-design.tsx`
  puts them together; its props are unchanged.
- [x] **Card mode.** Done (106732c). Double-click or Enter opens a product's card, with a breadcrumb; Esc goes
  back. Double-click a shape to edit its points.
- [ ] **Tests.** Admin done (7d292c8, and each task's own tests); checked in the browser. The player golden (`player/test/menu_board_design_test.dart`) is written but not committed: see Deviations. Vitest for the metrics, snapping, history, operations and the workspace; a player
  golden for a sample board; a look in the browser.
- [ ] **Checks.** Admin all pass (tsc, eslint with no errors, 150 vitest tests, prettier on the
  designer; `content.tsx` was already unformatted at HEAD and is left alone). Player not run: see Deviations. Admin `tsc -b`, `eslint`, `vitest run`, `prettier --check`; player `flutter analyze`
  and `flutter test` in Docker.

## Phase 2 — outline (its own plan)

- Additive fields on `MenuElement` and `CardPart`: `name`, `hidden`, `locked`, `rotation`,
  `opacity`, `radius`, `stroke`, `stroke_width`, text `weight` and `align`; board kinds `shape`,
  `image`, `line`.
- Cloud: `cleanStyle` / `cleanParts` (`cloud/internal/api/content_menus.go`) and the manifest's
  media walk, with tests; regenerate `protocol/cloud-openapi.yaml` and `npm run gen:api`.
- Player: `menu_board.dart` draws them, by the Pi 3 rules (colour alpha, not `Opacity`; animations
  on their own `RepaintBoundary`).
- Admin: rename, hide and lock layers; rotate handles; radius, stroke and opacity.

## Deviations

- **Commit order.** The renderers in `menu-canvas.tsx` and the new shell replace each other's
  props, so they landed as one commit (106732c) rather than Metrics, Shell and Card mode apart.
  The pure modules (metrics, viewport, history, editor, overlay) landed first, each on its own.
- **Helpers moved out of components.** Board data (`sectionsOf`, `findProduct`, `pageOf`,
  `withCard`, `partLine`) is in `designer/board-data.ts` and layer names in `designer/names.ts`,
  so the component files only export components (fast refresh).
- **A products layer is the player's rows.** It no longer offers columns or a board-card choice:
  the TV draws rows. Its Look keeps Picture (with cutout), Price, Name and Card for the card
  template it opens into.
- **Viewport state.** The fitted view is worked out while drawing from the well's size (a
  `ResizeObserver`); state only holds a view someone zoomed or panned. The React Compiler lint
  rules out setting state in an effect and the memoised callbacks the first version used.
- **New shapes use the accent.** A shape starts in the look's accent rather than white, so the
  words drawn on it, in the ink colour, show.
- **The browser check used a local harness.** Signing in to the local console with the seeded
  accounts was blocked, so the designer was checked on a temporary page on the Vite dev server with
  sample data (select, drag with snapping, undo, open a card, add parts, Esc back), then removed.
- **Player golden and checks not run.** The disk is full (about 1 GB free) and Docker's image store
  returns I/O errors, so the Flutter image can't be pulled and there's no local Flutter. When
  Docker is back: `docker run --rm -v "$PWD":/p -w /p ghcr.io/cirruslabs/flutter:3.29.2 bash -c
  "flutter pub get && dart format test/menu_board_design_test.dart && flutter test --update-goldens
  test/menu_board_design_test.dart && flutter analyze && flutter test"` in `player/`, then commit
  the test and `test/goldens/menu_board_design.png`.
