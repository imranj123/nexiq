package app.nexiq.widget

import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.runtime.Composable
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.glance.ColorFilter
import androidx.glance.GlanceId
import androidx.glance.GlanceModifier
import androidx.glance.GlanceTheme
import androidx.glance.Image
import androidx.glance.ImageProvider
import androidx.glance.LocalContext
import androidx.glance.LocalGlanceId
import androidx.glance.LocalSize
import androidx.glance.action.clickable
import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.glance.appwidget.SizeMode
import androidx.glance.appwidget.action.actionRunCallback
import androidx.glance.appwidget.cornerRadius
import androidx.glance.appwidget.action.actionStartActivity
import androidx.glance.appwidget.provideContent
import androidx.glance.currentState
import androidx.glance.state.GlanceStateDefinition
import androidx.glance.state.PreferencesGlanceStateDefinition
import androidx.datastore.preferences.core.Preferences
import androidx.glance.background
import androidx.glance.layout.Alignment
import androidx.glance.layout.Box
import androidx.glance.layout.Column
import androidx.glance.layout.Row
import androidx.glance.layout.Spacer
import androidx.glance.layout.fillMaxHeight
import androidx.glance.layout.fillMaxSize
import androidx.glance.layout.fillMaxWidth
import androidx.glance.layout.height
import androidx.glance.layout.padding
import androidx.glance.layout.width
import androidx.glance.text.FontWeight
import androidx.glance.text.Text
import androidx.glance.text.TextAlign
import androidx.glance.text.TextStyle

/**
 * Live screens take the wallpaper's accent (`primaryContainer`), offline ones a
 * neutral (`surfaceVariant`). The app keeps a fixed green for online precisely
 * so an offline screen can never read as fine on a green wallpaper — that
 * concern does not transfer here, because the contrast a widget tile carries is
 * accent-against-neutral rather than hue. Both roles move together with the
 * wallpaper, so the pairing survives every theme.
 *
 * A hand-picked grey was tried for offline first and landed within a shade of
 * `widgetBackground`, dissolving the tiles into the card; a theme role is
 * guaranteed to sit a step off the background at every wallpaper.
 */
@Composable
private fun tileFill(online: Boolean) =
  if (online) GlanceTheme.colors.primaryContainer else GlanceTheme.colors.surfaceVariant

@Composable
private fun tileInk(online: Boolean) =
  if (online) GlanceTheme.colors.onPrimaryContainer else GlanceTheme.colors.onSurfaceVariant

private const val PADDING = 12
private const val GAP = 6

/**
 * The narrowest a tile can be and still hold a name. Below it the label is
 * truncated to "Kitche…", which tells an operator nothing — measured against
 * this launcher, which reports 179x198 for a 2x2 and 373x406 for a 4x4.
 */
private const val LABEL_TILE_WIDTH = 104

/** A dense tile carries one 20dp icon, so this is the icon plus its breathing room. */
private const val DENSE_TILE_WIDTH = 40

// Both are reserved by the row-height arithmetic below *and* applied to the
// rows themselves, so the grid can never be handed space the header and footer
// are actually using — the symptom of that mismatch was the refresh icon
// getting cut in half by the bottom of the card.
private const val HEADER_HEIGHT = 28
private const val FOOTER_HEIGHT = 28

/**
 * A labelled tile shorter than this clips its second line; taller reads as a
 * slab. 68 is the real floor — 20dp of padding, a 16dp icon, and two lines at
 * 12sp and 10sp — and the slack matters: at 74 a 4x4 fitted four rows against
 * its true height but only three against its (deliberately conservative) size
 * bucket, which silently dropped the whole widget to the icon grid.
 */
private const val TILE_MIN = 68
private const val TILE_MAX = 92

/**
 * Dense tiles carry only an icon, so they need room for nothing else — and
 * they share the labelled ceiling so a dense grid still fills its widget
 * rather than stacking short tiles above a dead band.
 */
private const val DENSE_TILE_MIN = 30
private const val DENSE_TILE_MAX = TILE_MAX

