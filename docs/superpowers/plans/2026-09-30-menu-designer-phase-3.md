# Menu designer — Phase 3 implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Spec: `docs/superpowers/specs/2026-09-30-menu-designer-phase-3-design.md`

**Goal:** A designer can put a two-stop linear gradient and a drop shadow on a
board piece or card part; the cloud, player and admin agree; Flutter goldens
lock the Phase 1 leftover board and one effects board.

**Architecture:** Additive JSON on `MenuElement` and `CardPart`: `fill_to`,
`fill_angle` (0 = left → right), optional `shadow` `{ x, y, blur, color }`.
Cloud `cleanStyle` rejects ranges. Player paints with `BoxDecoration`
(gradient + `BoxShadow`), never `ImageFilter` or a page `Opacity`. Admin CSS
uses `linear-gradient((fill_angle + 90)deg, …)` because CSS 0deg is to-top.
`CardPart.angle` / `end` stay the existing fade-to-clear; do not reuse them.

**Tech stack:** Go/Huma, OpenAPI, Flutter Skia, React admin (shadcn, Tailwind).

## Global constraints

- Do not edit `deploy/`.
- Additive protocol only; old boards omit the new keys.
- Pi 3: colour alpha / `ColorFiltered`, static `BoxShadow`, no `ImageFilter.blur`.
- Shadow blur 0…24; offset −80…80; glow = offset 0 + blur > 0.
- One Conventional Commit per task.
- Phase 1 leftover golden stays uncommitted until Task 6 actually runs Flutter.

---

### File map

| File | Role |
|---|---|
| `cloud/internal/api/types.go` | `LayerShadow`, `FillTo`, `FillAngle` on element and part |
| `cloud/internal/api/content_menus.go` | `cleanPaint` |
| `cloud/internal/api/content_style_chrome_test.go` | unit test, no DB |
| `protocol/cloud-openapi.yaml` | regenerated |
| `apps/admin/src/api/schema.gen.ts` | `npm run gen:api` |
| `apps/mobile/src/lib/api/schema.gen.ts` | same |
| `apps/admin/src/features/org/designer/chrome.ts` | parse + CSS |
| `apps/admin/.../chrome.test.ts` | CSS and parse |
| `apps/admin/.../properties-panel.tsx` | fill-to, angle, shadow fields |
| `apps/admin/src/features/org/menus.tsx` | save payload |
| `apps/admin/src/features/org/menu-canvas.tsx` | wrapper style |
| `player/lib/widgets/menu_board.dart` | `BoxDecoration` |
| `player/test/menu_board_design_test.dart` | leftover + effects golden |

Manifest does not change.

---

### Task 1: Cloud types and `cleanPaint`

**Files:**
- Modify: `cloud/internal/api/types.go` (`MenuElement` ~611–624, `CardPart` ~648–656)
- Modify: `cloud/internal/api/content_menus.go` (`cleanChrome` callers in `cleanStyle` / `cleanParts`)
- Test: `cloud/internal/api/content_style_chrome_test.go`

**Interfaces:**
- Produces: `LayerShadow` and fields `FillTo string`, `FillAngle int32`, `Shadow *LayerShadow` on both structs.
- Later tasks persist and draw those JSON keys exactly: `fill_to`, `fill_angle`, `shadow`.

- [x] **Step 1: Extend the failing unit test** in `content_style_chrome_test.go`. Add to the text element:

```go
FillTo: "#334455", FillAngle: 90,
Shadow: &LayerShadow{X: 4, Y: 8, Blur: 12, Color: "#00000080"},
```

Assert those values survive `cleanStyle`. Then assert rejects:

- `FillAngle: 361`
- `Shadow: &LayerShadow{Blur: 25, Color: "#000000"}`
- `Shadow: &LayerShadow{Color: "#000000"}` (all zeros — dropped or rejected; **drop** on clean, so the saved element has `Shadow == nil`)
- `FillTo: "red"`

- [x] **Step 2: Run** from `cloud/`:

```
go test ./internal/api -run TestCleanStyleKeepsDesignerLayerChrome
```

Expected: FAIL (unknown fields / still nil shadow).

