package app.nexiq.widget

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.core.stringSetPreferencesKey
import androidx.glance.GlanceId
import androidx.glance.appwidget.state.updateAppWidgetState

/**
 * Per-instance widget settings, held in Glance's own state store.
 *
 * This used to be a `SharedPreferences` file keyed by `appWidgetId`, which was
 * simpler to inspect but wrong in a way that showed: a Glance *session* watches
 * its own state and nothing else, so settings kept outside it were only noticed
 * when a session happened to start. A change could therefore apply at once, or
 * not until the session timed out some thirty seconds later, or not until the
 * refresh button started a new one.
 *
 * Glance state also removes a hazard rather than managing it. It is keyed by
 * `GlanceId` and deleted with the widget by `GlanceAppWidgetReceiver`, so the
 * recycled-`appWidgetId` problem — a new widget inheriting a deleted one's
 * filter — cannot arise, and there is no cleanup of ours to forget.
 */
object WidgetConfigState {
  val STATUS = stringPreferencesKey("status")
  val IDS = stringSetPreferencesKey("ids")

  /** Stored preferences to settings, tolerating anything unrecognised. */
  fun from(prefs: Preferences) = WidgetConfig(
    status = StatusFilter.entries.firstOrNull { it.name == prefs[STATUS] } ?: StatusFilter.ALL,
    ids = prefs[IDS] ?: emptySet(),
  )

  suspend fun write(context: Context, glanceId: GlanceId, config: WidgetConfig) {
    updateAppWidgetState(context, glanceId) { prefs ->
      prefs[STATUS] = config.status.name
      prefs[IDS] = config.ids
    }
  }
}
