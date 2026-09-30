# Per-widget settings for the NEXIQ fleet widget — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give each home-screen widget instance its own settings — a status
filter (all / online only / offline only) and an optional set of screens —
configured from a native screen Android opens when the widget is dropped.

**Architecture:** A Compose Material 3 `Activity` inside the existing local Expo
module writes per-instance settings to `SharedPreferences` keyed by
`appWidgetId`; `FleetWidget.provideGlance` reads that widget's settings and
renders a filtered view of the one global snapshot the app pushes. The
filtering itself is a pure function over plain data classes, so it is unit
tested without Android; the Android glue (preferences I/O, the Activity's
result contract) is verified on a device.

**Tech Stack:** Kotlin 2.1.20, Jetpack Glance 1.1.1, Compose Material 3
1.5.0-alpha17 and activity-compose 1.11.0 (both already resolved on the app's
runtime classpath by `@expo/ui` — confirmed with `:app:dependencies`), JUnit
4.13.2 for unit tests.

**Spec:** `apps/mobile/docs/superpowers/specs/2026-09-22-widget-settings-design.md`

## Global Constraints

- All paths below are relative to `apps/mobile/` unless stated otherwise.
- **`minSdk` is 24.** `dynamicDarkColorScheme` / `dynamicLightColorScheme` are
  API 31+ and MUST be guarded with `Build.VERSION.SDK_INT >= Build.VERSION_CODES.S`,
  falling back to `darkColorScheme()` / `lightColorScheme()`.
- **Nothing in the Glance render path may import `androidx.compose.material3`.**
  Material 3 is being added to this module for the configuration Activity only.
  `FleetWidget.kt`, `RefreshAction.kt` and `FleetWidgetReceiver.kt` stay on
  Glance + `androidx.compose.runtime` alone. The existing comment in
  `modules/nexiq-widget/android/build.gradle` explains why: an alpha
  `ColorScheme` shape change surfaces at render time as `NoSuchMethodError`,
  which Android shows as a grey "Problem loading widget" box.
- **Do not use `@ExperimentalMaterial3Api` surfaces** (`SearchBar`,
  `SegmentedButton`, `TopAppBar`, `ListItem`). Use `FilterChip`,
  `OutlinedTextField`, `Checkbox`, `Text`, `Surface`, `Column`, `LazyColumn`.
  The pinned Material 3 is an alpha chosen by `@expo/ui`, so experimental API is
  exactly what an `@expo/ui` bump would break.
- **The widget's existing sizing and label rules are out of scope and must not
  change.** Filtering happens before the grid arithmetic; the grid keeps
  deciding rows, columns and `+N more` exactly as it does today. See the
  "Home-screen widget" section of `AGENTS.md`.
- Build and test commands run from `apps/mobile/android`.
- **Nothing under `apps/` is currently tracked in git.** The commit steps below
  are written as normal, but before the first one, confirm with the operator —
  committing `apps/mobile` for the first time is their call, not the
  implementer's.

---

## File Structure

| File | Responsibility |
|---|---|
| `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfig.kt` | **Create.** The settings type and the pure function that applies them to a snapshot. No Android imports. |
| `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigTest.kt` | **Create.** Unit tests for the above. |
| `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfigStore.kt` | **Create.** Persistence keyed by `appWidgetId`, plus the pure key/parse helpers its tests cover. |
| `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigStoreTest.kt` | **Create.** Unit tests for the key naming and parsing. |
| `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetConfigActivity.kt` | **Create.** The configuration screen and Android's result contract. |
| `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetReceiver.kt` | **Modify.** `onDeleted` clears the deleted widgets' settings. |
| `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidget.kt` | **Modify.** Read this widget's config, render a `FleetView`, add the empty states. |
| `modules/nexiq-widget/android/src/main/AndroidManifest.xml` | **Modify.** Declare the configuration Activity. |
| `modules/nexiq-widget/android/src/main/res/xml/nexiq_fleet_widget_info.xml` | **Modify.** `android:configure` + `android:widgetFeatures`. |
| `modules/nexiq-widget/android/src/main/res/values/strings.xml` | **Modify.** Configuration screen copy. |
| `modules/nexiq-widget/android/build.gradle` | **Modify.** Material 3, activity-compose, JUnit. |
| `AGENTS.md` | **Modify.** Document the settings and the recycled-id rule. |

---

## Task 1: The settings model and how it filters a snapshot

Pure data and one pure function, so the semantics that are easiest to get
wrong — what the header counts — are pinned by tests rather than by reading
the widget on a phone. This task also proves the module can run unit tests at
all, which nothing in the repo has done before.

**Files:**
- Create: `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfig.kt`
- Create: `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigTest.kt`
- Modify: `modules/nexiq-widget/android/build.gradle` (add `testImplementation`)

