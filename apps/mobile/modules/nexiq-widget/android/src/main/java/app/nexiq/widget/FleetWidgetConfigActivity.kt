package app.nexiq.widget

import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonGroupDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.ToggleButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.glance.appwidget.state.getAppWidgetState
import androidx.glance.state.PreferencesGlanceStateDefinition
import androidx.datastore.preferences.core.Preferences
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * The widget's settings, opened by the launcher when a widget is dropped and
 * again from the widget's own edit affordance.
 *
 * Native rather than a React Native screen: it opens instantly, it still works
 * when the JS bundle or the session is broken, and it lives in this module
 * where `expo prebuild` cannot reach it. It reuses the Material 3 that
 * `@expo/ui` already puts on the classpath, so it costs no new dependency and
 * follows the same dynamic colour as the app.
 *
 * Every Expressive component here is an opt-in experimental API in this version
 * of Material 3, which is a version `@expo/ui` chooses. That is an accepted
 * risk: a bump breaks this file's *compile*, which is loud and local — unlike
 * pulling material3 into the Glance render path, which fails at draw time as a
 * grey "Problem loading widget" box.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
class FleetWidgetConfigActivity : ComponentActivity() {
  private var appWidgetId = AppWidgetManager.INVALID_APPWIDGET_ID

  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    // Transparent bars explicitly: the default edge-to-edge call applies a
    // scrim to the status and navigation bars, which on a translucent Activity
    // paints a black strip across the top instead of letting the home screen
    // show through.
    val clear = SystemBarStyle.auto(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT)
    enableEdgeToEdge(statusBarStyle = clear, navigationBarStyle = clear)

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
    // backing out leaves a ghost widget on the home screen. Dismissing the
    // sheet by any route therefore lands here, which is what makes swipe-down
    // and Back behave the same as Cancel.
    setResult(RESULT_CANCELED, resultIntent())

    val screens = SnapshotStore.read(this)?.screens.orEmpty()

    setContent {
      MaterialTheme(colorScheme = colourScheme()) {
        val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
        val scope = rememberCoroutineScope()
        var saving by remember { mutableStateOf(false) }

        // Glance state is read with a suspend call, so the current settings
        // arrive a frame or two after the sheet does. Until they land the sheet
        // waits rather than rendering defaults it would then have to correct —
        // a checkbox that ticks itself a moment after opening looks like a bug.
        var initial by remember { mutableStateOf<WidgetConfig?>(null) }
        LaunchedEffect(appWidgetId) {
          initial = WidgetConfigState.from(
            getAppWidgetState(
              context = this@FleetWidgetConfigActivity,
              definition = PreferencesGlanceStateDefinition,
              glanceId = glanceId(),
            ),
          )
        }

        ModalBottomSheet(
          // Not dismissable while saving: closing the sheet is the signal that
          // the widget has actually changed, so it must not close early.
          onDismissRequest = { if (!saving) finish() },
          sheetState = sheetState,
          // No scrim. Its alpha is tied to the sheet's travel, so the grey
          // climbed the screen behind the sheet as it rose — and what sits
          // behind here is the operator's home screen and the very widget
          // being configured, which is worth seeing undimmed. Taps outside
          // still dismiss: the scrim layer stays for input, it just draws
          // nothing.
          scrimColor = Color.Transparent,
        ) {
          val loaded = initial
          if (loaded == null) {
            LoadingSheet()
            return@ModalBottomSheet
          }
          ConfigSheet(
            screens = screens,
            initial = loaded,
            saving = saving,
            onCancel = { scope.launch { sheetState.hide(); finish() } },
            onSave = { config ->
              saving = true
              scope.launch {
                // Off the main thread. `rememberCoroutineScope` runs on Main,
                // and Glance composes every declared size into RemoteViews
                // during `update()` — doing that on Main blocks the frame that
                // would have drawn the loading indicator, so the sheet froze
                // silently instead of showing progress.
                withContext(Dispatchers.Default) { saveAndUpdate(config) }
                setResult(RESULT_OK, resultIntent())
                sheetState.hide()
                finish()
              }
            },
          )
        }
      }
    }
  }

  @Composable
  private fun colourScheme(): ColorScheme {
    val dark = isSystemInDarkTheme()
    // Dynamic colour is API 31+; below it the baseline scheme is the honest
    // fallback.
    return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
      if (dark) dynamicDarkColorScheme(this) else dynamicLightColorScheme(this)
    } else {
      if (dark) darkColorScheme() else lightColorScheme()
    }
  }

  private suspend fun glanceId() =
    GlanceAppWidgetManager(this).getGlanceIdBy(appWidgetId)

  private fun resultIntent() =
    Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, appWidgetId)

  /**
   * Write the settings and wait for the widget to actually redraw.
   *
   * The waiting is the point. Glance hands new RemoteViews to the launcher
   * through a background session that can take several seconds; returning as
   * soon as the settings were written closed the sheet while the old widget
   * was still on screen, which reads exactly like the save was ignored.
   */
  private suspend fun saveAndUpdate(config: WidgetConfig) {
    val glanceId = glanceId()
    // Writing Glance state is what the running session is subscribed to, so
    // this is the part that makes the widget change promptly. The update call
    // still follows it, for the case where no session is running at all.
    WidgetConfigState.write(this, glanceId, config)
    FleetWidget().update(this, glanceId)
  }
}

