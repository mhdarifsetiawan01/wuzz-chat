package com.wuzzchat.mobile.live

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.ResultReceiver
import android.view.WindowManager
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod

class LiveForegroundModule(private val reactCtx: ReactApplicationContext) :
  ReactContextBaseJavaModule(reactCtx) {

  private val mainHandler = Handler(Looper.getMainLooper())
  private var finishStart: ((Boolean) -> Unit)? = null
  private var stopAfterStart = false

  override fun getName(): String = "WuzzLiveForeground"

  @ReactMethod
  fun startLiveService(title: String, statusText: String, promise: Promise) {
    mainHandler.post {
      if (finishStart != null ||
        ContextCompat.checkSelfPermission(reactCtx, Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED ||
        ContextCompat.checkSelfPermission(reactCtx, Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED
      ) {
        promise.resolve(false)
        return@post
      }

      val intent = Intent(reactCtx, LiveBroadcastService::class.java)
      lateinit var finish: (Boolean) -> Unit
      val timeout = Runnable {
        if (finishStart === finish) {
          stopService()
          finish(false)
        }
      }
      finish = { started ->
        if (finishStart === finish) {
          val cancelled = stopAfterStart
          finishStart = null
          stopAfterStart = false
          mainHandler.removeCallbacks(timeout)
          if (started && cancelled) stopService()
          promise.resolve(started && !cancelled)
        }
      }
      finishStart = finish

      val receiver = object : ResultReceiver(mainHandler) {
        override fun onReceiveResult(resultCode: Int, resultData: Bundle?) {
          finish(resultCode == LiveBroadcastService.RESULT_STARTED)
        }
      }
      intent.action = LiveBroadcastService.ACTION_START
      intent.putExtra(LiveBroadcastService.EXTRA_TITLE, title.take(60))
      intent.putExtra(LiveBroadcastService.EXTRA_STATUS, statusText.take(80))
      intent.putExtra(LiveBroadcastService.EXTRA_RESULT, receiver)
      try {
        ContextCompat.startForegroundService(reactCtx, intent)
        mainHandler.postDelayed(timeout, 5_000)
      } catch (_: RuntimeException) {
        finish(false)
      }
    }
  }

  @ReactMethod
  fun stopLiveService() {
    mainHandler.post {
      // Let onStartCommand finish foreground promotion before stopping a queued start.
      if (finishStart == null) stopService() else stopAfterStart = true
    }
  }

  private fun stopService() {
    try {
      reactCtx.stopService(Intent(reactCtx, LiveBroadcastService::class.java))
    } catch (_: RuntimeException) {
      // Android may have stopped the service already.
    }
  }

  @ReactMethod
  fun setKeepScreenOn(enabled: Boolean) {
    try {
      val activity = reactCtx.currentActivity ?: return
      activity.runOnUiThread {
        try {
          if (enabled) {
            activity.window?.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
          } else {
            activity.window?.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
          }
        } catch (_: Exception) {
          // no-op
        }
      }
    } catch (_: Exception) {
      // no-op
    }
  }

  override fun invalidate() {
    stopLiveService()
    setKeepScreenOn(false)
    super.invalidate()
  }
}
