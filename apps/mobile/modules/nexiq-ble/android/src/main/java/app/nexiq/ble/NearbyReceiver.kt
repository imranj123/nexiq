package app.nexiq.ble

import android.annotation.SuppressLint
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.bluetooth.le.BluetoothLeScanner
import android.bluetooth.le.ScanResult
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat

/**
 * Receives the system's background scan results (a PendingIntent scan keeps
 * running while the app is closed) and, for an unclaimed screen close by,
 * posts "A NEXIQ screen is nearby". Tapping it opens the app's Add Screen
 * sheet on that screen. At most once an hour per screen.
 */
class NearbyReceiver : BroadcastReceiver() {
  override fun onReceive(context: Context, intent: Intent) {
    val prefs = Prefs(context)
    if (!prefs.nearbyEnabled) return
    @Suppress("DEPRECATION")
    val results: List<ScanResult> = intent.getParcelableArrayListExtra(BluetoothLeScanner.EXTRA_LIST_SCAN_RESULT) ?: return
    val now = System.currentTimeMillis()
    for (r in results) {
      // A new screen advertises only its setup UUID.
      if (r.scanRecord?.serviceUuids?.contains(Uuids.SETUP_PARCEL) != true) continue
      if (r.rssi < NEAR_RSSI) continue
      val id = r.device.address
      if (now - prefs.lastNotified(id) < THROTTLE_MS) continue
      prefs.notified(id, now)
      notify(context, id, r.scanRecord?.deviceName)
    }
  }

  @SuppressLint("MissingPermission") // checked: canNotify
  private fun notify(context: Context, id: String, name: String?) {
    val manager = NotificationManagerCompat.from(context)
    if (!manager.areNotificationsEnabled()) return
    if (Build.VERSION.SDK_INT >= 26) {
      val channel = NotificationChannel(CHANNEL, "Screens nearby", NotificationManager.IMPORTANCE_HIGH)
      channel.description = "A NEXIQ screen near you is ready to set up"
      context.getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }
    val open = Intent(Intent.ACTION_VIEW, Uri.parse("nexiq:///add-screen?ble=${Uri.encode(id)}"))
      .setPackage(context.packageName)
      .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    val tap = PendingIntent.getActivity(context, id.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    val icon = context.applicationInfo.icon
    val n = NotificationCompat.Builder(context, CHANNEL)
      .setSmallIcon(if (icon != 0) icon else android.R.drawable.stat_sys_data_bluetooth)
      .setContentTitle("A NEXIQ screen is nearby")
      .setContentText(if (name.isNullOrEmpty()) "Tap to set it up." else "Tap to set $name up.")
      .setPriority(NotificationCompat.PRIORITY_HIGH)
      .setAutoCancel(true)
      .setContentIntent(tap)
      .build()
    manager.notify(id.hashCode(), n)
  }

  companion object {
    const val CHANNEL = "nexiq-nearby"
    /** Roughly within a couple of metres. */
    const val NEAR_RSSI = -70
    const val THROTTLE_MS = 60 * 60 * 1000L
  }
}

/** The module's settings, kept for the receiver (which runs without the app). */
internal class Prefs(context: Context) {
  private val p = context.getSharedPreferences("nexiq-ble", Context.MODE_PRIVATE)

  var nearbyEnabled: Boolean
    get() = p.getBoolean("nearby", false)
    set(v) = p.edit().putBoolean("nearby", v).apply()

  fun lastNotified(id: String): Long = p.getLong("seen:$id", 0)

  fun notified(id: String, at: Long) = p.edit().putLong("seen:$id", at).apply()
}
