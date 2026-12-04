package app.marquee.player

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.widget.FrameLayout
import android.widget.ImageView
import java.io.File
import java.util.concurrent.Executor

/** A side zone: its pictures cross-fade in a loop, on their own timer,
 *  beside the playlist. Pictures only: cheap boxes decode one video at a time. */
class ZoneView(
    context: Context,
    private val decoder: Executor,
    private val decode: (File) -> Bitmap?,
    private val fileOf: (String) -> File,
) {
    val view = FrameLayout(context).apply { setBackgroundColor(Color.BLACK) }

    private val main = Handler(Looper.getMainLooper())
    private val pictures = List(2) { ImageView(context).apply { alpha = 0f } }
    private var front = 0
    private var zone: Zone? = null
    private var index = -1
    private var generation = 0
    private var showing = false // a picture is on screen

    init {
        pictures.forEach { view.addView(it, FrameLayout.LayoutParams(-1, -1)) }
    }

    /** Shows [z], or clears the zone when null; the same zone goes on as it is. */
    fun show(z: Zone?) {
        if (z == zone) return
        zone = z
        index = -1
        generation++
        if (z == null) {
            pictures.forEach { it.animate().cancel(); it.alpha = 0f; it.setImageDrawable(null) }
            showing = false
            return
        }
        next()
    }

    /** A file arrived: start if the zone was waiting for one. */
    fun fileReady() {
        if (zone != null && !showing) next()
    }

    fun release() {
        generation++ // a picture still decoding finds nothing to do
        main.removeCallbacksAndMessages(null)
    }

    private fun next() {
        val g = ++generation
        val items = zone?.items.orEmpty()
        val ready = items.indices.filter { fileOf(items[it].file).exists() }
        if (ready.isEmpty()) return
        val prev = index
        index = ready.firstOrNull { it > index } ?: ready.first()
        val it = items[index]
        if (showing && prev == index) { // one picture: it just stays
            main.postDelayed({ if (g == generation) next() }, durationOf(it))
            return
        }
        decoder.execute {
            val bmp = decode(fileOf(it.file))
            main.post {
                if (g != generation) return@post
                if (bmp == null) {
                    Log.w(App.TAG, "zone picture failed: ${it.file}")
                    main.postDelayed({ if (g == generation) next() }, 1000)
                    return@post
                }
                val back = pictures[front]
                front = 1 - front
                val pic = pictures[front]
                pic.scaleType = scaleTypeOf(it.fit)
                pic.setImageBitmap(bmp)
                pic.alpha = 0f
                pic.bringToFront()
                pic.animate().alpha(1f).setDuration(FADE_MS).withEndAction {
                    if (g != generation) return@withEndAction
                    back.alpha = 0f
                    back.setImageDrawable(null)
                }
                showing = true
                main.postDelayed({ if (g == generation) next() }, durationOf(it))
            }
        }
    }

    private fun durationOf(it: Item) = if (it.durationMs > 0) it.durationMs else 10_000L

    companion object {
        private const val FADE_MS = 600L

        fun scaleTypeOf(fit: String) = when (fit) {
            "slice" -> ImageView.ScaleType.CENTER_CROP
            "fill" -> ImageView.ScaleType.FIT_XY
            else -> ImageView.ScaleType.FIT_CENTER
        }
    }
}
