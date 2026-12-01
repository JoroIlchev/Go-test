package app.marquee.player

import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Handler
import android.os.Looper
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

/** The time (and the date) over a corner of the screen, on the hub's clock
 *  and in the hub's time zone, so it agrees with the schedule even when the
 *  device's own clock or zone is wrong. */
class ClockView(context: Context, private val now: () -> Long) {
    private val time = text(context, bold = true)
    private val date = text(context, bold = false)
    val view = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER_HORIZONTAL
        visibility = View.GONE
        addView(time)
        addView(date)
    }

    private val main = Handler(Looper.getMainLooper())
    private var clock: Clock? = null
    private var timeFormat = SimpleDateFormat("HH:mm", Locale.US)
    private var dateFormat = SimpleDateFormat("EEEE, d MMMM", Locale.US)

    /** Shows [c] (or hides the clock when null) in [zone] and language [lang]. */
    fun show(c: Clock?, zone: String, lang: String, screenW: Int, screenH: Int) {
        val locale = if (lang == "en") Locale.ENGLISH else Locale("bg")
        val tz = TimeZone.getTimeZone(zone.ifEmpty { TimeZone.getDefault().id })
        timeFormat = SimpleDateFormat("HH:mm", locale).apply { timeZone = tz }
        dateFormat = SimpleDateFormat("EEEE, d MMMM", locale).apply { timeZone = tz }
        if (c == clock) {
            update()
            return
        }
        clock = c
        main.removeCallbacksAndMessages(null)
        if (c == null) {
            view.visibility = View.GONE
            return
        }
        val side = minOf(screenW, screenH)
        val px = side * when (c.size) { "s" -> 0.06f; "l" -> 0.11f; else -> 0.08f }
        time.setTextSize(TypedValue.COMPLEX_UNIT_PX, px)
        date.setTextSize(TypedValue.COMPLEX_UNIT_PX, px * 0.38f)
        date.visibility = if (c.date) View.VISIBLE else View.GONE
        val pad = (px * 0.25f).toInt()
        view.setPadding(pad * 3 / 2, pad / 2, pad * 3 / 2, pad / 2)
        view.background = GradientDrawable().apply {
            setColor(Color.argb(115, 0, 0, 0))
            cornerRadius = px * 0.25f
        }
        val margin = side * 3 / 100
        view.layoutParams = FrameLayout.LayoutParams(-2, -2, gravityOf(c.corner)).apply { setMargins(margin, margin, margin, margin) }
        view.visibility = View.VISIBLE
        view.bringToFront()
        tick()
    }

    fun release() = main.removeCallbacksAndMessages(null)

    private fun tick() {
        update()
        // Wake just after the next whole second, so the minute turns on time.
        main.postDelayed(::tick, 1000 - now() % 1000 + 20)
    }

    private fun update() {
        val d = Date(now())
        time.text = timeFormat.format(d)
        date.text = dateFormat.format(d)
    }

    private fun text(context: Context, bold: Boolean) = TextView(context).apply {
        setTextColor(Color.WHITE)
        typeface = if (bold) Typeface.DEFAULT_BOLD else Typeface.DEFAULT
        gravity = Gravity.CENTER_HORIZONTAL
        includeFontPadding = false
        setShadowLayer(4f, 0f, 1f, Color.argb(160, 0, 0, 0))
    }

    companion object {
        fun gravityOf(corner: String) = when (corner) {
            "tl" -> Gravity.TOP or Gravity.START
            "bl" -> Gravity.BOTTOM or Gravity.START
            "br" -> Gravity.BOTTOM or Gravity.END
            else -> Gravity.TOP or Gravity.END
        }
    }
}
