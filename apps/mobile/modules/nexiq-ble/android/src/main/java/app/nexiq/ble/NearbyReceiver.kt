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
      if (r.rssi == 127 || r.rssi < NEAR_RSSI) continue
      val id = r.device.address
      if (now - prefs.lastNotified(id) < THROTTLE_MS) continue
      if (notify(context, id, r.scanRecord?.deviceName)) prefs.notified(id, now)
    }
  }

  @SuppressLint("MissingPermission") // checked: canNotify
  private fun notify(context: Context, id: String, name: String?): Boolean {
    val manager = NotificationManagerCompat.from(context)
    if (!manager.areNotificationsEnabled()) return false
    if (Build.VERSION.SDK_INT >= 26) {
      val channel = NotificationChannel(CHANNEL, "Screens nearby", NotificationManager.IMPORTANCE_HIGH)
      channel.description = "A NEXIQ screen near you is ready to set up"
      val channels = context.getSystemService(NotificationManager::class.java)
      channels.createNotificationChannel(channel)
      if (channels.getNotificationChannel(CHANNEL)?.importance == NotificationManager.IMPORTANCE_NONE) return false
    }
    // Explicitly launch this build: development variants need not claim the production scheme.
    val open = context.packageManager.getLaunchIntentForPackage(context.packageName) ?: return false
    open.action = Intent.ACTION_VIEW
    open.data = Uri.parse("nexiq:///add-screen?ble=${Uri.encode(id)}")
    open
      .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    val tap = PendingIntent.getActivity(context, id.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    val n = NotificationCompat.Builder(context, CHANNEL)
      .setSmallIcon(R.drawable.nexiq_nearby_notification)
      .setContentTitle("A NEXIQ screen is nearby")
      .setContentText(if (name.isNullOrEmpty()) "Tap to set it up." else "Tap to set $name up.")
      .setPriority(NotificationCompat.PRIORITY_HIGH)
      .setAutoCancel(true)
      .setContentIntent(tap)
      .build()
    return try {
      manager.notify(id.hashCode(), n)
      true
    } catch (_: SecurityException) { false }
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
