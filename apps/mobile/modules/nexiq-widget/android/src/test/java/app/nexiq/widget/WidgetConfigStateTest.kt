package app.nexiq.widget

import androidx.datastore.preferences.core.mutablePreferencesOf
import org.junit.Assert.assertEquals
import org.junit.Test

class WidgetConfigStateTest {
  @Test
  fun `absent settings mean following the whole fleet`() {
    val config = WidgetConfigState.from(mutablePreferencesOf())
    assertEquals(StatusFilter.ALL, config.status)
    assertEquals(emptySet<String>(), config.ids)
  }

  @Test
  fun `a stored status round-trips`() {
    val prefs = mutablePreferencesOf(
      WidgetConfigState.STATUS to StatusFilter.OFFLINE.name,
    )
    assertEquals(StatusFilter.OFFLINE, WidgetConfigState.from(prefs).status)
  }

  @Test
  fun `an unrecognised status falls back rather than throwing`() {
    // A downgrade, or a filter removed in a later version, must not crash the
    // widget — it renders the whole fleet instead.
    val prefs = mutablePreferencesOf(WidgetConfigState.STATUS to "WHAT")
    assertEquals(StatusFilter.ALL, WidgetConfigState.from(prefs).status)
  }

  @Test
  fun `stored ids are carried through`() {
    val prefs = mutablePreferencesOf(WidgetConfigState.IDS to setOf("a", "b"))
    assertEquals(setOf("a", "b"), WidgetConfigState.from(prefs).ids)
  }
}