/**
 * Keeps the RemoteViews tree inside the Binder transaction limit, and keeps
 * tiles legible — past this the grid is a wall of unreadable slivers.
 */
private const val MAX_ROWS = 4
private const val MAX_DENSE_COLUMNS = 5

/** The icon grid reads as a glance; past this it is just squares to count. */
private const val MAX_DENSE_TILES = 6

/**
 * Every shape the widget can be asked to draw.
 *
 * These must sit *under* the sizes the launcher actually reports, because
 * Glance picks the largest declared size that fits inside the widget and falls
 * back to the smallest when none does. This launcher reports 179x198 for a 2x2
 * and 373x406 for a 4x4 — so a cell is ~97dp wide and ~104dp tall — and a
 * bucket of 180 would miss the 2x2 by a single dp and drop it to the floor
 * layout. Hence 170/270/360 against 190/290/390: the widest and tallest values
 * that still clear 2, 3 and 4 cells.
 *
 * The grid is then computed against a box up to ~10dp smaller than the real
 * one, which can leave a few dp unused but can never overflow.
 */
private val SIZES = listOf(170, 270, 360).flatMap { w ->
  listOf(190, 290, 390).map { h -> DpSize(w.dp, h.dp) }
}.toSet()

class FleetWidget : GlanceAppWidget() {
  /**
   * Responsive, not Exact.
   *
   * Exact reports the true dp, which is the better input to the arithmetic
   * below — but it only produces a layout *after* a resize commits. While the
   * handles are being dragged the launcher has nothing else to show, so it
   * stretches and crops the layout it already has: tiles shrink, the ones past
   * the old width vanish, and the real layout only appears when you let go.
   * That is exactly the "preview is wrong while resizing" behaviour.
   *
   * Responsive builds every layout up front and hands the launcher the whole
   * set, so dragging swaps between finished layouts instantly. The cost is that
   * `LocalSize` now reports the matched bucket rather than the true size, so
   * the grid is computed against a slightly conservative box — it can leave a
   * few dp unused, but it can never overflow.
   */
  override val sizeMode = SizeMode.Responsive(SIZES)

  /**
   * Settings live in Glance's own per-widget state.
   *
   * That is what makes a saved change appear at once. A session watches its
   * state and nothing else, so settings held in our own preferences were only
   * picked up when a session happened to start — which is why a change applied
   * immediately, or thirty seconds later when the session timed out, or only
   * after the refresh button started a new one.
   */
  override val stateDefinition: GlanceStateDefinition<*> = PreferencesGlanceStateDefinition

  override suspend fun provideGlance(context: Context, id: GlanceId) {
    provideContent {
      // Both reads happen inside the composition, never in the prologue
      // above: `provideGlance` runs once per session, and a recomposition
      // re-runs only this lambda. Anything read outside it is pinned to
      // whatever it was when the session started.
      //
      // `currentState` is the settings, and reading it here is also what
      // *subscribes* the session to them, so writing new settings recomposes
      // this immediately instead of waiting for the session to end.
      val local = LocalContext.current
      val appWidgetId = GlanceAppWidgetManager(local).getAppWidgetId(LocalGlanceId.current)
      val config = WidgetConfigState.from(currentState<Preferences>())
      val snapshot = SnapshotStore.read(local)

      // No-argument GlanceTheme takes the platform's dynamic colours on Android
      // 12+, so the widget follows the wallpaper as the app's palette does.
      GlanceTheme {
        Body(view = snapshot?.view(config), config = config)
      }
    }
  }
}

private fun openApp(context: Context, path: String): Intent =
  Intent(Intent.ACTION_VIEW, Uri.parse("nexiq://" + path)).apply {
    // Explicit package: Android 14 restricts implicit intents fired from a
    // PendingIntent. The varying data URI is also what keeps per-tile
    // PendingIntents distinct, since extras are ignored for equality.
    setPackage(context.packageName)
    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
  }

