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
