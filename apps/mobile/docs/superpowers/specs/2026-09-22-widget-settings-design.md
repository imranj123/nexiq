# Per-widget settings for the NEXIQ fleet widget

## Context

The home-screen widget shows the whole fleet, offline screens first, and cuts
off whatever does not fit with a "+N more" in the footer. That is the right
default and the wrong one for an operator with thirty screens who cares about
six of them, or for someone who wants a widget that only ever shows what is
down.

This adds per-instance settings: each widget on the home screen keeps its own
status filter and its own optional set of screens.

## Decisions taken

- **Per widget instance, not one app-wide setting.** A small "Kitchen" widget
  next to a large "everything" widget is the point. The cost is Android's
  configuration-Activity contract and state keyed by `appWidgetId`.
- **Filters *and* explicit picks.** A status filter alone cannot pin a widget
  to three screens; a checklist alone means re-ticking boxes every time the
  fleet changes. An untouched checklist means "follow the whole fleet", so a
  configured widget still picks up newly added screens unless the operator
  asked for specific ones.
- **A native Compose Material 3 Activity**, not a React Native screen.
  `androidx.compose.material3:1.5.0-alpha17` and `activity-compose:1.11.0` are
  already on the app's runtime classpath (`@expo/ui` puts them there, verified
  with `:app:dependencies`), so this costs no new dependency and uses the same
  Material 3 that draws the app. It opens instantly, works when the JS bundle
  or the session is broken, and lives in `modules/nexiq-widget/` where prebuild
  cannot reach it. The RN alternative would match the app's kit exactly but
  needs a second `ReactActivity`, a JS-to-native call to return Android's
  result, and a full RN cold start in the middle of dropping a widget — and it
  makes a widget unconfigurable whenever JS fails.
- **Dropping a widget opens settings immediately** (`android:configure` with
  `widgetFeatures="reconfigurable"`, and deliberately *not*
  `configuration_optional`).

## Components

```
modules/nexiq-widget/android/src/main/
  AndroidManifest.xml                  + <activity> (exported) with APPWIDGET_CONFIGURE
  res/xml/nexiq_fleet_widget_info.xml  + android:configure, android:widgetFeatures
  java/app/nexiq/widget/
    WidgetConfig.kt                    NEW  the settings type + its store
    FleetWidgetConfigActivity.kt       NEW  the configuration screen
    FleetWidgetReceiver.kt             +    onDeleted clears config
    FleetWidget.kt                     ~    read config, filter, count, empty states
```

### WidgetConfig

```kotlin
enum class StatusFilter { ALL, ONLINE, OFFLINE }

data class WidgetConfig(
  val status: StatusFilter = StatusFilter.ALL,
  /** Empty means "follow the whole fleet", including screens added later. */
  val ids: Set<String> = emptySet(),
)
```

Stored in a `SharedPreferences` file (`nexiq_widget_config`) under
`w<appWidgetId>.status` and `w<appWidgetId>.ids`. Kept separate from
`nexiq_widget_snapshot.json` on purpose: the snapshot is fleet *data*, global
and rewritten on every app refresh; this is per-instance *preference* that must
survive those rewrites.

Plain preferences rather than Glance's own per-widget state, because the
configuration Activity holds an `appWidgetId` (an `Int`) and Glance state is
keyed by `GlanceId`. Reading and writing settings then stays synchronous and
inspectable with `adb shell run-as`.

One coroutine remains, and it is worth being precise about which: both
`GlanceAppWidgetManager` lookups are ordinary functions (verified with `javap`
against `glance-appwidget-1.1.1.aar` — `getAppWidgetId(GlanceId): Int` and
`getGlanceIdBy(Int): GlanceId` both take no continuation). What suspends is
redrawing the widget afterwards, `GlanceAppWidget.update`, so only the save
path needs `lifecycleScope.launch`.

**`onDeleted` must clear the entry.** Android recycles `appWidgetId`s, so a
stale entry is not merely litter: the next widget to be handed that id silently
inherits a previous widget's filter.

### FleetWidgetConfigActivity

Compose Material 3, `android:exported="true"` (the launcher starts it, so it
cannot be false), with an `android.appwidget.action.APPWIDGET_CONFIGURE`
intent filter.