@Composable
private fun Body(view: FleetView?, config: WidgetConfig) {
  val context = LocalContext.current
  val size = LocalSize.current
  val width = size.width.value.toInt()
  val height = size.height.value.toInt()

  Column(
    modifier = GlanceModifier
      .fillMaxSize()
      .background(GlanceTheme.colors.widgetBackground)
      .padding(PADDING.dp),
  ) {
    // Nothing to count and nothing to list: the mark carries the card on its
    // own rather than leaving a card that looks like it failed to draw.
    if (view == null) {
      EmptyState("Open NEXIQ to sign in", context)
      return@Column
    }
    if (view.scope.isEmpty() && config.ids.isEmpty()) {
      EmptyState("No screens added yet", context)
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

    val inner = width - PADDING * 2
    val available = height - PADDING * 2 - HEADER_HEIGHT - GAP * 2 - FOOTER_HEIGHT

    // Labels are dropped for one reason only: the tile is too narrow to hold
    // one. Never because the fleet is large — running out of room means
    // showing fewer screens and counting the rest in the footer, which is what
    // shrinking a labelled widget should do. Deciding this from capacity
    // instead made a widget lose every label the moment it was dragged shorter.
    val labelColumns = (inner + GAP) / (LABEL_TILE_WIDTH + GAP)
    val dense = labelColumns < 2

    val tileMin = if (dense) DENSE_TILE_MIN else TILE_MIN
    val tileMax = if (dense) DENSE_TILE_MAX else TILE_MAX
    val rowsFit = ((available + GAP) / (tileMin + GAP)).coerceIn(1, MAX_ROWS)

    val columns: Int
    val rows: Int
    if (dense) {
      // The icon grid is a glance, not an inventory: past a handful of
      // identical squares nobody counts them, so it stops at MAX_DENSE_TILES
      // and the footer carries the remainder.
      // Pick the arrangement whose tiles come out closest to square, rather
      // than always taking the most columns that fit: the same six icons want
      // 3x2 on a square widget and 2x3 on a tall one, and maximising columns
      // gets the tall case badly wrong.
      val widest = ((inner + GAP) / (DENSE_TILE_WIDTH + GAP)).coerceIn(1, MAX_DENSE_COLUMNS)
      val shown = minOf(view.visible.size, MAX_DENSE_TILES)
      columns = (1..widest)
        .filter { c -> (shown + c - 1) / c <= rowsFit }
        .minByOrNull { c ->
          val r = (shown + c - 1) / c
          Math.abs((inner - (c - 1) * GAP) / c - (available - (r - 1) * GAP) / r)
        } ?: widest
      rows = ((shown + columns - 1) / columns).coerceIn(1, rowsFit)
    } else {
      // Columns follow the shape of the space, not a fixed guess: a tall
      // widget showing eight screens fills better as 2x4 than 4x2, and wider
      // tiles stop every name truncating to "Lobby L...".
      columns = ((view.visible.size + rowsFit - 1) / rowsFit).coerceIn(1, labelColumns)
      rows = minOf((view.visible.size + columns - 1) / columns, rowsFit)
    }
    val rowHeight = ((available - (rows - 1) * GAP) / rows).coerceIn(tileMin, tileMax)

    val hidden = TileGrid(view, context, columns, rows, rowHeight, dense)
    Spacer(GlanceModifier.defaultWeight())
    Footer(view, hidden, dense)
  }
}

/** The count, and the way into the app. */
@Composable
private fun Header(count: Int, total: Int, context: Context, empty: Boolean, compact: Boolean) {
  Row(
    modifier = GlanceModifier
      .fillMaxWidth()
      .height(HEADER_HEIGHT.dp)
      .clickable(actionStartActivity(openApp(context, "/"))),
    verticalAlignment = Alignment.CenterVertically,
  ) {
    if (empty) {
      Text(
        text = "Open NEXIQ to sign in",
        style = TextStyle(
          color = GlanceTheme.colors.onSurfaceVariant,
          fontSize = 13.sp,
        ),
      )
      return@Row
    }
    Image(
      provider = ImageProvider(R.drawable.nexiq_widget_mark),
      contentDescription = null,
      modifier = GlanceModifier.width(26.dp).height(26.dp),
      colorFilter = ColorFilter.tint(GlanceTheme.colors.onSurface),
    )
    Spacer(GlanceModifier.width(7.dp))
    Text(
      text = "" + count,
      style = TextStyle(
        color = GlanceTheme.colors.onSurface,
        fontSize = 20.sp,
        fontWeight = FontWeight.Bold,
      ),
    )
    Text(
      text = if (compact) " / " + total + " online" else " of " + total + " screens online",
      style = TextStyle(
        color = GlanceTheme.colors.onSurfaceVariant,
        fontSize = 13.sp,
      ),
    )
  }
}

/**
 * The whole card when there is no fleet to draw: the mark as a watermark, the
 * reason under it, and a tap into the app.
 *
 * The mark is tinted `outline` rather than given an alpha — it is the dimmest
 * role Glance exposes (there is no `outlineVariant` in its palette), so it reads as a watermark at every wallpaper
 * instead of being a fixed translucent white that disappears on a light one.
 */
@Composable
private fun EmptyState(message: String, context: Context) {
  Column(
    modifier = GlanceModifier
      .fillMaxSize()
      .clickable(actionStartActivity(openApp(context, "/"))),
    verticalAlignment = Alignment.Vertical.CenterVertically,
    horizontalAlignment = Alignment.Horizontal.CenterHorizontally,
  ) {
    Image(
      provider = ImageProvider(R.drawable.nexiq_widget_mark),
      contentDescription = null,
      modifier = GlanceModifier.width(48.dp).height(48.dp),
      colorFilter = ColorFilter.tint(GlanceTheme.colors.outline),
    )
    Spacer(GlanceModifier.height(10.dp))
    Text(
      text = message,
      maxLines = 2,
      style = TextStyle(
        color = GlanceTheme.colors.onSurfaceVariant,
        fontSize = 13.sp,
        textAlign = TextAlign.Center,
      ),
    )
  }
}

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

/**
 * The fleet as a wall of labelled tiles. Returns how many screens did not fit.
 *
 * Rows and tiles take their size from weights rather than arithmetic, so the
 * grid fills whatever space the launcher actually gave the widget.
 */
@Composable
private fun TileGrid(
  view: FleetView,
  context: Context,
  columns: Int,
  rowCount: Int,
  rowHeight: Int,
  dense: Boolean,
): Int {
  val shown = view.ordered.take(columns * rowCount)
  val rows = shown.chunked(columns)

  Column(modifier = GlanceModifier.fillMaxWidth()) {
    rows.forEachIndexed { rowIndex, rowScreens ->
      Row(modifier = GlanceModifier.fillMaxWidth().height(rowHeight.dp)) {
        rowScreens.forEachIndexed { columnIndex, screen ->
          ScreenTile(screen, context, GlanceModifier.defaultWeight(), dense)
          if (columnIndex < rowScreens.size - 1) Spacer(GlanceModifier.width(GAP.dp))
        }
        // Keep the last row's tiles the same width as every other row's,
        // rather than letting two tiles stretch across four columns.
        repeat(columns - rowScreens.size) {
          Spacer(GlanceModifier.width(GAP.dp))
          Spacer(GlanceModifier.defaultWeight())
        }
      }
      if (rowIndex < rows.size - 1) Spacer(GlanceModifier.height(GAP.dp))
    }
  }
  return view.visible.size - shown.size
}

/**
 * One screen: status, name, and what it is playing — the same three things the
 * Fleet list shows, in the space of a tile.
 *
 * `dense` drops both labels. That is not a degradation: at 2x2 a tile is ~54dp
 * of text width, so every name came out as "Kitche…" and told the operator
 * nothing. Colour and count carry the same message in the space that exists,
 * and the name still reaches TalkBack through the content description.
 */
@Composable
private fun ScreenTile(
  screen: FleetScreen,
  context: Context,
  fill: GlanceModifier,
  dense: Boolean,
) {
  val ink = tileInk(screen.online)
  val surface = fill
    .fillMaxHeight()
    .background(
      imageProvider = ImageProvider(R.drawable.nexiq_widget_card_single),
      colorFilter = ColorFilter.tint(tileFill(screen.online)),
    )
    .clickable(actionStartActivity(openApp(context, "/device/" + screen.id)))

  if (dense) {
    Box(modifier = surface, contentAlignment = Alignment.Center) {
      Image(
        provider = ImageProvider(R.drawable.nexiq_widget_screen),
        contentDescription = screen.name + ", " + (if (screen.online) screen.meta else "offline"),
        modifier = GlanceModifier.width(20.dp).height(20.dp),
        colorFilter = ColorFilter.tint(ink),
      )
    }
    return
  }

  Column(modifier = surface.padding(10.dp)) {
    Image(
      provider = ImageProvider(R.drawable.nexiq_widget_screen),
      contentDescription = null,
      modifier = GlanceModifier.width(16.dp).height(16.dp),
      colorFilter = ColorFilter.tint(ink),
    )
    Spacer(GlanceModifier.defaultWeight())
    Text(
      text = screen.name,
      maxLines = 1,
      style = TextStyle(color = ink, fontSize = 12.sp, fontWeight = FontWeight.Medium),
    )
    Text(
      text = if (screen.online) screen.meta else "Offline",
      maxLines = 1,
      style = TextStyle(color = ink, fontSize = 10.sp),
    )
  }
}

/** When the snapshot is from, so stale never passes for live. */
@Composable
private fun Footer(view: FleetView, hidden: Int, dense: Boolean) {
  val minutes = ((System.currentTimeMillis() - view.updatedAt) / 60000L).toInt()
  val stamp = when {
    view.updatedAt <= 0L -> if (dense) "—" else "not synced yet"
    minutes < 1 -> if (dense) "just now" else "updated just now"
    minutes < 60 -> (if (dense) "" else "updated ") + minutes + "m ago"
    else -> (if (dense) "" else "updated ") + (minutes / 60) + "h ago"
  }
  // An explicit height: the row is what the grid arithmetic reserved space
  // for, and letting it size itself is what let the icon spill past the card.
  Row(
    modifier = GlanceModifier.fillMaxWidth().height(FOOTER_HEIGHT.dp),
    verticalAlignment = Alignment.CenterVertically,
  ) {
    // `cornerRadius` is what rounds the press highlight. Glance inserts its
    // own ripple for a clickable element and moves any background image into a
    // separate view behind it, so a ripple drawable supplied as the background
    // never becomes the view's background and the flash stays square. Outline
    // clipping is applied to the view Glance ripples, so it clips the ripple.
    // API 31+; below that the highlight is square and the button still works.
    Box(
      modifier = GlanceModifier
        .width(FOOTER_HEIGHT.dp)
        .height(FOOTER_HEIGHT.dp)
        .cornerRadius((FOOTER_HEIGHT / 2).dp)
        .background(
          imageProvider = ImageProvider(R.drawable.nexiq_widget_circle),
          colorFilter = ColorFilter.tint(GlanceTheme.colors.surfaceVariant),
        )
        .clickable(actionRunCallback<RefreshAction>()),
      contentAlignment = Alignment.Center,
    ) {
      Image(
        provider = ImageProvider(R.drawable.nexiq_widget_refresh),
        contentDescription = "Refresh",
        modifier = GlanceModifier.width(16.dp).height(16.dp),
        colorFilter = ColorFilter.tint(GlanceTheme.colors.onSurfaceVariant),
      )
    }
    Spacer(GlanceModifier.width(8.dp))
    Text(
      text = when {
        hidden <= 0 -> stamp
        dense -> stamp + "  ·  +" + hidden
        else -> stamp + "  ·  +" + hidden + " more"
      },
      maxLines = 1,
      style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 10.sp),
    )
  }
}
