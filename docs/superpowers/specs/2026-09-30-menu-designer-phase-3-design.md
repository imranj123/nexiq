# Menu designer — Phase 3: layer paint and player goldens

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Date: 2026-09-30
Status: Approved

Phase 1 made the admin draw the board the way the TV does. Phase 2 added layer
chrome (name, hide, lock, rotate, opacity, radius, stroke, shape / image / line)
end to end. This phase adds **paint the TV can actually draw** — a drop shadow
and a two-stop linear gradient — and **commits the player goldens** that Phase 1
left uncommitted.

## Goal

A designer can put a shadow and a linear gradient on a board piece or a card
part. The cloud accepts the fields, the player paints them, the admin preview
matches, and Flutter goldens lock a sample board (the Phase 1 leftover plus one
board that uses chrome + shadow + gradient).

## Decisions

- **One phase, two deliverables.** Paint and goldens land together so new paint
  is golden-locked, and the Phase 1 leftover (`player/test/menu_board_design_test.dart`)
  is no longer sitting uncommitted.
- **Glow is a shadow with offset 0**, not a second effect. No `ImageFilter`,
  no backdrop blur, no extra glow field.
- **Shadow blur is capped at 24** (pixels at scale 1, × scale on the TV). That
  is Skia's `BoxShadow`, static, on the piece's own decoration — not a page
  filter.
- **Gradient is two-stop linear only.** `color` stays the start (and the solid
  fill when there is no `fill_to`). `fill_to` is the end colour. `fill_angle`
  is degrees 0…360 in the mathematical sense: **0 = left → right, 90 = top →
  bottom**. CSS `linear-gradient` measures 0deg as to-top, so the admin uses
  `fill_angle + 90`. Flutter maps 0 to `Alignment.centerLeft` → `centerRight`.
  No radial, no extra stops.
- **Shadow is one optional object**, omitted when unused:
  `{ x, y, blur, color }`. Not four sibling keys. A nested object is what we
  approved; Phase 2's scalars stay flat.
- **Same fields on board pieces and card parts.** A products layer's shadow and
  gradient wrap the whole list widget, not each row.
- **Text, badges and bars** may use the gradient as their fill and a shadow on
  the layer box. Words themselves are not stroked with a gradient shader beyond
  the fill already used for that kind.
- **Old boards stay valid.** Omit empty; a missing key is no shadow and a solid
  `color` (or the look's default).
- **Do not reuse `CardPart.angle` / `end`.** Those already mean a fade-to-clear
  on a card shape. The two-stop fill is new keys `fill_to` and `fill_angle` on
  both the board piece and the card part.

## Fields (omit empty)

On **both** a `MenuElement` and a `CardPart`, additive to Phase 2:

| JSON | Type | Default when omitted |
|---|---|---|
| `fill_to` | `#RRGGBB` or `#RRGGBBAA` | none (solid `color`) |
| `fill_angle` | int 0…360 | 0 (left → right) when `fill_to` is set |
| `shadow` | object | none (no shadow) |
| `shadow.x` | int −80…80 | 0 |
| `shadow.y` | int −80…80 | 0 |
| `shadow.blur` | int 0…24 | 0 |
| `shadow.color` | `#RRGGBB` or `#RRGGBBAA` | required if `shadow` is present |

A shadow is painted only when `shadow` is present with a valid `color` **and**
at least one of `x`, `y`, `blur` is non-zero. Colour with all zeros is dropped
on clean (a glow needs a blur). `fill_angle` without `fill_to` is dropped.
Unknown `shadow` keys are ignored. The cloud **rejects** out-of-range numbers
and junk hex (same as Phase 2 chrome); the admin number fields clamp to the
table's min/max.

## Architecture

```
protocol/cloud-openapi.yaml     Huma types on MenuElement / CardPart
cloud/internal/api/types.go     fields + cleanStyle / cleanParts
cloud/internal/api/content_menus.go
player/lib/widgets/menu_board.dart   BoxDecoration: gradient + boxShadow
apps/admin/.../designer/chrome.ts    CSS linear-gradient + box-shadow
apps/admin menu-canvas / properties  preview + fields
player/test/menu_board_design_test.dart   Phase 1 leftover + effects board
```

`cleanStyle` rejects out-of-range numbers and junk hex, same as Phase 2 chrome.
Manifest does not change: no new media ids.

### Player (Pi 3)

- Gradient and shadow live on the piece's `BoxDecoration` (or the wrapper
  already used for radius / stroke). Static. No `ImageFilter.blur`, no page
  `Opacity`, no animated shadow.
- Scale: `shadow.x` / `y` / `blur` are pixels at scale 1, multiplied by
  `scale = (h/900).clamp(0.55, 1.6)`, matching radius and `stroke_width`.
- Hidden layers still skip draw. Rotation still wraps the decorated child.
- Opacity still uses colour alpha / `ColorFiltered` on the piece, not a page
  fade. A shadow is inside that filter so it fades with the layer.

### Admin

- Properties: fill-to colour (reset clears the gradient), angle, shadow offset
  X/Y, blur, shadow colour (reset clears the shadow).
- Canvas: `linear-gradient((fill_angle + 90)deg, color, fill_to)` and
  `box-shadow: x y blur color` on the same wrapper as radius/stroke, so the
  preview matches the TV.
- Number fields drag-the-label, already in `number-field.tsx`.

## Goldens and tests

When Docker can pull `ghcr.io/cirruslabs/flutter:3.29.2` (disk was recovered
after Phase 1; retry this phase):

```
cd player
docker run --rm -v "$PWD":/p -w /p ghcr.io/cirruslabs/flutter:3.29.2 bash -c \
  "flutter pub get && dart format . && flutter test --update-goldens \
   test/menu_board_design_test.dart && flutter analyze && flutter test"
```

- Commit `menu_board_design_test.dart` and `test/goldens/menu_board_design.png`
  (Phase 1 leftover board).
- Add a second golden (same file or a sibling test) whose board uses Phase 2
  chrome plus a gradient fill and a drop shadow. Commit its png.

If Docker still cannot pull, the paint work still lands; the plan records the
same deviation as Phase 1 and does not pretend goldens passed.

Admin: vitest on `chrome.ts` (CSS for gradient/shadow) and properties/workspace
as needed. Cloud: `cleanStyle` unit test without DB, plus OpenAPI `-update` and
`npm run gen:api`.

## Out of scope

- Groups / frames, type-on-canvas, live TV preview.
- Radial gradients, extra stops, inner shadow, blur-as-a-layer, glow as its
  own JSON key.
- Schema migrations (style is JSON). Changing `deploy/`.
- New board kinds.

## Success

- Saving a board with `fill_to` and `shadow` round-trips through the API.
- The player and the admin preview agree on a sample at 1920×1080.
- Flutter goldens exist for the Phase 1 board and the effects board, or the
  plan's Deviations say Docker is still blocked and nothing is claimed as run.
