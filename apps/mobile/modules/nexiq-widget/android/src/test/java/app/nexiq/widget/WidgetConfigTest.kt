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
