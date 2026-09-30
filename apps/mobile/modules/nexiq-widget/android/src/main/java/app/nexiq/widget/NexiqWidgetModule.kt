package app.nexiq.widget

import androidx.glance.appwidget.updateAll
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * The JS side of the widget.
 *
 * A widget runs in the launcher's process with no bridge, so anything it shows
 * has to be handed over here and persisted natively. The app already holds the
 * fleet whenever it is open, so pushing a snapshot from there keeps the widget
 * current at no extra network cost.
 */
class NexiqWidgetModule : Module() {
  private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

  override fun definition() = ModuleDefinition {
    Name("NexiqWidget")

    Function("setSnapshot") { json: String ->
      val context = appContext.reactContext ?: return@Function
      SnapshotStore.write(context, json)
      // updateAll is a suspend call; the widget is global, so every instance
      // redraws from the one snapshot.
      scope.launch { FleetWidget().updateAll(context) }
    }
  }
}