Order of operations, which is the part that has to be exactly right:

1. Read `AppWidgetManager.EXTRA_APPWIDGET_ID`; if it is `INVALID_APPWIDGET_ID`,
   `finish()` immediately.
2. `setResult(RESULT_CANCELED)` **before drawing anything**. Android's contract
   is that a cancelled configuration means the widget is not placed; getting
   this backwards leaves a ghost widget on the home screen when the user backs
   out.
3. Load the cached snapshot and any existing config for this id — the same
   Activity serves first-time configuration and later reconfiguration, and
   reconfiguration must open showing current settings, not defaults.
4. On save: write the config, redraw *that* widget
   (`FleetWidget().update(context, glanceId)`), `setResult(RESULT_OK)` with the
   id in `EXTRA_APPWIDGET_ID`, `finish()`.

Screen contents:

- A three-way status control: **All / Online only / Offline only.** Offline-only
  is what an operator actually wants when something is wrong, and it costs
  nothing once the control exists.
- A search field and a checklist of screens, with "Follow the whole fleet" as
  the default state (nothing ticked).
- If no snapshot exists yet — a widget dropped on a fresh install — an empty
  state reading "Open NEXIQ once to load your screens", with Save still
  available and keeping "follow the whole fleet", so the widget is never
  unusable.

### Render path

`provideGlance` already receives the `GlanceId`, so it resolves the
`appWidgetId`, reads that widget's config, and hands `Body` an already-filtered
snapshot. Two semantics, both deliberate:

- **The header counts the widget's scope, not its tiles.** A widget pinned to 6
  of 30 screens reads "4 of 6 online". The *status* filter does not change the
  count: an online-only widget still reads "4 of 8 online" and lists the four.
  Counting the tiles instead would make it read "4 of 4 online" forever, which
  tells the operator nothing.
- **An empty result gets its own state**, never a blank card. Offline-only with
  everything up reads "All screens online". A selection whose screens have all
  left the fleet says so, so the widget explains itself rather than looking
  broken.

The existing sizing rules are untouched. Filtering happens before the grid
arithmetic, so a filtered widget simply has fewer screens to lay out, and
"+N more" continues to count what did not fit within the filtered list.

### JS side

No change. The app already pushes the entire fleet through `setFleetSnapshot`,
which is what both the configuration checklist and the header counts need.

## Verification

The proof that matters is per-instance state; nothing else demonstrates it:

1. Two widgets side by side with **different** configs, rendering differently.
2. Back out of the configuration screen on drop — no widget is left behind.
3. Delete a configured widget, then confirm its preferences entry is gone
   (`adb shell run-as app.nexiq.mobile cat shared_prefs/nexiq_widget_config.xml`).
4. Re-open settings on an existing widget — it loads current settings.
5. Offline-only with every screen up — shows the "all online" state.
6. A widget added before the app has ever run — empty state, still saveable.
7. `npx expo prebuild -p android --clean` then build, since this adds an
   Activity and manifest entries to the module.

`npx tsc --noEmit` and `node scripts/check-palette-scope.mjs` both still apply,
though neither covers native code.

## Risks

1. **The configuration screen depends on the cached snapshot.** A widget can be
   configured only after the app has run once. Mitigated by the empty state,
   and resolved properly by the widget self-refresh already in the plan.
2. **Recycled `appWidgetId`s** — handled by `onDeleted`, and worth a test
   rather than trust.
3. **A second Compose entry point in the app.** `material3` is already present,
   but it resolves to an alpha (`1.5.0-alpha17`) chosen by `@expo/ui`, so an
   `@expo/ui` upgrade can move it. The Activity should stay on long-stable
   Material 3 API — `Scaffold`, `ListItem`, `Checkbox`, `FilterChip`,
   `OutlinedTextField` — and avoid experimental ones. In particular the status
   control uses `FilterChip`s rather than `SegmentedButton`, and search is a
   plain text field rather than `SearchBar`: both of those carry
   `@ExperimentalMaterial3Api` in this version, which is exactly the surface an
   `@expo/ui` bump would break.
