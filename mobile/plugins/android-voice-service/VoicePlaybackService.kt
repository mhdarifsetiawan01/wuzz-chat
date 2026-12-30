package com.wuzzchat.mobile.voice

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.wuzzchat.mobile.MainActivity
import com.wuzzchat.mobile.R
import java.util.UUID

/**
 * Foreground Service bertipe mediaPlayback untuk menjaga audio Podcast & Obrolan Suara
 * tetap berjalan saat layar mati atau aplikasi di-minimize (Android 11-16).
 *
 * Layanan ini hanya menjaga CPU/audio playback tanpa izin mikrofon dan tanpa
 * mengubah routing audio sistem (routing sepenuhnya dikelola oleh LiveKit).
 */
class VoicePlaybackService : Service() {

  private var powerManager: PowerManager? = null
  private var partialWakeLock: PowerManager.WakeLock? = null
  private var isForegroundActive: Boolean = false

  private var currentRoomTitle: String = DEFAULT_ROOM_TITLE
  private var currentStatusText: String = DEFAULT_STATUS_TEXT
  private var currentStartedAtMs: Long = 0L
  private var activeSessionToken: String = ""

  override fun onCreate() {
    super.onCreate()
    powerManager = getSystemService(Context.POWER_SERVICE) as? PowerManager
    ensureNotificationChannel()
  }

  override fun onBind(intent: Intent?): IBinder? = null

  override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
    val action = intent?.action ?: ACTION_START

