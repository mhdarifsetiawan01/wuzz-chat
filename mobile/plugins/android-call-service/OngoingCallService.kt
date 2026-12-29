package com.wuzzchat.mobile.call

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.media.AudioAttributes
import android.media.AudioDeviceInfo
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.annotation.RequiresApi
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.wuzzchat.mobile.MainActivity
import com.wuzzchat.mobile.R
import java.util.UUID

/**
 * Foreground Service untuk panggilan suara WebRTC aktif di Android.
 *
 * Menjaga akses mikrofon (foregroundServiceType="microphone"), CPU (PARTIAL_WAKE_LOCK),
 * sensor proximity untuk mode earpiece (PROXIMITY_SCREEN_OFF_WAKE_LOCK), serta routing
 * AudioManager.MODE_IN_COMMUNICATION tetap hidup saat layar mati atau aplikasi di background.
 */
class OngoingCallService : Service() {

  private var audioManager: AudioManager? = null
  private var powerManager: PowerManager? = null
  private var partialWakeLock: PowerManager.WakeLock? = null
  private var proximityWakeLock: PowerManager.WakeLock? = null
  private var audioFocusRequest: AudioFocusRequest? = null
  private var hasAudioFocus: Boolean = false
  private var isForegroundActive: Boolean = false

  private var currentPeerName: String = DEFAULT_PEER_NAME
  private var currentStatusText: String = DEFAULT_STATUS_TEXT
  private var currentSpeaker: Boolean = false
  private var currentConnectedAtMs: Long = 0L
  private var manageAudioRouting: Boolean = true
  private var activeSessionToken: String = ""

  private val audioFocusChangeListener = AudioManager.OnAudioFocusChangeListener {
    // WebRTC mengelola stream audio sendiri; fokus diminta agar media lain berhenti selama panggilan.
  }

  override fun onCreate() {
    super.onCreate()
    audioManager = getSystemService(Context.AUDIO_SERVICE) as? AudioManager
    powerManager = getSystemService(Context.POWER_SERVICE) as? PowerManager
    ensureNotificationChannel()
    activeInstance = this
  }

  override fun onBind(intent: Intent?): IBinder? = null

  override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
    val action = intent?.action ?: ACTION_START

