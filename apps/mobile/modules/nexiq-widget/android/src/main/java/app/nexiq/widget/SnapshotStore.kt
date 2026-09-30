package app.nexiq.widget

import android.content.Context
import org.json.JSONObject

/** One screen, flattened to exactly what the widget draws. */
data class FleetScreen(
  val id: String,
  val name: String,
  val online: Boolean,
  val meta: String,
)

data class FleetSnapshot(
  val screens: List<FleetScreen>,
  val updatedAt: Long,
) {
  val onlineCount: Int get() = screens.count { it.online }

  /**
   * Offline first. The whole point of the widget is the screen that needs
   * attention, so it must never be the one pushed off the bottom.
   */
  val ordered: List<FleetScreen> get() = screens.sortedBy { it.online }
}

/**
 * The fleet as the app last saw it.
 *
 * Deliberately a plain file, separate from anything secret: this is written on
 * every refresh and read on every render, and it is global to the app rather
 * than per-widget — Glance's own state is keyed by `GlanceId`, which is the
 * wrong shape for a fleet that every instance shows the same view of.
 */
object SnapshotStore {
  private const val FILE = "nexiq_widget_snapshot.json"

  fun write(context: Context, json: String) {
    context.getFileStreamPath(FILE).writeText(json)
  }

  fun read(context: Context): FleetSnapshot? {
    val file = context.getFileStreamPath(FILE)
    if (!file.exists()) return null
    return runCatching {
      val root = JSONObject(file.readText())
      val array = root.optJSONArray("devices") ?: return@runCatching null
      val screens = (0 until array.length()).map { i ->
        val item = array.getJSONObject(i)
        FleetScreen(
          id = item.optString("id"),
          name = item.optString("name"),
          online = item.optBoolean("online"),
          meta = item.optString("meta"),
        )
      }
      FleetSnapshot(screens, root.optLong("updatedAt"))
    }.getOrNull()
  }
}