- [x] **Step 3: Types** — add next to `MenuElement` chrome fields (and the same on `CardPart`):

```go
type LayerShadow struct {
	X     int32  `json:"x,omitempty" minimum:"-80" maximum:"80" doc:"Shadow offset X, pixels at the reference size."`
	Y     int32  `json:"y,omitempty" minimum:"-80" maximum:"80"`
	Blur  int32  `json:"blur,omitempty" minimum:"0" maximum:"24" doc:"Shadow blur, pixels at the reference size. Max 24."`
	Color string `json:"color,omitempty" doc:"#RRGGBB or #RRGGBBAA."`
}
```

On `MenuElement` and `CardPart`:

```go
FillTo    string       `json:"fill_to,omitempty" doc:"Gradient end, #RRGGBB or #RRGGBBAA. Empty is a solid color."`
FillAngle int32        `json:"fill_angle,omitempty" minimum:"0" maximum:"360" doc:"Gradient direction. 0 is left to right, 90 is top to bottom."`
Shadow    *LayerShadow `json:"shadow,omitempty"`
```

- [x] **Step 4: `cleanPaint`** in `content_menus.go`, called from the existing chrome path for each element and part:

```go
func cleanPaint(fillTo string, fillAngle int32, shadow *LayerShadow) (*LayerShadow, error) {
	if fillTo != "" && !hexColor(fillTo) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A gradient colour is #RRGGBB.")
	}
	if fillTo == "" && fillAngle != 0 {
		fillAngle = 0 // caller must zero the field on the struct
	}
	if fillAngle < 0 || fillAngle > 360 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A gradient angle is 0 to 360 degrees.")
	}
	if shadow == nil {
		return nil, nil
	}
	if shadow.X < -80 || shadow.X > 80 || shadow.Y < -80 || shadow.Y > 80 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow offset is -80 to 80 pixels.")
	}
	if shadow.Blur < 0 || shadow.Blur > 24 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow blur is 0 to 24 pixels.")
	}
	if shadow.Color == "" || !hexColor(shadow.Color) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow colour is #RRGGBB.")
	}
	if shadow.X == 0 && shadow.Y == 0 && shadow.Blur == 0 {
		return nil, nil
	}
	return shadow, nil
}
```

Assign `el.Shadow` / `part.Shadow` from the returned pointer. Zero `FillAngle` when `FillTo` is empty.

- [x] **Step 5: Re-run the test.** Expected: PASS.

- [x] **Step 6: Commit** — landed as `49c78d6` after Phase 2 chrome was already on the branch.

```
feat(cloud): accept layer gradient and shadow on menu style
```

---

### Task 2: OpenAPI and clients

**Files:**
- `protocol/cloud-openapi.yaml`
- `apps/admin/src/api/schema.gen.ts`
- `apps/mobile/src/lib/api/schema.gen.ts`

**Interfaces:** Consumes Task 1 Huma tags. Produces generated `fill_to`, `fill_angle`, `shadow` on menu element/part schemas.

- [x] **Step 1:** From `cloud/`:

```
go test ./internal/api -run TestCommittedSpecMatchesTheCode -update
```

Expected: spec file changes; test PASS.

- [x] **Step 2:** From `apps/admin/`:

```
npm run gen:api
```

- [x] **Step 3: Commit** spec + both clients — landed as `ba1d28a` after Phase 2 protocol was already on the branch.

```
feat(protocol): document menu fill_to, fill_angle and shadow
```

---

### Task 3: Admin chrome parse and CSS

**Files:**
- Modify: `apps/admin/src/features/org/designer/chrome.ts`
- Test: `apps/admin/src/features/org/designer/chrome.test.ts`

**Interfaces:**
- Produces: `LayerShadow = { x: number; y: number; blur: number; color: string }`, `EMPTY_SHADOW`, `parseChrome` reads `fill_to`, `fill_angle`, `shadow`.
- Produces: `fillStyle(color, chrome, scale)` → `{ background }` as solid or `linear-gradient`.
- Produces: `shadowStyle(chrome, scale)` → `{ boxShadow }` or `{}`.
- CSS angle: `(fill_angle + 90) % 360`.

