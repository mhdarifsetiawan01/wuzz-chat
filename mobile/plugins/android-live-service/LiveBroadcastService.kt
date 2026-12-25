package com.wuzzchat.mobile.live

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.ResultReceiver
import androidx.core.app.NotificationCompat
import androidx.core.content.IntentCompat

/**
 * Android Foreground Service (camera|microphone) untuk menjaga sesi siaran Live Host & tamu panggung.
 * exported="false", stopWithTask="true", 0 PII pada log.
 */
class LiveBroadcastService : Service() {
  companion object {
    const val CHANNEL_ID = "wuzz_live_broadcast"
    const val NOTIFICATION_ID = 4202
    const val ACTION_START = "com.wuzzchat.mobile.live.START"
    const val EXTRA_TITLE = "title"
    const val EXTRA_STATUS = "status"
    const val EXTRA_RESULT = "result"
    const val RESULT_STARTED = 1
  }

  override fun onBind(intent: Intent?): IBinder? = null

  override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
    if (intent?.action != ACTION_START) {
      stopSelf(startId)
      return START_NOT_STICKY
    }
    var receiver: ResultReceiver? = null
    try {
      receiver = IntentCompat.getParcelableExtra(intent, EXTRA_RESULT, ResultReceiver::class.java)
      val title = intent.getStringExtra(EXTRA_TITLE)?.take(60)?.ifBlank { null } ?: "Live Streaming WuzzChat"
      val status = intent.getStringExtra(EXTRA_STATUS)?.take(80)?.ifBlank { null } ?: "Siaran Live berlangsung"
      ensureChannel()
      val notification = buildNotification(title, status)
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        val fgsType = ServiceInfo.FOREGROUND_SERVICE_TYPE_CAMERA or ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE
        startForeground(NOTIFICATION_ID, notification, fgsType)
      } else {
        startForeground(NOTIFICATION_ID, notification)
      }
    } catch (_: RuntimeException) {
      // Camera/microphone permissions can change between the bridge check and this callback.
      stopSelf(startId)
      receiver?.send(0, null)
      return START_NOT_STICKY
    }
    receiver?.send(RESULT_STARTED, null)
    return START_NOT_STICKY
  }

  override fun onTaskRemoved(rootIntent: Intent?) {
    stopForeground(STOP_FOREGROUND_REMOVE)
    stopSelf()
    super.onTaskRemoved(rootIntent)
  }

  private fun ensureChannel() {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
      val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
      val channel = NotificationChannel(
        CHANNEL_ID,
        "Siaran Live Streaming",
        NotificationManager.IMPORTANCE_LOW
      ).apply {
        description = "Menjaga kamera dan mikrofon tetap aktif saat Anda sedang siaran Live."
        setShowBadge(false)
      }
      nm.createNotificationChannel(channel)
    }
  }

  private fun buildNotification(title: String, status: String): Notification {
    return NotificationCompat.Builder(this, CHANNEL_ID)
      .setContentTitle(title)
      .setContentText(status)
      .setSmallIcon(applicationInfo.icon)
      .setOngoing(true)
      .setCategory(NotificationCompat.CATEGORY_SERVICE)
      .setPriority(NotificationCompat.PRIORITY_LOW)
      .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
      .build()
  }
}
