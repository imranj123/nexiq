package app.nexiq.widget

import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetReceiver

/**
 * The manifest entry point. Everything else hangs off [FleetWidget].
 *
 * No `onDeleted` cleanup: settings live in Glance's own state store, which
 * `GlanceAppWidgetReceiver` deletes along with the widget. Keying them by
 * `appWidgetId` in our own preferences is what used to need that hook, because
 * Android recycles those ids.
 */
class FleetWidgetReceiver : GlanceAppWidgetReceiver() {
  override val glanceAppWidget: GlanceAppWidget = FleetWidget()
}