- [x] **Step 1: Failing tests** in `chrome.test.ts`:

```ts
it("reads a gradient and a shadow, and drops a zero shadow", () => {
  expect(parseChrome({
    fill_to: "#334455",
    fill_angle: 90,
    shadow: { x: 4, y: 8, blur: 12, color: "#00000080" },
  })).toMatchObject({
    fill_to: "#334455",
    fill_angle: 90,
    shadow: { x: 4, y: 8, blur: 12, color: "#00000080" },
  });
  expect(parseChrome({ shadow: { x: 0, y: 0, blur: 0, color: "#000000" } }).shadow)
    .toEqual({ x: 0, y: 0, blur: 0, color: "" });
  expect(parseChrome({ fill_angle: 400, shadow: { blur: 99, x: 0, y: 0, color: "#fff" } })).toMatchObject({
    fill_angle: 360,
    shadow: { blur: 24, x: 0, y: 0, color: "" }, // junk hex dropped; blur clamped
  });
});

it("maps fill_angle 0 to CSS 90deg (left to right)", () => {
  const chrome = parseChrome({ fill_to: "#000000", fill_angle: 0 });
  expect(fillStyle("#ffffff", chrome, 1).background).toBe(
    "linear-gradient(90deg, #ffffff, #000000)",
  );
});

it("scales shadow into box-shadow", () => {
  const chrome = parseChrome({ shadow: { x: 4, y: 8, blur: 12, color: "#00000080" } });
  expect(shadowStyle(chrome, 1.2).boxShadow).toBe("4.8px 9.6px 14.4px #00000080");
});
```

Adjust the junk-hex case to match `parseChrome`: invalid shadow colour → empty shadow (all zeros, `color: ""`). Clamp blur 0…24, angle 0…360, x/y −80…80.

- [x] **Step 2:** `npx vitest run src/features/org/designer/chrome.test.ts` — FAIL.

- [x] **Step 3: Implement** on `LayerChrome`:

```ts
fill_to: string;
fill_angle: number;
shadow: LayerShadow;
```

`EMPTY_SHADOW = { x: 0, y: 0, blur: 0, color: "" }`

`paintedShadow(s)` is true when `s.color` is a hex and `(s.x || s.y || s.blur)`.

`fillStyle(color, chrome, _scale)`: if `chrome.fill_to`, `background: linear-gradient(${(chrome.fill_angle + 90) % 360}deg, ${color}, ${chrome.fill_to})`; else `{ background: color }` (caller may skip when color empty).

`shadowStyle`: if not `paintedShadow`, `{}`; else `boxShadow: ${x*scale}px ${y*scale}px ${blur*scale}px ${color}`.

- [x] **Step 4:** Re-run vitest — PASS.

- [x] **Step 5: Commit**

```
feat(admin): parse and paint layer gradient and shadow
```

---

### Task 4: Admin save, properties, canvas

**Files:**
- `apps/admin/src/features/org/menus.tsx` (`stylePayload` / parse board)
- `apps/admin/src/features/org/menu-canvas.tsx` (`BoardElement` already via `LayerChrome`)
- `apps/admin/src/features/org/designer/properties-panel.tsx` (`ChromeFields`)
- `apps/admin/src/features/org/menu-design.tsx` (`newElement` / `newPart` via `EMPTY_CHROME`)
- Test: existing `menu-design.test.tsx` still passes; add one properties assertion if cheap.

**Interfaces:** Consumes Task 3 `fillStyle` / `shadowStyle`. Save omits empty `fill_to` and omits `shadow` when not `paintedShadow`.

- [x] **Step 1:** In `stylePayload`, persist:

```ts
fill_to: el.fill_to || undefined,
fill_angle: el.fill_to ? el.fill_angle || undefined : undefined,
shadow: paintedShadow(el.shadow) ? el.shadow : undefined,
```

Same on card parts. Parse via `parseChrome`.

- [x] **Step 2: Properties** — in `ChromeFields`, after stroke: Fill to (ColorField, reset clears `fill_to` + `fill_angle`), Angle (NumberField 0…360, disabled without `fill_to`), then Shadow X/Y (−80…80), Blur (0…24), Shadow colour (reset clears shadow to `EMPTY_SHADOW`).