**Interfaces:**
- Consumes: `FleetScreen(id, name, online, meta)` and `FleetSnapshot(screens, updatedAt)` from `SnapshotStore.kt`.
- Produces:
  - `enum class StatusFilter { ALL, ONLINE, OFFLINE }`
  - `data class WidgetConfig(val status: StatusFilter = StatusFilter.ALL, val ids: Set<String> = emptySet())`
  - `data class FleetView(val scope: List<FleetScreen>, val visible: List<FleetScreen>, val updatedAt: Long)` with `val onlineCount: Int` and `val ordered: List<FleetScreen>`
  - `fun FleetSnapshot.view(config: WidgetConfig): FleetView`

- [ ] **Step 1: Add the test dependency**

In `modules/nexiq-widget/android/build.gradle`, inside the existing
`dependencies { … }` block, after the `androidx.compose.runtime` line:

```groovy
  // Unit tests for the widget's pure logic — the filtering semantics and the
  // preference key naming. Everything that touches Android (preferences I/O,
  // the config Activity's result contract) is verified on a device instead.
  testImplementation "junit:junit:4.13.2"
```

- [ ] **Step 2: Write the failing test**

Create `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigTest.kt`:

```kotlin
package app.nexiq.widget

import org.junit.Assert.assertEquals
import org.junit.Test

class WidgetConfigTest {
  private val fleet = FleetSnapshot(
    screens = listOf(
      FleetScreen("a", "Lobby Left", online = true, meta = "Daily Menu"),
      FleetScreen("b", "Kitchen Board", online = false, meta = ""),
      FleetScreen("c", "Lobby Right", online = true, meta = "Daily Menu"),
    ),
    updatedAt = 1_700_000_000_000L,
  )

  @Test
  fun `an empty selection follows the whole fleet`() {
    val view = fleet.view(WidgetConfig())
    assertEquals(listOf("a", "b", "c"), view.scope.map { it.id })
    assertEquals(listOf("a", "b", "c"), view.visible.map { it.id })
  }

  @Test
  fun `a selection narrows the fleet and ignores ids that have left it`() {
    val view = fleet.view(WidgetConfig(ids = setOf("a", "gone")))
    assertEquals(listOf("a"), view.scope.map { it.id })
  }

  @Test
  fun `the status filter changes what is visible but not the scope`() {
    val view = fleet.view(WidgetConfig(status = StatusFilter.ONLINE))
    // The header must keep reading "2 of 3 online" rather than "2 of 2".
    assertEquals(3, view.scope.size)
    assertEquals(2, view.onlineCount)
    assertEquals(listOf("a", "c"), view.visible.map { it.id })
  }

  @Test
  fun `the offline filter keeps only screens that need attention`() {
    val view = fleet.view(WidgetConfig(status = StatusFilter.OFFLINE))
    assertEquals(listOf("b"), view.visible.map { it.id })
    assertEquals(3, view.scope.size)
  }

  @Test
  fun `ordered puts offline screens first`() {
    assertEquals(listOf("b", "a", "c"), fleet.view(WidgetConfig()).ordered.map { it.id })
  }

  @Test
  fun `a selection whose screens have all left the fleet leaves an empty scope`() {
    val view = fleet.view(WidgetConfig(ids = setOf("gone", "also-gone")))
    assertEquals(0, view.scope.size)
    assertEquals(0, view.visible.size)
  }

  @Test
  fun `the view carries the snapshot's timestamp`() {
    assertEquals(1_700_000_000_000L, fleet.view(WidgetConfig()).updatedAt)
  }
}
```

- [ ] **Step 3: Run the test to verify it fails**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:testDebugUnitTest
```

Expected: compilation failure — `Unresolved reference: WidgetConfig`. If
instead Gradle reports that the task does not exist, stop: the Expo module
Gradle plugin is not registering a unit-test source set, and that must be
solved before continuing rather than worked around.

- [ ] **Step 4: Write the implementation**

Create `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfig.kt`:

```kotlin
package app.nexiq.widget

/** Which screens one widget instance shows. */
enum class StatusFilter { ALL, ONLINE, OFFLINE }

/**
 * One widget's settings.
 *
 * An empty [ids] means "follow the whole fleet" — including screens added
 * later — so a widget nobody configures keeps the original behaviour and stays
 * in step with the fleet on its own.
 */
data class WidgetConfig(
  val status: StatusFilter = StatusFilter.ALL,
  val ids: Set<String> = emptySet(),
)

/**
 * What one configured widget draws.
 *
 * [scope] and [visible] are separate on purpose: the header counts the widget's
 * scope while the grid draws what survived the status filter. An online-only
 * widget therefore reads "4 of 8 online" and lists four. Counting the tiles
 * instead would make it read "4 of 4 online" forever, which tells an operator
 * nothing.
 */
data class FleetView(
  val scope: List<FleetScreen>,
  val visible: List<FleetScreen>,
  val updatedAt: Long,
) {
  val onlineCount: Int get() = scope.count { it.online }

  /**
   * Offline first. The whole point of the widget is the screen that needs
   * attention, so it must never be the one pushed off the bottom.
   */
  val ordered: List<FleetScreen> get() = visible.sortedBy { it.online }
}

fun FleetSnapshot.view(config: WidgetConfig): FleetView {
  val scope =
    if (config.ids.isEmpty()) screens else screens.filter { it.id in config.ids }
  val visible = when (config.status) {
    StatusFilter.ALL -> scope
    StatusFilter.ONLINE -> scope.filter { it.online }
    StatusFilter.OFFLINE -> scope.filter { !it.online }
  }
  return FleetView(scope, visible, updatedAt)
}
```