    when (action) {
      ACTION_STOP -> {
        stopSelfGracefully()
        return START_NOT_STICKY
      }

      ACTION_HANGUP -> {
        val token = intent?.getStringExtra(EXTRA_SESSION_TOKEN) ?: ""
        if (isForegroundActive && activeSessionToken.isNotEmpty() && token != activeSessionToken) {
          Log.w(TAG, "Ignoring stale hangup intent with mismatched session token")
          return START_NOT_STICKY
        }
        if (isForegroundActive) {
          Log.i(TAG, "Hangup requested from ongoing call notification")
          try {
            onHangupRequested?.invoke()
          } catch (err: Exception) {
            Log.w(TAG, "Hangup callback error: ${err.javaClass.simpleName}")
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
        val prevSpeaker = currentSpeaker
        applyIntentState(intent)
        updateNotification()
        if (manageAudioRouting && currentSpeaker != prevSpeaker) {
          updateProximityWakeLock(currentSpeaker)
          applyAudioRouting(currentSpeaker)
        }
        return START_NOT_STICKY
      }

      ACTION_START -> {
        // Fail-closed: Android 14+ mewajibkan izin RECORD_AUDIO aktif sebelum FGS bertipe microphone.
        if (!hasRecordAudioPermission()) {
          Log.w(TAG, "RECORD_AUDIO not granted; refusing to start microphone FGS")
          stopSelfGracefully()
          return START_NOT_STICKY
        }

        if (activeSessionToken.isEmpty()) {
          activeSessionToken = UUID.randomUUID().toString()
        }
        applyIntentState(intent)

        // Wajib panggil startForeground di awal onStartCommand agar tidak terkena ANR.
        if (!promoteToForeground()) {
          stopSelfGracefully()
          return START_NOT_STICKY
        }

        isRunning = true
        acquirePartialWakeLock()
        if (manageAudioRouting) {
          requestVoiceAudioFocus()
          updateProximityWakeLock(currentSpeaker)
          applyAudioRouting(currentSpeaker)
        }
        return START_NOT_STICKY
      }

      else -> {
        stopSelfGracefully()
        return START_NOT_STICKY
      }
    }
  }

  override fun onTaskRemoved(rootIntent: Intent?) {
    Log.i(TAG, "App task removed; terminating ongoing call service to prevent hot-mic")
    try {
      onHangupRequested?.invoke()
    } catch (_: Exception) {
      // Abaikan error callback saat proses sedang dimatikan.
    }
    stopSelfGracefully()
    super.onTaskRemoved(rootIntent)
  }

  override fun onDestroy() {
    cleanupResources()
    if (activeInstance === this) {
      activeInstance = null
    }
    isRunning = false
    super.onDestroy()
  }

  fun setSpeakerphoneLive(enabled: Boolean) {
    currentSpeaker = enabled
    if (manageAudioRouting) {
      updateProximityWakeLock(enabled)
      applyAudioRouting(enabled)
    }
  }

  private fun hasRecordAudioPermission(): Boolean {
    return ContextCompat.checkSelfPermission(
      this,
      Manifest.permission.RECORD_AUDIO
    ) == PackageManager.PERMISSION_GRANTED
  }

  private fun applyIntentState(intent: Intent?) {
    if (intent == null) return
    if (intent.hasExtra(EXTRA_PEER_NAME)) {
      currentPeerName = sanitizeNotificationText(
        intent.getStringExtra(EXTRA_PEER_NAME),
        DEFAULT_PEER_NAME
      )
    }
    if (intent.hasExtra(EXTRA_STATUS_TEXT)) {
      currentStatusText = sanitizeNotificationText(
        intent.getStringExtra(EXTRA_STATUS_TEXT),
        DEFAULT_STATUS_TEXT
      )
    }
    if (intent.hasExtra(EXTRA_IS_SPEAKER)) {
      currentSpeaker = intent.getBooleanExtra(EXTRA_IS_SPEAKER, currentSpeaker)
    }
    if (intent.hasExtra(EXTRA_CONNECTED_AT)) {
      val connectedAt = intent.getLongExtra(EXTRA_CONNECTED_AT, 0L)
      currentConnectedAtMs = if (connectedAt > 0L) connectedAt else 0L
    }
    if (intent.hasExtra(EXTRA_MANAGE_AUDIO_ROUTING)) {
      manageAudioRouting = intent.getBooleanExtra(EXTRA_MANAGE_AUDIO_ROUTING, true)
    }
  }

  private fun promoteToForeground(): Boolean {
    return try {
      val notification = buildNotification()
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        ServiceCompat.startForeground(
          this,
          NOTIFICATION_ID,
          notification,
          ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE
        )
      } else {
        startForeground(NOTIFICATION_ID, notification)
      }
      isForegroundActive = true
      true
    } catch (err: Exception) {
      Log.w(TAG, "Failed to promote OngoingCallService to foreground: ${err.javaClass.simpleName}")
      isForegroundActive = false
      false
    }
  }

  private fun updateNotification() {
    try {
      val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
      manager.notify(NOTIFICATION_ID, buildNotification())
    } catch (err: Exception) {
      Log.w(TAG, "Failed to update ongoing call notification: ${err.javaClass.simpleName}")
    }
  }