- [x] **Step 3: Canvas** — on the piece/part wrapper (or the art face background), spread `fillStyle` for shapes/images/lines and `shadowStyle` on the chrome wrapper so rotation wraps the shadow. Text/badge/bar: apply `fillStyle` to the existing fill colour source and `shadowStyle` on the wrapper.

- [x] **Step 4:** From `apps/admin/`:

```
npx tsc -b
npx eslint src/features/org/designer src/features/org/menu-design.tsx src/features/org/menu-canvas.tsx src/features/org/menus.tsx
npx vitest run src/features/org/designer src/features/org/menu-design.test.tsx
npx prettier --write src/features/org/designer src/features/org/menus.tsx src/features/org/menu-canvas.tsx src/features/org/menu-design.tsx
```

Expected: tsc/eslint clean; vitest PASS.

- [x] **Step 5: Commit**

```
feat(admin): edit and preview layer gradient and shadow
```

---

### Task 5: Player paint

**Files:**
- Modify: `player/lib/widgets/menu_board.dart` (`_layerChrome`, `_BoardArt`, `_hex`, piece fills)
- Modify: `player/lib/models/program.dart` only if the model strips unknown keys (prefer leaving maps intact)

**Interfaces:** Consumes JSON `fill_to`, `fill_angle`, `shadow`. 0° → `Alignment.centerLeft` to `centerRight`. 90° → `topCenter` to `bottomCenter`. General: `Alignment(cos(θ), sin(θ))` with θ = `fill_angle * π/180`, begin = −that, end = that.

- [x] **Step 1:** Smoke test in `player/test/menu_board_test.dart` (so CI runs it without waiting on goldens) that pumps a `MenuBoard` with one shape `{ color: '#ff0000', fill_to: '#0000ff', fill_angle: 0, shadow: { x: 4, y: 8, blur: 12, color: '#00000080' } }` and asserts a `DecoratedBox` with both a `LinearGradient` and a `BoxShadow`.

- [x] **Step 2:** `docker run … flutter test test/menu_board_test.dart` — PASS.

- [x] **Step 3: Paint**

```dart
BoxDecoration _paintBox(Map el, Color fill, double radius, double scale, {BoxShape shape = BoxShape.rectangle, Border? border}) {
  final to = '${el['fill_to'] ?? ''}';
  final ang = _num(el['fill_angle'], 0) * math.pi / 180;
  final gradient = to.isNotEmpty
      ? LinearGradient(
          begin: Alignment(-math.cos(ang), -math.sin(ang)),
          end: Alignment(math.cos(ang), math.sin(ang)),
          colors: [fill, _hex(to, fill)],
        )
      : null;
  final sh = el['shadow'];
  List<BoxShadow>? shadows;
  if (sh is Map) {
    final blur = _num(sh['blur'], 0);
    final dx = _num(sh['x'], 0);
    final dy = _num(sh['y'], 0);
    final col = '${sh['color'] ?? ''}';
    if (col.isNotEmpty && (blur > 0 || dx != 0 || dy != 0)) {
      shadows = [
        BoxShadow(
          color: _hex(col, Colors.black),
          offset: Offset(dx * scale, dy * scale),
          blurRadius: blur.clamp(0, 24) * scale,
        ),
      ];
    }
  }
  return BoxDecoration(
    color: gradient == null ? fill : null,
    gradient: gradient,
    borderRadius: shape == BoxShape.circle ? null : (radius > 0 ? BorderRadius.circular(radius) : null),
    shape: shape,
    border: border,
    boxShadow: shadows,
  );
}
```

Use this from `_BoardArt` and from title/badge/bar/product wrappers that currently set a solid colour. Keep `_layerChrome` as rotate + `ColorFiltered` **outside** the decorated box so the shadow fades with opacity.

Never `ImageFilter`, never `Opacity` around the page.

- [x] **Step 4:** `dart format` the touched Dart files.

- [x] **Step 5: Commit**

```
feat(player): paint layer gradient and drop shadow
```

---

### Task 6: Player goldens