- [ ] **Step 5: Run the tests to verify they pass**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:testDebugUnitTest
```

Expected: `BUILD SUCCESSFUL`, 7 tests passing. The HTML report is at
`modules/nexiq-widget/android/build/reports/tests/testDebugUnitTest/index.html`.

- [ ] **Step 6: Commit**

```bash
git add apps/mobile/modules/nexiq-widget/android/build.gradle \
        apps/mobile/modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfig.kt \
        apps/mobile/modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigTest.kt
git commit -m "feat(widget): model per-widget settings and how they filter the fleet"
```

---

## Task 2: Persist settings per widget, and delete them with the widget

**Files:**
- Create: `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfigStore.kt`
- Create: `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigStoreTest.kt`
- Modify: `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetReceiver.kt`

**Interfaces:**
- Consumes: `WidgetConfig`, `StatusFilter` from Task 1.
- Produces:
  - `WidgetConfigStore.read(context: Context, appWidgetId: Int): WidgetConfig`
  - `WidgetConfigStore.write(context: Context, appWidgetId: Int, config: WidgetConfig)`
  - `WidgetConfigStore.delete(context: Context, appWidgetIds: IntArray)`
  - pure helpers `statusKey(Int)`, `idsKey(Int)`, `keysFor(Int)`, `parse(String?, Set<String>?)`

Only the pure helpers are unit tested. The `SharedPreferences` glue is six
lines and is verified on a device in Task 5 by reading the file back with
`run-as` — hand-writing a fake `SharedPreferences` (and its `Editor`) would be
more code than it tests.

- [ ] **Step 1: Write the failing test**

Create `modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigStoreTest.kt`:

```kotlin
package app.nexiq.widget

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class WidgetConfigStoreTest {
  @Test
  fun `keys are namespaced per widget id`() {
    assertEquals("w7.status", WidgetConfigStore.statusKey(7))
    assertEquals("w7.ids", WidgetConfigStore.idsKey(7))
    assertTrue(WidgetConfigStore.statusKey(7) != WidgetConfigStore.statusKey(70))
  }

  @Test
  fun `keysFor covers every key a widget owns`() {
    // Android recycles appWidgetIds: a key missed here is a filter the next
    // widget handed this id would silently inherit.
    assertEquals(
      listOf(WidgetConfigStore.statusKey(3), WidgetConfigStore.idsKey(3)),
      WidgetConfigStore.keysFor(3),
    )
  }

  @Test
  fun `absent settings parse to following the whole fleet`() {
    val config = WidgetConfigStore.parse(null, null)
    assertEquals(StatusFilter.ALL, config.status)
    assertEquals(emptySet<String>(), config.ids)
  }

  @Test
  fun `a stored status round-trips`() {
    assertEquals(
      StatusFilter.OFFLINE,
      WidgetConfigStore.parse(StatusFilter.OFFLINE.name, null).status,
    )
  }

  @Test
  fun `an unrecognised status falls back rather than throwing`() {
    // A downgrade, or a filter removed in a later version, must not crash the
    // widget — it renders the whole fleet instead.
    assertEquals(StatusFilter.ALL, WidgetConfigStore.parse("WHAT", null).status)
  }

  @Test
  fun `stored ids are carried through`() {
    assertEquals(setOf("a", "b"), WidgetConfigStore.parse(null, setOf("a", "b")).ids)
  }
}
```

- [ ] **Step 2: Run the test to verify it fails**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:testDebugUnitTest
```

Expected: compilation failure — `Unresolved reference: WidgetConfigStore`.

- [ ] **Step 3: Write the store**

Create `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfigStore.kt`:

```kotlin
package app.nexiq.widget

import android.content.Context
import android.content.SharedPreferences

/**
 * Per-instance widget settings.
 *
 * Separate from the snapshot on purpose: `nexiq_widget_snapshot.json` is fleet
 * *data*, global and rewritten on every app refresh; this is per-instance
 * *preference* that has to survive those rewrites.
 *
 * Plain preferences rather than Glance's own per-widget state because the
 * configuration Activity holds an `appWidgetId` while Glance state is keyed by
 * `GlanceId`. Reading settings then stays synchronous — including inside
 * `provideGlance` — and the file can be read back with `adb shell run-as`.
 */
object WidgetConfigStore {
  private const val FILE = "nexiq_widget_config"

  fun statusKey(appWidgetId: Int) = "w$appWidgetId.status"

  fun idsKey(appWidgetId: Int) = "w$appWidgetId.ids"

  /** Every key one widget owns — what [delete] has to remove. */
  fun keysFor(appWidgetId: Int) = listOf(statusKey(appWidgetId), idsKey(appWidgetId))

  /** Stored strings to settings, tolerating anything unrecognised. */
  fun parse(status: String?, ids: Set<String>?) = WidgetConfig(
    status = StatusFilter.entries.firstOrNull { it.name == status } ?: StatusFilter.ALL,
    ids = ids ?: emptySet(),
  )

  private fun prefs(context: Context): SharedPreferences =
    context.getSharedPreferences(FILE, Context.MODE_PRIVATE)

  fun read(context: Context, appWidgetId: Int): WidgetConfig {
    val prefs = prefs(context)
    return parse(
      prefs.getString(statusKey(appWidgetId), null),
      prefs.getStringSet(idsKey(appWidgetId), null),
    )
  }

  fun write(context: Context, appWidgetId: Int, config: WidgetConfig) {
    prefs(context).edit()
      .putString(statusKey(appWidgetId), config.status.name)
      .putStringSet(idsKey(appWidgetId), config.ids)
      .apply()
  }

  /**
   * Forget deleted widgets.
   *
   * Not tidiness: Android recycles `appWidgetId`s, so a surviving entry means
   * the next widget handed that id silently inherits a previous widget's
   * filter — and the operator has no way to explain it.
   */
  fun delete(context: Context, appWidgetIds: IntArray) {
    val editor = prefs(context).edit()
    appWidgetIds.forEach { id -> keysFor(id).forEach(editor::remove) }
    editor.apply()
  }
}
```

- [ ] **Step 4: Run the tests to verify they pass**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:testDebugUnitTest
```

Expected: `BUILD SUCCESSFUL`, 13 tests passing (7 from Task 1, 6 here).

- [ ] **Step 5: Clear settings when a widget is removed**

Replace the whole of
`modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetReceiver.kt`:

```kotlin
package app.nexiq.widget

import android.content.Context
import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetReceiver

/** The manifest entry point. Everything else hangs off [FleetWidget]. */
class FleetWidgetReceiver : GlanceAppWidgetReceiver() {
  override val glanceAppWidget: GlanceAppWidget = FleetWidget()

  override fun onDeleted(context: Context, appWidgetIds: IntArray) {
    super.onDeleted(context, appWidgetIds)
    WidgetConfigStore.delete(context, appWidgetIds)
  }
}
```

- [ ] **Step 6: Verify it still builds**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:assembleDebug
```

Expected: `BUILD SUCCESSFUL`.

- [ ] **Step 7: Commit**

```bash
git add apps/mobile/modules/nexiq-widget/android/src/main/java/app/nexiq/widget/WidgetConfigStore.kt \
        apps/mobile/modules/nexiq-widget/android/src/test/java/app/nexiq/widget/WidgetConfigStoreTest.kt \
        apps/mobile/modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetReceiver.kt
git commit -m "feat(widget): store settings per widget id and drop them on delete"
```

---

## Task 3: Render each widget through its own settings

Done before the configuration screen exists, so it can be tested by writing
preferences directly — which also proves the render path does not depend on
the Activity.

**Files:**
- Modify: `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidget.kt`

**Interfaces:**
- Consumes: `FleetView`, `WidgetConfig`, `StatusFilter`, `FleetSnapshot.view()`, `WidgetConfigStore.read()`.
- Produces: no new public surface. `Body` becomes `Body(view: FleetView?, config: WidgetConfig)`.

- [ ] **Step 1: Read this widget's settings in `provideGlance`**

Add to the imports at the top of `FleetWidget.kt`:

```kotlin
import androidx.glance.appwidget.GlanceAppWidgetManager
```

Replace the `provideGlance` body:

```kotlin
  override suspend fun provideGlance(context: Context, id: GlanceId) {
    val snapshot = SnapshotStore.read(context)
    // Settings are per instance, so the widget's own id is what selects them.
    // `getAppWidgetId` is an ordinary function, not a suspend one, so this
    // costs nothing here.
    val appWidgetId = GlanceAppWidgetManager(context).getAppWidgetId(id)
    val config = WidgetConfigStore.read(context, appWidgetId)
    provideContent {
      // No-argument GlanceTheme takes the platform's dynamic colours on Android
      // 12+, so the widget follows the wallpaper as the app's palette does.
      GlanceTheme { Body(snapshot?.view(config), config) }
    }
  }
```

- [ ] **Step 2: Render the view rather than the snapshot**

In `Body`, change the signature and the three places that read the snapshot.
Signature:

```kotlin
@Composable
private fun Body(view: FleetView?, config: WidgetConfig) {
```

Then, inside the `Column`, replace the empty-snapshot branch and the header
call with:

```kotlin
    if (view == null) {
      Header(0, 0, context, empty = true, compact = width < 280)
      return@Column
    }

    Header(view.onlineCount, view.scope.size, context, empty = false, compact = width < 280)
    Spacer(GlanceModifier.height(GAP.dp))

    // A widget can be pointed at screens that later leave the fleet, or at a
    // status nothing currently matches. Both are ordinary states, not errors,
    // and both must say so — a blank card reads as broken.
    if (view.scope.isEmpty()) {
      Notice("These screens are no longer in your fleet")
      return@Column
    }
    if (view.visible.isEmpty()) {
      Notice(
        when (config.status) {
          StatusFilter.OFFLINE -> "All screens online"
          StatusFilter.ONLINE -> "No screens online"
          StatusFilter.ALL -> "No screens yet"
        },
      )
      return@Column
    }
```

Then fix the four remaining references in `Body`, which are, in order:

1. in the labelled branch, `columns = ((snapshot.screens.size + rowsFit - 1) / rowsFit)…`
   becomes `((view.visible.size + rowsFit - 1) / rowsFit)…`
2. in the same branch, `rows = minOf((snapshot.screens.size + columns - 1) / columns, rowsFit)`
   becomes `minOf((view.visible.size + columns - 1) / columns, rowsFit)`
3. in the dense branch, `val shown = minOf(snapshot.screens.size, MAX_DENSE_TILES)`
   becomes `minOf(view.visible.size, MAX_DENSE_TILES)`
4. the two calls at the end become `TileGrid(view, context, columns, rows, rowHeight, dense)`
   and `Footer(view, hidden, dense)`

`view.visible` and not `view.scope` at every one of these: the grid lays out the
tiles it is going to draw, and `+N more` must count within the filtered list.

- [ ] **Step 3: Add the notice composable**

Add below `Header` in `FleetWidget.kt`:

```kotlin
/** A widget with nothing to draw still has something to say. */
@Composable
private fun Notice(message: String) {
  Box(
    modifier = GlanceModifier.fillMaxSize(),
    contentAlignment = Alignment.Center,
  ) {
    Text(
      text = message,
      style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 13.sp),
    )
  }
}
```

- [ ] **Step 4: Change `TileGrid` and `Footer` to take the view**

In `TileGrid`, replace the parameter `snapshot: FleetSnapshot` with
`view: FleetView`, and inside it replace `snapshot.ordered` with `view.ordered`
and `snapshot.screens.size` with `view.visible.size`.

In `Footer`, replace the parameter `snapshot: FleetSnapshot` with
`view: FleetView` and `snapshot.updatedAt` with `view.updatedAt`.

- [ ] **Step 5: Build and install**

```bash
cd apps/mobile/android && ./gradlew :app:assembleDebug \
  && adb install -r app/build/outputs/apk/debug/app-debug.apk
```

Expected: `BUILD SUCCESSFUL` then `Success`. The widget should look exactly as
it did before — every existing widget has no stored settings, so it follows the
whole fleet.

- [ ] **Step 6: Prove the filter works, before any UI exists**

Find a widget id, then write a filter straight into preferences and force a
redraw by opening the app (which pushes a snapshot and calls `updateAll`):

```bash
adb shell dumpsys appwidget | grep -A2 "app.nexiq.widget.FleetWidgetReceiver" | grep "id="
```

Take one id — call it `<ID>` — and write an offline-only filter for it:

```bash
adb shell run-as app.nexiq.mobile sh -c "mkdir -p shared_prefs && cat > shared_prefs/nexiq_widget_config.xml <<'XML'
<?xml version='1.0' encoding='utf-8' standalone='yes' ?>
<map>
    <string name=\"w<ID>.status\">OFFLINE</string>
</map>
XML"
adb shell am force-stop app.nexiq.mobile
adb shell am start -n app.nexiq.mobile/.MainActivity
```

Expected: that widget lists only offline screens while its header still counts
the whole fleet ("4 of 8 online"), and any other widget is unchanged. That
difference between two instances is the whole feature — confirm it on screen
before moving on.

- [ ] **Step 7: Commit**

```bash
git add apps/mobile/modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidget.kt
git commit -m "feat(widget): render each instance through its own settings"
```

---

## Task 4: The configuration screen

**Files:**
- Create: `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetConfigActivity.kt`
- Modify: `modules/nexiq-widget/android/build.gradle`
- Modify: `modules/nexiq-widget/android/src/main/AndroidManifest.xml`
- Modify: `modules/nexiq-widget/android/src/main/res/xml/nexiq_fleet_widget_info.xml`
- Modify: `modules/nexiq-widget/android/src/main/res/values/strings.xml`

**Interfaces:**
- Consumes: `WidgetConfig`, `StatusFilter`, `WidgetConfigStore`, `SnapshotStore`, `FleetWidget`.
- Produces: `app.nexiq.widget.FleetWidgetConfigActivity`, referenced by name from the provider XML.