  private fun ensureNotificationChannel() {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
    val manager = getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return
    val existing = manager.getNotificationChannel(CHANNEL_ID)
    if (existing != null) return

    val channel = NotificationChannel(
      CHANNEL_ID,
      "Panggilan Berlangsung",
      NotificationManager.IMPORTANCE_LOW
    ).apply {
      description = "Menjaga panggilan suara WuzzChat tetap aktif saat layar mati"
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

    val hangupIntent = Intent(this, OngoingCallService::class.java).apply {
      action = ACTION_HANGUP
      putExtra(EXTRA_SESSION_TOKEN, activeSessionToken)
    }
    val hangupPendingIntent = PendingIntent.getService(
      this,
      REQUEST_CODE_HANGUP,
      hangupIntent,
      PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
    )

    val accentColor = ContextCompat.getColor(this, R.color.notification_icon_color)

    // Versi publik generik untuk layar kunci agar nama kontak tidak bocor bila notifikasi sensitif disembunyikan.
    val publicNotification = NotificationCompat.Builder(this, CHANNEL_ID)
      .setSmallIcon(R.drawable.notification_icon)
      .setColor(accentColor)
      .setContentTitle("WuzzChat")
      .setContentText("Panggilan suara berlangsung")
      .setCategory(NotificationCompat.CATEGORY_CALL)
      .setPriority(NotificationCompat.PRIORITY_LOW)
      .setOngoing(true)
      .setSilent(true)
      .setOnlyAlertOnce(true)
      .setShowWhen(false)
      .build()

    val builder = NotificationCompat.Builder(this, CHANNEL_ID)
      .setSmallIcon(R.drawable.notification_icon)
      .setColor(accentColor)
      .setContentTitle(currentPeerName)
      .setContentText(currentStatusText)
      .setCategory(NotificationCompat.CATEGORY_CALL)
      .setPriority(NotificationCompat.PRIORITY_LOW)
      .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
      .setPublicVersion(publicNotification)
      .setOngoing(true)
      .setSilent(true)
      .setOnlyAlertOnce(true)
      .setContentIntent(contentPendingIntent)
      .addAction(0, "Tutup Panggilan", hangupPendingIntent)

    if (currentConnectedAtMs > 0L) {
      builder
        .setShowWhen(true)
        .setWhen(currentConnectedAtMs)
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
          "WuzzChat:OngoingCallCpuWakeLock"
        ).apply {
          setReferenceCounted(false)
        }
      }
      partialWakeLock?.acquire(PARTIAL_WAKELOCK_TIMEOUT_MS)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to acquire partial wake lock: ${err.javaClass.simpleName}")
    }
  }

  private fun updateProximityWakeLock(isSpeaker: Boolean) {
    val pm = powerManager ?: return
    if (isSpeaker) {
      releaseProximityWakeLock()
      return
    }
    try {
      if (!pm.isWakeLockLevelSupported(PowerManager.PROXIMITY_SCREEN_OFF_WAKE_LOCK)) {
        return
      }
      if (proximityWakeLock == null) {
        proximityWakeLock = pm.newWakeLock(
          PowerManager.PROXIMITY_SCREEN_OFF_WAKE_LOCK,
          "WuzzChat:OngoingCallProximityWakeLock"
        ).apply {
          setReferenceCounted(false)
        }
      }
      proximityWakeLock?.acquire(PARTIAL_WAKELOCK_TIMEOUT_MS)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to acquire proximity wake lock: ${err.javaClass.simpleName}")
    }
  }

  private fun releaseProximityWakeLock() {
    val lock = proximityWakeLock ?: return
    try {
      if (lock.isHeld) {
        lock.release(PowerManager.RELEASE_FLAG_WAIT_FOR_NO_PROXIMITY)
      }
    } catch (_: Exception) {
      // Abaikan error saat wake lock sudah dilepas oleh sistem.
    }
  }

  private fun requestVoiceAudioFocus() {
    val am = audioManager ?: return
    if (hasAudioFocus) return
    try {
      val result = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
        val attrs = AudioAttributes.Builder()
          .setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
          .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
          .build()
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_EXCLUSIVE)
          .setAudioAttributes(attrs)
          .setOnAudioFocusChangeListener(audioFocusChangeListener)
          .build()
        audioFocusRequest = req
        am.requestAudioFocus(req)
      } else {
        @Suppress("DEPRECATION")
        am.requestAudioFocus(
          audioFocusChangeListener,
          AudioManager.STREAM_VOICE_CALL,
          AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_EXCLUSIVE
        )
      }
      hasAudioFocus = result == AudioManager.AUDIOFOCUS_REQUEST_GRANTED
    } catch (err: Exception) {
      Log.w(TAG, "Failed to request voice audio focus: ${err.javaClass.simpleName}")
    }
  }

  private fun applyAudioRouting(speaker: Boolean) {
    val am = audioManager ?: return
    try {
      am.mode = AudioManager.MODE_IN_COMMUNICATION
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
        val devices = am.availableCommunicationDevices
        val targetDevice = if (speaker) {
          devices.firstOrNull { it.type == AudioDeviceInfo.TYPE_BUILTIN_SPEAKER }
        } else {
          pickPreferredNonSpeakerDevice(devices)
        }
        if (targetDevice != null) {
          am.setCommunicationDevice(targetDevice)
        } else {
          am.clearCommunicationDevice()
        }
      } else {
        @Suppress("DEPRECATION")
        am.isSpeakerphoneOn = speaker
      }
    } catch (err: Exception) {
      Log.w(TAG, "Failed to apply call audio routing: ${err.javaClass.simpleName}")
    }
  }

  @RequiresApi(Build.VERSION_CODES.S)
  private fun pickPreferredNonSpeakerDevice(devices: List<AudioDeviceInfo>): AudioDeviceInfo? {
    val priority = intArrayOf(
      AudioDeviceInfo.TYPE_BLE_HEADSET,
      AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
      AudioDeviceInfo.TYPE_USB_HEADSET,
      AudioDeviceInfo.TYPE_WIRED_HEADSET,
      AudioDeviceInfo.TYPE_WIRED_HEADPHONES,
      AudioDeviceInfo.TYPE_BUILTIN_EARPIECE
    )
    for (type in priority) {
      val match = devices.firstOrNull { it.type == type }
      if (match != null) return match
    }
    return null
  }

  private fun restoreAudioState() {
    val am = audioManager ?: return
    try {
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
        am.clearCommunicationDevice()
      } else {
        @Suppress("DEPRECATION")
        am.isSpeakerphoneOn = false
      }
      am.mode = AudioManager.MODE_NORMAL
    } catch (_: Exception) {
      // Abaikan error saat mengembalikan audio mode.
    }

    try {
      if (hasAudioFocus) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
          audioFocusRequest?.let { am.abandonAudioFocusRequest(it) }
          audioFocusRequest = null
        } else {
          @Suppress("DEPRECATION")
          am.abandonAudioFocus(audioFocusChangeListener)
        }
        hasAudioFocus = false
      }
    } catch (_: Exception) {
      // Abaikan error saat melepas audio focus.
    }
  }

  private fun cleanupResources() {
    try {
      releaseProximityWakeLock()
    } finally {
      try {
        partialWakeLock?.let { lock ->
          if (lock.isHeld) {
            lock.release()
          }
        }
      } catch (_: Exception) {
        // Abaikan.
      } finally {
        partialWakeLock = null
        proximityWakeLock = null
        if (manageAudioRouting) {
          restoreAudioState()
        }
        manageAudioRouting = true
        isForegroundActive = false
        activeSessionToken = ""
        currentConnectedAtMs = 0L
      }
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
    private const val TAG = "WuzzOngoingCallService"
    const val CHANNEL_ID = "wuzz_ongoing_call"
    const val NOTIFICATION_ID = 41001

    const val ACTION_START = "com.wuzzchat.mobile.call.ACTION_START"
    const val ACTION_UPDATE = "com.wuzzchat.mobile.call.ACTION_UPDATE"
    const val ACTION_HANGUP = "com.wuzzchat.mobile.call.ACTION_HANGUP"
    const val ACTION_STOP = "com.wuzzchat.mobile.call.ACTION_STOP"

    const val EXTRA_PEER_NAME = "extra_peer_name"
    const val EXTRA_STATUS_TEXT = "extra_status_text"
    const val EXTRA_IS_SPEAKER = "extra_is_speaker"
    const val EXTRA_CONNECTED_AT = "extra_connected_at"
    const val EXTRA_MANAGE_AUDIO_ROUTING = "extra_manage_audio_routing"
    private const val EXTRA_SESSION_TOKEN = "extra_session_token"

    private const val DEFAULT_PEER_NAME = "Panggilan WuzzChat"
    private const val DEFAULT_STATUS_TEXT = "Panggilan suara berlangsung"
    private const val MAX_TEXT_LENGTH = 64
    private const val PARTIAL_WAKELOCK_TIMEOUT_MS = 2L * 60L * 60L * 1000L

    private const val REQUEST_CODE_OPEN_APP = 41010
    private const val REQUEST_CODE_HANGUP = 41011

    @Volatile
    var isRunning: Boolean = false
      private set

    @Volatile
    var activeInstance: OngoingCallService? = null
      private set

    @Volatile
    var onHangupRequested: (() -> Unit)? = null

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