/** Shown for the moment it takes to read this widget's saved settings. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun LoadingSheet() {
  Row(
    modifier = Modifier.fillMaxWidth().padding(vertical = 48.dp),
    horizontalArrangement = Arrangement.Center,
  ) {
    LoadingIndicator()
  }
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun ConfigSheet(
  screens: List<FleetScreen>,
  initial: WidgetConfig,
  saving: Boolean,
  onCancel: () -> Unit,
  onSave: (WidgetConfig) -> Unit,
) {
  var status by remember { mutableStateOf(initial.status) }
  var selected by remember { mutableStateOf(initial.ids) }
  var query by remember { mutableStateOf("") }

  val matching = screens.filter { it.name.contains(query, ignoreCase = true) }

  Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp)) {
    Text(
      text = stringResource(R.string.nexiq_widget_config_title),
      style = MaterialTheme.typography.headlineMedium,
      fontWeight = FontWeight.Bold,
    )
    Text(
      text = stringResource(R.string.nexiq_widget_config_subtitle),
      style = MaterialTheme.typography.bodyMedium,
      color = MaterialTheme.colorScheme.onSurfaceVariant,
      modifier = Modifier.padding(top = 4.dp),
    )

    StatusGroup(
      status = status,
      enabled = !saving,
      onSelect = { status = it },
      modifier = Modifier.padding(top = 20.dp),
    )

    if (screens.isEmpty()) {
      Text(
        text = stringResource(R.string.nexiq_widget_config_empty),
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(vertical = 28.dp),
      )
    } else {
      OutlinedTextField(
        value = query,
        onValueChange = { query = it },
        label = { Text(stringResource(R.string.nexiq_widget_config_search)) },
        singleLine = true,
        enabled = !saving,
        shape = RoundedCornerShape(28.dp),
        modifier = Modifier.fillMaxWidth().padding(top = 20.dp),
      )

      LazyColumn(
        verticalArrangement = Arrangement.spacedBy(2.dp),
        modifier = Modifier.heightIn(max = 340.dp).padding(top = 16.dp),
      ) {
        item {
          // Ticking this clears the selection, which is what "follow the whole
          // fleet" *is* — there is no separate stored flag to drift out of step
          // with the list below.
          ScreenRow(
            checked = selected.isEmpty(),
            title = stringResource(R.string.nexiq_widget_config_whole_fleet),
            subtitle = stringResource(R.string.nexiq_widget_config_whole_fleet_hint),
            shape = groupShape(0, matching.size + 1),
            enabled = !saving,
            onToggle = { selected = emptySet() },
          )
        }
        itemsIndexed(matching, key = { _, screen -> screen.id }) { index, screen ->
          ScreenRow(
            checked = screen.id in selected,
            title = screen.name,
            subtitle = if (screen.online) screen.meta else "Offline",
            shape = groupShape(index + 1, matching.size + 1),
            enabled = !saving,
            onToggle = {
              selected =
                if (screen.id in selected) selected - screen.id else selected + screen.id
            },
          )
        }
      }
    }

    if (saving) {
      // The sheet stays up until the widget has really changed, so this is a
      // wait with a known end rather than decoration.
      Row(
        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        LoadingIndicator()
        Text(
          text = stringResource(R.string.nexiq_widget_config_saving),
          style = MaterialTheme.typography.bodyMedium,
          color = MaterialTheme.colorScheme.onSurfaceVariant,
          modifier = Modifier.padding(start = 12.dp),
        )
      }
    } else {
      Row(
        modifier = Modifier.fillMaxWidth().padding(top = 16.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.End,
        verticalAlignment = Alignment.CenterVertically,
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

/**
 * The three filters as one connected group: leading, middle and trailing
 * shapes that square up against each other and round at the ends. Selecting
 * one morphs its shape, which is the Expressive tell that this is a choice
 * rather than three separate buttons.
 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun StatusGroup(
  status: StatusFilter,
  enabled: Boolean,
  onSelect: (StatusFilter) -> Unit,
  modifier: Modifier = Modifier,
) {
  Row(
    modifier = modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.spacedBy(ButtonGroupDefaults.ConnectedSpaceBetween),
  ) {
    val options = listOf(
      StatusFilter.ALL to R.string.nexiq_widget_config_all,
      StatusFilter.ONLINE to R.string.nexiq_widget_config_online,
      StatusFilter.OFFLINE to R.string.nexiq_widget_config_offline,
    )
    options.forEachIndexed { index, (value, labelRes) ->
      ToggleButton(
        checked = status == value,
        onCheckedChange = { onSelect(value) },
        enabled = enabled,
        shapes = when (index) {
          0 -> ButtonGroupDefaults.connectedLeadingButtonShapes()
          options.lastIndex -> ButtonGroupDefaults.connectedTrailingButtonShapes()
          else -> ButtonGroupDefaults.connectedMiddleButtonShapes()
        },
        modifier = Modifier.weight(1f),
      ) {
        Text(stringResource(labelRes))
      }
    }
  }
}

/**
 * The connected-group shape the app's list rows use: large corners on the
 * outside of a run, tight ones between neighbours.
 */