**Files:**
- `player/test/menu_board_design_test.dart` (already untracked leftover)
- Create: `player/test/goldens/menu_board_design.png`
- Create: `player/test/goldens/menu_board_paint.png`

**Interfaces:** First test is the existing Phase 1 `menu` fixture. Second test is a board with one `shape` using Phase 2 radius/stroke plus `fill_to`, `fill_angle: 90`, and `shadow`.

- [x] **Step 1:** Add:

```dart
testWidgets('a board with gradient and shadow matches the golden', (tester) async {
  tester.view.physicalSize = const Size(1920, 1080);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final painted = <String, dynamic>{
    ...menu,
    'style': {
      'preset': 'list',
      'elements': [
        piece('s', 'shape', {
          'x': 20, 'y': 20, 'w': 40, 'h': 40,
          'shape': 'round',
          'color': '#f5a623',
          'fill_to': '#8b1e3f',
          'fill_angle': 90,
          'radius': 12,
          'stroke': '#ffffff',
          'stroke_width': 2,
          'shadow': {'x': 4, 'y': 8, 'blur': 16, 'color': '#00000080'},
        }),
      ],
    },
  };
  await tester.pumpWidget(MaterialApp(debugShowCheckedModeBanner: false, home: MenuBoard(menu: painted)));
  await tester.pump(const Duration(seconds: 2));
  await expectLater(find.byType(MenuBoard), matchesGoldenFile('goldens/menu_board_paint.png'));
});
```

- [x] **Step 2:** From `player/`:

```
docker run --rm -v "$PWD":/p -w /p ghcr.io/cirruslabs/flutter:3.29.2 bash -c \
  "flutter pub get && dart format test/menu_board_design_test.dart && \
   flutter test --update-goldens test/menu_board_design_test.dart && \
   flutter analyze && flutter test"
```

Expected: two pngs written; tests PASS. If Docker cannot pull, **stop claiming goldens**, write the Deviations bullet below, leave pngs uncommitted, do not fail the phase's paint work.

- [x] **Step 3: Commit** only if Step 2 passed:

```
test(player): golden boards for designer preview and layer paint
```

---

### Task 7: Checks

**Files:** none new.

- [x] **Step 1:** Admin `npx tsc -b`, `npx eslint`, `npx vitest run`, `npx prettier --check` on files touched this phase.
- [x] **Step 2:** Cloud `go test ./internal/api -run 'TestCleanStyleKeepsDesignerLayerChrome|TestCommittedSpecMatchesTheCode'` and `gofmt`.
- [x] **Step 3:** If Task 6 Docker failed, record in this plan's Deviations (do not invent a pass).
- [x] **Step 4: Commit** only if formatting/test files still dirty:

```
chore: format menu designer phase 3
```

---

## Deviations

- Task 5 smoke test is in `player/test/menu_board_test.dart` so CI runs paint without waiting on goldens. The leftover design file was committed in Task 6.
- `flutter analyze` still reports existing infos (`main.dart` unnecessary `!`, `video_slide.dart` referenced package) and `prefer_const` on the new paint widget test.
- Full `flutter test` still fails `pairing.png` (3px) and `setup_network.png` — known, not this change (`player/AGENTS.md`). The two new menu-board goldens passed.

## Spec coverage

| Spec | Task |
|---|---|
| `fill_to` / `fill_angle` JSON, 0 = L→R | 1–5 |
| `shadow` object, blur cap 24, glow = blur + 0 offset | 1, 3, 5 |
| Cloud reject ranges; drop zero shadow | 1 |
| OpenAPI + clients | 2 |
| Admin CSS `angle + 90`, properties, preview | 3–4 |
| Player `BoxDecoration`, no `ImageFilter` | 5 |
| Phase 1 leftover golden + effects golden | 6 |
| `CardPart.angle`/`end` untouched | 5 (do not reuse) |
| No groups, live TV, radial, `deploy/` | — |

## Risks

| Risk | Mitigation |
|---|---|
| Docker still cannot pull Flutter | Paint still ships; goldens stay a Deviation |
| `CardPart.angle` confused with `fill_angle` | New keys only; fade path unchanged |
| CSS vs Flutter gradient disagree | Shared convention in spec; chrome.test pins CSS 90deg |