- [ ] **Step 1: Add the UI dependencies**

In `modules/nexiq-widget/android/build.gradle`, add to `dependencies`:

```groovy
  // The configuration Activity only. Both are already on the app's runtime
  // classpath via @expo/ui, so this adds nothing new to the APK — it puts them
  // on *this module's* compile classpath. The Glance render path must not
  // import material3: see the note above.
  implementation "androidx.compose.material3:material3:1.5.0-alpha17"
  implementation "androidx.activity:activity-compose:1.11.0"
```

`lifecycleScope` is not declared here on purpose: it arrives transitively with
`activity-compose`. If it fails to resolve, add
`androidx.lifecycle:lifecycle-runtime-ktx` at the version already in the graph
rather than a guessed one — find it with:

```bash
cd apps/mobile/android && ./gradlew :app:dependencies --configuration debugRuntimeClasspath | grep lifecycle-runtime-ktx
```

- [ ] **Step 2: Add the screen's copy**

In `modules/nexiq-widget/android/src/main/res/values/strings.xml`, inside
`<resources>`:

```xml
  <string name="nexiq_widget_config_title">Widget settings</string>
  <string name="nexiq_widget_config_status">Show</string>
  <string name="nexiq_widget_config_all">All</string>
  <string name="nexiq_widget_config_online">Online only</string>
  <string name="nexiq_widget_config_offline">Offline only</string>
  <string name="nexiq_widget_config_whole_fleet">Follow the whole fleet</string>
  <string name="nexiq_widget_config_whole_fleet_hint">New screens appear automatically</string>
  <string name="nexiq_widget_config_search">Search screens</string>
  <string name="nexiq_widget_config_empty">Open NEXIQ once to load your screens</string>
  <string name="nexiq_widget_config_save">Save</string>
  <string name="nexiq_widget_config_cancel">Cancel</string>
```

- [ ] **Step 3: Write the Activity**

Create `modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetConfigActivity.kt`:

```kotlin
package app.nexiq.widget

import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch

/**
 * The widget's settings, opened by the launcher when a widget is dropped and
 * again from the widget's own edit affordance.
 *
 * Native rather than a React Native screen: it opens instantly, it still works
 * when the JS bundle or the session is broken, and it lives in this module
 * where `expo prebuild` cannot reach it. It reuses the Material 3 that
 * `@expo/ui` already puts on the classpath, so it costs no new dependency and
 * follows the same dynamic colour as the app.
 */
class FleetWidgetConfigActivity : ComponentActivity() {
  private var appWidgetId = AppWidgetManager.INVALID_APPWIDGET_ID

  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)

    appWidgetId = intent?.extras?.getInt(
      AppWidgetManager.EXTRA_APPWIDGET_ID,
      AppWidgetManager.INVALID_APPWIDGET_ID,
    ) ?: AppWidgetManager.INVALID_APPWIDGET_ID
    if (appWidgetId == AppWidgetManager.INVALID_APPWIDGET_ID) {
      finish()
      return
    }

    // Android's contract: a cancelled configuration means the widget is not
    // placed. This has to be set before anything is drawn — set it late and
    // backing out leaves a ghost widget on the home screen.
    setResult(RESULT_CANCELED, resultIntent())

    val screens = SnapshotStore.read(this)?.screens.orEmpty()
    val initial = WidgetConfigStore.read(this, appWidgetId)

    setContent {
      MaterialTheme(colorScheme = colourScheme()) {
        ConfigScreen(
          screens = screens,
          initial = initial,
          onCancel = { finish() },
          onSave = ::save,
        )
      }
    }
  }

  @Composable
  private fun colourScheme() =
    // Dynamic colour is API 31+; below it the widget's own baseline dark scheme
    // is the honest fallback.
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
      if (isSystemInDarkTheme()) dynamicDarkColorScheme(this) else dynamicLightColorScheme(this)
    } else {
      if (isSystemInDarkTheme()) darkColorScheme() else lightColorScheme()
    }

  private fun resultIntent() =
    Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, appWidgetId)

  private fun save(config: WidgetConfig) {
    WidgetConfigStore.write(this, appWidgetId, config)
    // The id lookup is synchronous; redrawing is what suspends. It has to
    // happen before the result returns, or the launcher shows the previous
    // filter until something else triggers an update.
    lifecycleScope.launch {
      val glanceId = GlanceAppWidgetManager(this@FleetWidgetConfigActivity)
        .getGlanceIdBy(appWidgetId)
      FleetWidget().update(this@FleetWidgetConfigActivity, glanceId)
      setResult(RESULT_OK, resultIntent())
      finish()
    }
  }
}

@Composable
private fun ConfigScreen(
  screens: List<FleetScreen>,
  initial: WidgetConfig,
  onCancel: () -> Unit,
  onSave: (WidgetConfig) -> Unit,
) {
  var status by remember { mutableStateOf(initial.status) }
  var selected by remember { mutableStateOf(initial.ids) }
  var query by remember { mutableStateOf("") }

  val matching = screens.filter { it.name.contains(query, ignoreCase = true) }

  Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
    Column(modifier = Modifier.fillMaxSize().padding(20.dp)) {
      Text(
        text = stringResource(R.string.nexiq_widget_config_title),
        style = MaterialTheme.typography.headlineSmall,
      )

      Text(
        text = stringResource(R.string.nexiq_widget_config_status),
        style = MaterialTheme.typography.labelLarge,
        modifier = Modifier.padding(top = 20.dp, bottom = 8.dp),
      )
      Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        StatusChip(StatusFilter.ALL, R.string.nexiq_widget_config_all, status) { status = it }
        StatusChip(StatusFilter.ONLINE, R.string.nexiq_widget_config_online, status) { status = it }
        StatusChip(StatusFilter.OFFLINE, R.string.nexiq_widget_config_offline, status) { status = it }
      }

      if (screens.isEmpty()) {
        Text(
          text = stringResource(R.string.nexiq_widget_config_empty),
          style = MaterialTheme.typography.bodyMedium,
          color = MaterialTheme.colorScheme.onSurfaceVariant,
          modifier = Modifier.padding(vertical = 24.dp),
        )
      } else {
        OutlinedTextField(
          value = query,
          onValueChange = { query = it },
          label = { Text(stringResource(R.string.nexiq_widget_config_search)) },
          singleLine = true,
          modifier = Modifier.fillMaxWidth().padding(top = 20.dp),
        )

        LazyColumn(modifier = Modifier.weight(1f).padding(top = 8.dp)) {
          item {
            // Ticking this clears the selection, which is what "follow the
            // whole fleet" *is* — there is no separate stored flag to drift
            // out of step with the list below.
            CheckRow(
              checked = selected.isEmpty(),
              title = stringResource(R.string.nexiq_widget_config_whole_fleet),
              subtitle = stringResource(R.string.nexiq_widget_config_whole_fleet_hint),
              onToggle = { selected = emptySet() },
            )
          }
          items(matching, key = { it.id }) { screen ->
            CheckRow(
              checked = screen.id in selected,
              title = screen.name,
              subtitle = if (screen.online) screen.meta else "Offline",
              onToggle = {
                selected =
                  if (screen.id in selected) selected - screen.id else selected + screen.id
              },
            )
          }
        }
      }

      Row(
        modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
        horizontalArrangement = Arrangement.End,
      ) {
        TextButton(onClick = onCancel) {
          Text(stringResource(R.string.nexiq_widget_config_cancel))
        }
        Button(
          onClick = { onSave(WidgetConfig(status = status, ids = selected)) },
          modifier = Modifier.padding(start = 8.dp),
        ) {
          Text(stringResource(R.string.nexiq_widget_config_save))
        }
      }
    }
  }
}

@Composable
private fun StatusChip(
  value: StatusFilter,
  labelRes: Int,
  current: StatusFilter,
  onSelect: (StatusFilter) -> Unit,
) {
  FilterChip(
    selected = current == value,
    onClick = { onSelect(value) },
    label = { Text(stringResource(labelRes)) },
  )
}

@Composable
private fun CheckRow(
  checked: Boolean,
  title: String,
  subtitle: String,
  onToggle: () -> Unit,
) {
  Row(
    modifier = Modifier.fillMaxWidth().clickable(onClick = onToggle).padding(vertical = 4.dp),
    verticalAlignment = Alignment.CenterVertically,
  ) {
    Checkbox(checked = checked, onCheckedChange = { onToggle() })
    Column(modifier = Modifier.padding(start = 4.dp)) {
      Text(text = title, style = MaterialTheme.typography.bodyLarge)
      if (subtitle.isNotEmpty()) {
        Text(
          text = subtitle,
          style = MaterialTheme.typography.bodySmall,
          color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
      }
    }
  }
}
```

- [ ] **Step 4: Declare the Activity**

In `modules/nexiq-widget/android/src/main/AndroidManifest.xml`, inside
`<application>` and after the existing `<receiver>`:

```xml
    <!--
      exported, because the launcher — a different app — is what starts it.
      Android's own configuration contract, so there is no alternative.
    -->
    <activity
      android:name="app.nexiq.widget.FleetWidgetConfigActivity"
      android:label="@string/nexiq_widget_config_title"
      android:theme="@style/Theme.AppCompat.DayNight.NoActionBar"
      android:exported="true">
      <intent-filter>
        <action android:name="android.appwidget.action.APPWIDGET_CONFIGURE" />
      </intent-filter>
    </activity>
```

- [ ] **Step 5: Point the provider at it**

In `modules/nexiq-widget/android/src/main/res/xml/nexiq_fleet_widget_info.xml`,
add two attributes before `android:updatePeriodMillis`:

```xml
  android:configure="app.nexiq.widget.FleetWidgetConfigActivity"
  android:widgetFeatures="reconfigurable"
```

`reconfigurable` alone, deliberately: adding `configuration_optional` would let
Android place the widget without ever opening settings, and the decision here
is that dropping a widget opens settings immediately.

- [ ] **Step 6: Build and install**

```bash
cd apps/mobile/android && ./gradlew :app:assembleDebug \
  && adb install -r app/build/outputs/apk/debug/app-debug.apk
```

Expected: `BUILD SUCCESSFUL` then `Success`.

If the build fails on `@style/Theme.AppCompat.DayNight.NoActionBar`, the app
does not carry AppCompat; use `android:theme="@android:style/Theme.DeviceDefault.Light.NoActionBar"`
instead and note the change.

- [ ] **Step 7: Verify the result contract by hand**

On the device:

1. Drop a new NEXIQ widget. The settings screen must open immediately.
2. Press Back without saving. **No widget may appear on the home screen.**
3. Drop another, tick two screens, Save. The widget must show exactly those
   two, and its header must count those two ("1 of 2 online").
4. Long-press that widget and re-open its settings. The two screens must
   already be ticked and the status chip must show what was saved.

- [ ] **Step 8: Commit**

```bash
git add apps/mobile/modules/nexiq-widget/android/build.gradle \
        apps/mobile/modules/nexiq-widget/android/src/main/java/app/nexiq/widget/FleetWidgetConfigActivity.kt \
        apps/mobile/modules/nexiq-widget/android/src/main/AndroidManifest.xml \
        apps/mobile/modules/nexiq-widget/android/src/main/res/xml/nexiq_fleet_widget_info.xml \
        apps/mobile/modules/nexiq-widget/android/src/main/res/values/strings.xml
git commit -m "feat(widget): add a configuration screen for each widget instance"
```

---

## Task 5: Prove the whole thing, and write it down

**Files:**
- Modify: `AGENTS.md`

- [ ] **Step 1: Two widgets, two configurations**

Place two widgets side by side. Configure one as "offline only, follow the
whole fleet" and the other as an explicit pick of two screens. Both must render
differently at the same time. Nothing else demonstrates that the state is
per instance rather than global — if they match, the `appWidgetId` is not
reaching the render path.

- [ ] **Step 2: Deleted widgets forget their settings**

Note the configured widget's id from `adb shell dumpsys appwidget | grep -A2 FleetWidgetReceiver`,
remove that widget from the home screen, then:

```bash
adb shell run-as app.nexiq.mobile cat shared_prefs/nexiq_widget_config.xml
```

Expected: no `w<ID>.status` or `w<ID>.ids` entries remain for the removed
widget, while the other widget's entries are untouched.

- [ ] **Step 3: The empty states**

With every screen online, configure a widget as "Offline only". Expected: the
card reads "All screens online" rather than showing a blank grid.

- [ ] **Step 4: The unit tests still pass**

```bash
cd apps/mobile/android && ./gradlew :nexiq-widget:testDebugUnitTest
```

Expected: `BUILD SUCCESSFUL`, 13 tests.

- [ ] **Step 5: A clean prebuild still produces all of this**

```bash
cd apps/mobile && npx expo prebuild -p android --clean --no-install \
  && cd android && ./gradlew :app:assembleDebug
```

Expected: `BUILD SUCCESSFUL`, and the widget — now including its configuration
Activity — still present. This is the same proof the module rests on: nothing
native may live in the generated `android/`.

If `--clean` fails with `EBUSY`, a process is holding `android/` open. A stale
`npx expo run:android` is the usual culprit; stop it and the Gradle daemon
(`./gradlew --stop`) and retry.

- [ ] **Step 6: Document it**

In `AGENTS.md`, in the "Home-screen widget" section, add after the "Colour"
subsection:

```markdown
### Per-widget settings

Each instance has its own status filter and optional set of screens, written by
`FleetWidgetConfigActivity` and stored in `SharedPreferences` keyed by
`appWidgetId`. An empty selection means "follow the whole fleet", so an
unconfigured widget behaves exactly as it always did and picks up new screens.

Two rules that are not obvious:

- **`onDeleted` must clear the entry.** Android recycles `appWidgetId`s, so a
  surviving entry hands the next widget a previous widget's filter.
- **The header counts the widget's scope, not its tiles.** An online-only
  widget reads "4 of 8 online" and lists four. Counting the tiles makes it read
  "4 of 4 online" forever.

The configuration screen is Compose Material 3 — the same `material3` that
`@expo/ui` already resolves — but the Glance render path must never import it.
Keep the Activity on stable API only (`FilterChip`, `OutlinedTextField`,
`Checkbox`); the pinned version is an alpha chosen by `@expo/ui`.
```

- [ ] **Step 7: Commit**

```bash
git add apps/mobile/AGENTS.md
git commit -m "docs: record the widget's per-instance settings"
```
