package com.wuzzchat.mobile.call

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.util.Log
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.facebook.react.modules.core.DeviceEventManagerModule

/**
 * Bridge React Native <-> Android OngoingCallService.
 * Tidak menyimpan referensi statis ke Activity dan tidak membuka lock screen (setShowWhenLocked).
 */
class CallForegroundModule(
  private val reactContext: ReactApplicationContext
) : ReactContextBaseJavaModule(reactContext) {

  private var listenerCount: Int = 0

  override fun getName(): String = MODULE_NAME

  override fun initialize() {
    super.initialize()
    attachHangupBridge()
  }

  override fun invalidate() {
    OngoingCallService.onHangupRequested = null
    try {
      reactContext.stopService(Intent(reactContext, OngoingCallService::class.java))
    } catch (_: Exception) {
      // Abaikan error saat catalyst/runtime dihancurkan.
    }
    super.invalidate()
  }

  private fun attachHangupBridge() {
    OngoingCallService.onHangupRequested = {
      emitHangupEvent()
    }
  }

  private fun emitHangupEvent() {
    if (listenerCount <= 0) return
    if (!reactContext.hasActiveReactInstance()) return
    try {
      reactContext
        .getJSModule(DeviceEventManagerModule.RCTDeviceEventEmitter::class.java)
        .emit(EVENT_HANGUP_FROM_NOTIFICATION, null)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to emit hangup event: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun startCallService(
    peerName: String?,
    statusText: String?,
    isSpeaker: Boolean,
    connectedAtMs: Double,
    promise: Promise
  ) {
    startCallServiceInternal(peerName, statusText, isSpeaker, connectedAtMs, true, promise)
  }

  @ReactMethod
  fun startCallServiceWithOptions(
    peerName: String?,
    statusText: String?,
    isSpeaker: Boolean,
    connectedAtMs: Double,
    manageAudioRouting: Boolean,
    promise: Promise
  ) {
    startCallServiceInternal(
      peerName,
      statusText,
      isSpeaker,
      connectedAtMs,
      manageAudioRouting,
      promise
    )
  }

  private fun startCallServiceInternal(
    peerName: String?,
    statusText: String?,
    isSpeaker: Boolean,
    connectedAtMs: Double,
    manageAudioRouting: Boolean,
    promise: Promise
  ) {
    try {
      val hasMic = ContextCompat.checkSelfPermission(
        reactContext,
        Manifest.permission.RECORD_AUDIO
      ) == PackageManager.PERMISSION_GRANTED
      if (!hasMic) {
        promise.resolve(false)
        return
      }

      attachHangupBridge()
      val intent = Intent(reactContext, OngoingCallService::class.java).apply {
        action = OngoingCallService.ACTION_START
        putExtra(OngoingCallService.EXTRA_PEER_NAME, peerName ?: "")
        putExtra(OngoingCallService.EXTRA_STATUS_TEXT, statusText ?: "")
        putExtra(OngoingCallService.EXTRA_IS_SPEAKER, isSpeaker)
        putExtra(OngoingCallService.EXTRA_CONNECTED_AT, connectedAtMs.toLong())
        putExtra(OngoingCallService.EXTRA_MANAGE_AUDIO_ROUTING, manageAudioRouting)
      }
      ContextCompat.startForegroundService(reactContext, intent)
      promise.resolve(true)
    } catch (err: Exception) {
      Log.w(TAG, "Unable to start OngoingCallService: ${err.javaClass.simpleName}")
      promise.resolve(false)
    }
  }

  @ReactMethod
  fun updateCallService(
    peerName: String?,
    statusText: String?,
    isSpeaker: Boolean,
    connectedAtMs: Double
  ) {
    if (!OngoingCallService.isRunning) return
    try {
      val intent = Intent(reactContext, OngoingCallService::class.java).apply {
        action = OngoingCallService.ACTION_UPDATE
        putExtra(OngoingCallService.EXTRA_PEER_NAME, peerName ?: "")
        putExtra(OngoingCallService.EXTRA_STATUS_TEXT, statusText ?: "")
        putExtra(OngoingCallService.EXTRA_IS_SPEAKER, isSpeaker)
        putExtra(OngoingCallService.EXTRA_CONNECTED_AT, connectedAtMs.toLong())
      }
      reactContext.startService(intent)
    } catch (err: Exception) {
      Log.w(TAG, "Unable to update OngoingCallService: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun setSpeakerphone(enabled: Boolean) {
    try {
      OngoingCallService.activeInstance?.setSpeakerphoneLive(enabled)
    } catch (err: Exception) {
      Log.w(TAG, "Unable to toggle speakerphone on OngoingCallService: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun stopCallService() {
    try {
      // Gunakan stopService() (BUKAN startForegroundService) agar tidak pernah memicu ANR FGS.
      reactContext.stopService(Intent(reactContext, OngoingCallService::class.java))
    } catch (err: Exception) {
      Log.w(TAG, "Unable to stop OngoingCallService: ${err.javaClass.simpleName}")
    }
  }

  @ReactMethod
  fun addListener(eventName: String) {
    if (eventName == EVENT_HANGUP_FROM_NOTIFICATION) {
      listenerCount++
    }
  }

  @ReactMethod
  fun removeListeners(count: Int) {
    listenerCount = maxOf(0, listenerCount - count)
  }

  companion object {
    private const val TAG = "WuzzCallForegroundMod"
    const val MODULE_NAME = "WuzzCallForeground"
    const val EVENT_HANGUP_FROM_NOTIFICATION = "wuzzCallHangupFromNotification"
  }
}