private fun groupShape(index: Int, count: Int): RoundedCornerShape {
  val large = 20.dp
  val tight = 4.dp
  return RoundedCornerShape(
    topStart = if (index == 0) large else tight,
    topEnd = if (index == 0) large else tight,
    bottomStart = if (index == count - 1) large else tight,
    bottomEnd = if (index == count - 1) large else tight,
  )
}

@Composable
private fun ScreenRow(
  checked: Boolean,
  title: String,
  subtitle: String,
  shape: RoundedCornerShape,
  enabled: Boolean,
  onToggle: () -> Unit,
) {
  Surface(
    shape = shape,
    color = if (checked) {
      MaterialTheme.colorScheme.secondaryContainer
    } else {
      MaterialTheme.colorScheme.surfaceContainerHigh
    },
    modifier = Modifier.fillMaxWidth(),
  ) {
    Row(
      modifier = Modifier
        .fillMaxWidth()
        .clickable(enabled = enabled, onClick = onToggle)
        .padding(horizontal = 12.dp, vertical = 10.dp),
      verticalAlignment = Alignment.CenterVertically,
    ) {
      Checkbox(
        checked = checked,
        onCheckedChange = { onToggle() },
        enabled = enabled,
        modifier = Modifier.size(32.dp),
      )
      Column(modifier = Modifier.padding(start = 12.dp)) {
        Text(
          text = title,
          style = MaterialTheme.typography.bodyLarge,
          fontWeight = FontWeight.Medium,
        )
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
}
