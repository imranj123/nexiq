package app.nexiq.widget

import android.content.Context
import androidx.glance.GlanceId
import androidx.glance.action.ActionParameters
import androidx.glance.appwidget.action.ActionCallback

/**
 * The widget's refresh button.
 *
 * `GlanceAppWidgetReceiver` wraps this in `goAsync`, so there is real time here
 * to do work — which is where the cloud fetch will go. Today it re-reads the
 * snapshot the app last wrote and redraws, so the button is honest about the
 * data it has rather than pretending to reach the network.
 *
 * There is no spinner, and that is a limitation rather than a choice: a widget
 * cannot animate its own icon. Four mechanisms were tried — `animated-rotate`
 * on an Image, a ProgressBar driving that drawable, a twelve-frame
 * AnimationDrawable, and Glance's CircularProgressIndicator. Only the last
 * moves, and it draws a generic ring rather than this glyph. The timestamp in
 * the footer is what reports that a refresh happened.
 */
class RefreshAction : ActionCallback {
  override suspend fun onAction(
    context: Context,
    glanceId: GlanceId,
    parameters: ActionParameters,
  ) {
    FleetWidget().update(context, glanceId)
  }
}
