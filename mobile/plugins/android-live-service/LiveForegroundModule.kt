package com.wuzzchat.mobile.live

import android.content.Intent
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod

class LiveForegroundModule(private val reactCtx: ReactApplicationContext) :
  ReactContextBaseJavaModule(reactCtx) {

  override fun getName(): String = "WuzzLiveForeground"

  @ReactMethod
  fun startLiveService(title: String, statusText: String, promise: Promise) {
    try {
      val intent = Intent(reactCtx, LiveBroadcastService::class.java).apply {
        action = LiveBroadcastService.ACTION_START
        putExtra(LiveBroadcastService.EXTRA_TITLE, title.take(60))
        putExtra(LiveBroadcastService.EXTRA_STATUS, statusText.take(80))
      }
      ContextCompat.startForegroundService(reactCtx, intent)
      promise.resolve(true)
    } catch (e: Exception) {
      promise.resolve(false)
    }
  }

  @ReactMethod
  fun stopLiveService() {
    try {
      val intent = Intent(reactCtx, LiveBroadcastService::class.java).apply {
        action = LiveBroadcastService.ACTION_STOP
      }
      reactCtx.startService(intent)
    } catch (_: Exception) {
      // no-op
    }
  }
}
