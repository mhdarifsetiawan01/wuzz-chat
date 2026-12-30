package com.wuzzchat.mobile.voice

import android.content.Intent
import android.util.Log
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.facebook.react.modules.core.DeviceEventManagerModule

/**
 * Bridge React Native <-> Android VoicePlaybackService (mediaPlayback FGS).
 */
class VoicePlaybackModule(
  private val reactContext: ReactApplicationContext
) : ReactContextBaseJavaModule(reactContext) {

  private var listenerCount: Int = 0

  override fun getName(): String = MODULE_NAME

  override fun initialize() {
    super.initialize()
    attachLeaveBridge()
  }

  override fun invalidate() {
    VoicePlaybackService.onLeaveRequested = null
    try {
      reactContext.stopService(Intent(reactContext, VoicePlaybackService::class.java))
    } catch (_: Exception) {
      // Abaikan error saat catalyst/runtime dihancurkan.
    }
    super.invalidate()
  }

  private fun attachLeaveBridge() {
    VoicePlaybackService.onLeaveRequested = {
      emitLeaveEvent()
    }
  }

  private fun emitLeaveEvent() {
    if (listenerCount <= 0) return
    if (!reactContext.hasActiveReactInstance()) return
    try {
      reactContext
        .getJSModule(DeviceEventManagerModule.RCTDeviceEventEmitter::class.java)
        .emit(EVENT_LEAVE_FROM_NOTIFICATION, null)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to emit voice leave event: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun startVoiceService(
    roomTitle: String?,
    statusText: String?,
    startedAtMs: Double,
    promise: Promise
  ) {
    try {
      attachLeaveBridge()
      val intent = Intent(reactContext, VoicePlaybackService::class.java).apply {
        action = VoicePlaybackService.ACTION_START
        putExtra(VoicePlaybackService.EXTRA_ROOM_TITLE, roomTitle ?: "")
        putExtra(VoicePlaybackService.EXTRA_STATUS_TEXT, statusText ?: "")
        putExtra(VoicePlaybackService.EXTRA_STARTED_AT, startedAtMs.toLong())
      }
      ContextCompat.startForegroundService(reactContext, intent)
      promise.resolve(true)
    } catch (err: Exception) {
      Log.w(TAG, "Unable to start VoicePlaybackService: ${err.javaClass.simpleName}")
      promise.resolve(false)
    }
  }

  @ReactMethod
  fun updateVoiceService(
    roomTitle: String?,
    statusText: String?,
    startedAtMs: Double
  ) {
    if (!VoicePlaybackService.isRunning) return
    try {
      val intent = Intent(reactContext, VoicePlaybackService::class.java).apply {
        action = VoicePlaybackService.ACTION_UPDATE
        putExtra(VoicePlaybackService.EXTRA_ROOM_TITLE, roomTitle ?: "")
        putExtra(VoicePlaybackService.EXTRA_STATUS_TEXT, statusText ?: "")
        putExtra(VoicePlaybackService.EXTRA_STARTED_AT, startedAtMs.toLong())
      }
      reactContext.startService(intent)
    } catch (err: Exception) {
      Log.w(TAG, "Unable to update VoicePlaybackService: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun stopVoiceService() {
    try {
      reactContext.stopService(Intent(reactContext, VoicePlaybackService::class.java))
    } catch (err: Exception) {
      Log.w(TAG, "Unable to stop VoicePlaybackService: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun addListener(eventName: String) {
    if (eventName == EVENT_LEAVE_FROM_NOTIFICATION) {
      listenerCount++
    }
  }

  @ReactMethod
  fun removeListeners(count: Int) {
    listenerCount = maxOf(0, listenerCount - count)
  }

  companion object {
    private const val TAG = "WuzzVoicePlaybackMod"
    const val MODULE_NAME = "WuzzVoicePlayback"
    const val EVENT_LEAVE_FROM_NOTIFICATION = "wuzzVoiceLeaveFromNotification"
  }
}