    when (action) {
      ACTION_STOP -> {
        stopSelfGracefully()
        return START_NOT_STICKY
      }

      ACTION_LEAVE -> {
        val token = intent?.getStringExtra(EXTRA_SESSION_TOKEN) ?: ""
        if (isForegroundActive && activeSessionToken.isNotEmpty() && token != activeSessionToken) {
          Log.w(TAG, "Ignoring stale leave intent with mismatched session token")
          return START_NOT_STICKY
        }
        if (isForegroundActive) {
          Log.i(TAG, "Leave requested from voice playback notification")
          try {
            onLeaveRequested?.invoke()
          } catch (err: Exception) {
            Log.w(TAG, "Leave callback error: ${err.javaClass.simpleName}")
          }
        }
        stopSelfGracefully()
        return START_NOT_STICKY
      }

      ACTION_UPDATE -> {
        if (!isForegroundActive) {
          stopSelfGracefully()
          return START_NOT_STICKY
        }
        applyIntentState(intent)
        updateNotification()
        return START_NOT_STICKY
      }

      ACTION_START -> {
        if (activeSessionToken.isEmpty()) {
          activeSessionToken = UUID.randomUUID().toString()
        }
        applyIntentState(intent)

        if (!promoteToForeground()) {
          stopSelfGracefully()
          return START_NOT_STICKY
        }

        isRunning = true
        acquirePartialWakeLock()
        return START_NOT_STICKY
      }

      else -> {
        stopSelfGracefully()
        return START_NOT_STICKY
      }
    }
  }

  override fun onTaskRemoved(rootIntent: Intent?) {
    Log.i(TAG, "App task removed; terminating voice playback service cleanly")
    try {
      onLeaveRequested?.invoke()
    } catch (_: Exception) {
      // Abaikan error callback saat proses sedang dimatikan.
    }
    stopSelfGracefully()
    super.onTaskRemoved(rootIntent)
  }

  override fun onDestroy() {
    cleanupResources()
    isRunning = false
    super.onDestroy()
  }

  private fun applyIntentState(intent: Intent?) {
    if (intent == null) return
    if (intent.hasExtra(EXTRA_ROOM_TITLE)) {
      currentRoomTitle = sanitizeNotificationText(
        intent.getStringExtra(EXTRA_ROOM_TITLE),
        DEFAULT_ROOM_TITLE
      )
    }
    if (intent.hasExtra(EXTRA_STATUS_TEXT)) {
      currentStatusText = sanitizeNotificationText(
        intent.getStringExtra(EXTRA_STATUS_TEXT),
        DEFAULT_STATUS_TEXT
      )
    }
    if (intent.hasExtra(EXTRA_STARTED_AT)) {
      val startedAt = intent.getLongExtra(EXTRA_STARTED_AT, 0L)
      currentStartedAtMs = if (startedAt > 0L) startedAt else 0L
    }
  }

  private fun promoteToForeground(): Boolean {
    return try {
      val notification = buildNotification()
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
        ServiceCompat.startForeground(
          this,
          NOTIFICATION_ID,
          notification,
          ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
        )
      } else {
        startForeground(NOTIFICATION_ID, notification)
      }
      isForegroundActive = true
      true
    } catch (err: Exception) {
      Log.w(TAG, "Failed to promote VoicePlaybackService to foreground: ${err.javaClass.simpleName}")
      isForegroundActive = false
      false
    }
  }

  private fun updateNotification() {
    try {
      val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
      manager.notify(NOTIFICATION_ID, buildNotification())
    } catch (err: Exception) {
      Log.w(TAG, "Failed to update voice playback notification: ${err.javaClass.simpleName}")
    }
  }

  private fun ensureNotificationChannel() {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
    val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
    val existing = manager.getNotificationChannel(CHANNEL_ID)
    if (existing != null) return

    val channel = NotificationChannel(
      CHANNEL_ID,
      "Podcast & Obrolan Suara",
      NotificationManager.IMPORTANCE_LOW
    ).apply {
      description = "Menjaga pemutaran audio Podcast & Obrolan Suara WuzzChat tetap aktif di latar belakang"
      setSound(null, null)
      enableVibration(false)
      setShowBadge(false)
      lockscreenVisibility = Notification.VISIBILITY_PRIVATE
    }
    manager.createNotificationChannel(channel)
  }

  private fun buildNotification(): Notification {
    val openAppIntent = Intent(this, MainActivity::class.java).apply {
      flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
    }
    val contentPendingIntent = PendingIntent.getActivity(
      this,
      REQUEST_CODE_OPEN_APP,
      openAppIntent,
      PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
    )

    val leaveIntent = Intent(this, VoicePlaybackService::class.java).apply {
      action = ACTION_LEAVE
      putExtra(EXTRA_SESSION_TOKEN, activeSessionToken)
    }
    val leavePendingIntent = PendingIntent.getService(
      this,
      REQUEST_CODE_LEAVE,
      leaveIntent,
      PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
    )

    val accentColor = ContextCompat.getColor(this, R.color.notification_icon_color)

    val publicNotification = NotificationCompat.Builder(this, CHANNEL_ID)
      .setSmallIcon(R.drawable.notification_icon)
      .setColor(accentColor)
      .setContentTitle("WuzzChat")
      .setContentText("Podcast & obrolan suara berlangsung")
      .setCategory(NotificationCompat.CATEGORY_SERVICE)
      .setPriority(NotificationCompat.PRIORITY_LOW)
      .setOngoing(true)
      .setSilent(true)
      .setOnlyAlertOnce(true)
      .setShowWhen(false)
      .build()

    val builder = NotificationCompat.Builder(this, CHANNEL_ID)
      .setSmallIcon(R.drawable.notification_icon)
      .setColor(accentColor)
      .setContentTitle(currentRoomTitle)
      .setContentText(currentStatusText)
      .setCategory(NotificationCompat.CATEGORY_SERVICE)
      .setPriority(NotificationCompat.PRIORITY_LOW)
      .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
      .setPublicVersion(publicNotification)
      .setOngoing(true)
      .setSilent(true)
      .setOnlyAlertOnce(true)
      .setContentIntent(contentPendingIntent)
      .addAction(0, "Keluar", leavePendingIntent)

    if (currentStartedAtMs > 0L) {
      builder
        .setShowWhen(true)
        .setWhen(currentStartedAtMs)
        .setUsesChronometer(true)
    } else {
      builder
        .setShowWhen(false)
        .setUsesChronometer(false)
    }

    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
      builder.setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
    }

    return builder.build()
  }

  private fun acquirePartialWakeLock() {
    val pm = powerManager ?: return
    try {
      if (partialWakeLock == null) {
        partialWakeLock = pm.newWakeLock(
          PowerManager.PARTIAL_WAKE_LOCK,
          "WuzzChat:VoicePlaybackCpuWakeLock"
        ).apply {
          setReferenceCounted(false)
        }
      }
      partialWakeLock?.acquire(PARTIAL_WAKELOCK_TIMEOUT_MS)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to acquire voice playback wake lock: ${err.javaClass.simpleName}")
    }
  }

  private fun cleanupResources() {
    try {
      partialWakeLock?.let { lock ->
        if (lock.isHeld) {
          lock.release()
        }
      }
    } catch (_: Exception) {
      // Abaikan error saat wake lock sudah dilepas oleh sistem.
    } finally {
      partialWakeLock = null
      isForegroundActive = false
      activeSessionToken = ""
      currentStartedAtMs = 0L
    }
  }

  private fun stopSelfGracefully() {
    try {
      if (isForegroundActive) {
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        isForegroundActive = false
      }
    } catch (_: Exception) {
      // Abaikan.
    }
    cleanupResources()
    isRunning = false
    stopSelf()
  }

  companion object {
    private const val TAG = "WuzzVoicePlaybackSvc"
    const val CHANNEL_ID = "wuzz_voice_playback"
    const val NOTIFICATION_ID = 41002

    const val ACTION_START = "com.wuzzchat.mobile.voice.ACTION_START"
    const val ACTION_UPDATE = "com.wuzzchat.mobile.voice.ACTION_UPDATE"
    const val ACTION_LEAVE = "com.wuzzchat.mobile.voice.ACTION_LEAVE"
    const val ACTION_STOP = "com.wuzzchat.mobile.voice.ACTION_STOP"

    const val EXTRA_ROOM_TITLE = "extra_room_title"
    const val EXTRA_STATUS_TEXT = "extra_status_text"
    const val EXTRA_STARTED_AT = "extra_started_at"
    private const val EXTRA_SESSION_TOKEN = "extra_session_token"

    private const val DEFAULT_ROOM_TITLE = "Obrolan Suara WuzzChat"
    private const val DEFAULT_STATUS_TEXT = "Podcast & obrolan suara berlangsung"
    private const val MAX_TEXT_LENGTH = 64
    private const val PARTIAL_WAKELOCK_TIMEOUT_MS = 24L * 60L * 60L * 1000L

    private const val REQUEST_CODE_OPEN_APP = 41020
    private const val REQUEST_CODE_LEAVE = 41021

    @Volatile
    var isRunning: Boolean = false
      private set

    @Volatile
    var onLeaveRequested: (() -> Unit)? = null

    fun sanitizeNotificationText(raw: String?, fallback: String): String {
      if (raw.isNullOrBlank()) return fallback
      val sb = StringBuilder(minOf(raw.length, MAX_TEXT_LENGTH))
      for (ch in raw) {
        if (sb.length >= MAX_TEXT_LENGTH) break
        val code = ch.code
        val isControl = code < 0x20 || code == 0x7F
        val isBidiOverride = (code in 0x202A..0x202E) || (code in 0x2066..0x2069)
        if (!isControl && !isBidiOverride) {
          sb.append(ch)
        } else if (ch == '\n' || ch == '\r' || ch == '\t') {
          sb.append(' ')
        }
      }
      val cleaned = sb.toString().trim()
      return if (cleaned.isEmpty()) fallback else cleaned
    }
  }
}
