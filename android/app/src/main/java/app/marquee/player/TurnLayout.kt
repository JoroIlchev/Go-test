package app.marquee.player

import android.content.Context
import android.view.View
import android.widget.FrameLayout

/** Holds the screen's one child turned by [degrees] clockwise: at 90 and 270
 *  the child is laid out with the sides swapped, so portrait content fills a
 *  TV mounted on its side. Touches follow the turn. */
class TurnLayout(context: Context) : FrameLayout(context) {
    var degrees = 0
        set(value) {
            if (field == value) return
            field = value
            requestLayout()
        }

    private val sideways get() = degrees == 90 || degrees == 270

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        val (cw, ch) = if (sideways) h to w else w to h
        for (i in 0 until childCount) {
            getChildAt(i).measure(MeasureSpec.makeMeasureSpec(cw, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(ch, MeasureSpec.EXACTLY))
        }
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        val w = r - l
        val h = b - t
        for (i in 0 until childCount) {
            val c: View = getChildAt(i)
            val cw = c.measuredWidth
            val ch = c.measuredHeight
            // Centred, then turned about its centre.
            val x = (w - cw) / 2
            val y = (h - ch) / 2
            c.layout(x, y, x + cw, y + ch)
            c.pivotX = cw / 2f
            c.pivotY = ch / 2f
            c.rotation = degrees.toFloat()
        }
    }
}
