package app.marquee.player

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Color
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.Gravity
import android.view.LayoutInflater
import android.widget.FrameLayout
import android.widget.ImageView
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import java.io.File
import java.util.concurrent.Executors

/** Plays the current segment of the manifest: pictures cross-fade, videos
 *  start on their first frame, so nothing flashes black between items. */
@androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
class Stage(
    context: Context,
    /** On a turned screen the video goes through a view that turns with it. */
    turned: Boolean,
    private val clock: () -> Long,
    private val fileOf: (String) -> File,
    private val onPlaying: (Boolean) -> Unit,
) {
    val view = FrameLayout(context).apply { setBackgroundColor(Color.BLACK) }

    private val main = Handler(Looper.getMainLooper())
    private val decoder = Executors.newSingleThreadExecutor()

    private val video = ExoPlayer.Builder(context).build()
    private val music = ExoPlayer.Builder(context).build().apply { repeatMode = Player.REPEAT_MODE_ONE }
    private val videoView = (if (turned) LayoutInflater.from(context).inflate(R.layout.turned_video, null) as PlayerView else PlayerView(context)).apply {
        useController = false
        player = video
        setShutterBackgroundColor(Color.BLACK)
        setKeepContentOnPlayerReset(true)
        // Always visible under the pictures: a hidden view gets no surface,
        // and without one the first frame never comes.
    }
    // Two picture layers: the next one fades in over the current one.
    // Black behind letterboxed pictures, so a stopped video never shows through.
    private val pictures = List(2) { ImageView(context).apply { alpha = 0f; setBackgroundColor(Color.BLACK) } }
    private var front = 0
    // The side zone and the clock join the screen only for a campaign that has
    // them: with nothing else around it the video stays the only view beside
    // the pictures, as some boxes need to show it without green flashes.
    private val side = ZoneView(context, decoder, ::decode, fileOf)
    private val clockView = ClockView(context, clock)
    private var zone: Zone? = null

    private var manifest: Manifest? = null
    private var segment: Segment? = null
    private var index = -1
    private var current: Item? = null
    private var musicFile: File? = null // what [music] plays now, null when silent
    private var playing = false
    private var generation = 0 // bumps on every item, so stale timers do nothing

    private val screenW = context.resources.displayMetrics.widthPixels
    private val screenH = context.resources.displayMetrics.heightPixels

    init {
        view.addView(videoView, FrameLayout.LayoutParams(-1, -1))
        pictures.forEach { view.addView(it, FrameLayout.LayoutParams(-1, -1)) }
        video.addListener(object : Player.Listener {
            override fun onRenderedFirstFrame() {
                // The video is on screen: let the picture above it go.
                pictures.forEach { p -> p.animate().alpha(0f).setDuration(FADE_MS).withEndAction { p.setImageDrawable(null) } }
            }

            override fun onPlaybackStateChanged(state: Int) {
                if (state == Player.STATE_ENDED && current?.durationMs == 0L) next()
            }

            override fun onPlayerError(error: PlaybackException) {
                Log.w(App.TAG, "video failed: ${current?.file}: $error")
                val g = generation
                main.postDelayed({ if (g == generation) next() }, 1000)
            }
        })
        tick()
    }

    fun show(m: Manifest) {
        manifest = m
        check()
    }

    /** A file arrived: start playing if we were waiting for one. The music
     *  comes after the pictures and videos, so it usually arrives here too. */
    fun fileReady() {
        side.fileReady()
        startMusic(segment)
        if (!playing) {
            next()
            return
        }
        // A video looping alone lets the next item in once that item's file
        // is here: it plays to its end (or its duration) and the loop goes on.
        val cur = current ?: return
        val items = segment?.items.orEmpty()
        if (isPicture(cur) || items.count { fileOf(it.file).exists() } < 2) return
        if (video.playbackState == Player.STATE_ENDED) {
            next()
        } else if (video.repeatMode == Player.REPEAT_MODE_ONE) {
            video.repeatMode = Player.REPEAT_MODE_OFF
            if (cur.durationMs > 0) schedule(cur)
        }
    }

    fun release() {
        generation++ // a picture still decoding finds nothing to do
        main.removeCallbacksAndMessages(null)
        side.release()
        clockView.release()
        decoder.shutdownNow()
        video.release()
        music.release()
    }

    private fun tick() {
        check()
        main.postDelayed(::tick, 1000)
    }

    /** Switches segments when the schedule says so (on the hub's clock). */
    private fun check() {
        val seg = manifest?.takeIf { it.status == "active" }?.segmentAt(clock())
        if (seg == segment) return
        segment = seg
        index = -1
        startMusic(seg)
        next()
    }

    /** Plays the segment's music once its file is here; the same music goes
     *  on without a restart when the next segment has it too. */
    private fun startMusic(seg: Segment?) {
        val f = seg?.audio?.let(fileOf)?.takeIf { it.exists() }
        if (f == musicFile) return
        musicFile = f
        if (f == null) {
            music.stop()
            video.volume = 1f
            return
        }
        music.setMediaItem(MediaItem.fromUri(Uri.fromFile(f)))
        music.prepare()
        music.play()
        video.volume = 0f // the background music plays instead of the videos' sound
    }

    private fun next() {
        generation++
        val items = segment?.items.orEmpty()
        val ready = items.indices.filter { fileOf(items[it].file).exists() }
        if (ready.isEmpty()) {
            stopAll()
            return
        }
        index = ready.firstOrNull { it > index } ?: ready.first()
        val it = items[index]
        // One video alone loops without a gap; one picture just stays.
        if (ready.size == 1 && playing && current == it) {
            if (!isPicture(it)) {
                // It may have been started as one of several and be about to end.
                video.repeatMode = Player.REPEAT_MODE_ONE
                if (video.playbackState == Player.STATE_ENDED) {
                    video.seekTo(0)
                    video.play()
                }
            }
            if (it.durationMs > 0 || isPicture(it)) schedule(it)
            return
        }
        current = it
        setPlaying(true)
        showZone(manifest?.zones?.getOrNull(it.zone - 1))
        showClock(it.clock)
        if (isPicture(it)) playPicture(it) else playVideo(it, loop = ready.size == 1)
    }

    /** Splits the screen for [z], or gives the playlist all of it when null.
     *  The same zone stays as it is, so its pictures go on across items. */
    private fun showZone(z: Zone?) {
        if (z == zone) return
        zone = z
        side.show(z)
        if (z == null) {
            playlistIn { FrameLayout.LayoutParams(-1, -1) }
            view.removeView(side.view)
            return
        }
        val w = view.width.takeIf { it > 0 } ?: screenW
        val h = view.height.takeIf { it > 0 } ?: screenH
        val across = z.side == "left" || z.side == "right"
        val size = ((if (across) w else h) * z.percent.coerceIn(0, 100) + 50) / 100 // rounded, as the admin shows it
        val (zoneGravity, areaGravity) = when (z.side) {
            "left" -> Gravity.START to Gravity.END
            "top" -> Gravity.TOP to Gravity.BOTTOM
            "bottom" -> Gravity.BOTTOM to Gravity.TOP
            else -> Gravity.END to Gravity.START
        }
        val zoneParams = if (across) FrameLayout.LayoutParams(size, -1, zoneGravity)
        else FrameLayout.LayoutParams(-1, size, zoneGravity)
        if (side.view.parent == null) view.addView(side.view, zoneParams) else side.view.layoutParams = zoneParams
        playlistIn {
            if (across) FrameLayout.LayoutParams(w - size, -1, areaGravity)
            else FrameLayout.LayoutParams(-1, h - size, areaGravity)
        }
    }

    /** Puts the video and the pictures in the playlist's part of the screen. */
    private fun playlistIn(params: () -> FrameLayout.LayoutParams) {
        videoView.layoutParams = params()
        pictures.forEach { it.layoutParams = params() }
    }

    private fun showClock(c: Clock?) {
        val m = manifest
        if (c != null && clockView.view.parent == null) view.addView(clockView.view, FrameLayout.LayoutParams(-2, -2))
        clockView.show(c, m?.timezone.orEmpty(), m?.lang.orEmpty(),
            view.width.takeIf { it > 0 } ?: screenW, view.height.takeIf { it > 0 } ?: screenH)
        if (c == null) view.removeView(clockView.view)
    }

    private fun isPicture(it: Item) = manifest?.files?.firstOrNull { f -> f.name == it.file }?.kind != "video"

    private fun playPicture(it: Item) {
        val g = generation
        val f = fileOf(it.file)
        decoder.execute {
            val bmp = decode(f)
            main.post {
                if (g != generation) return@post
                if (bmp == null) {
                    Log.w(App.TAG, "picture failed: ${it.file}")
                    main.postDelayed({ if (g == generation) next() }, 1000)
                    return@post
                }
                val back = pictures[front]
                front = 1 - front
                val pic = pictures[front]
                pic.scaleType = ZoneView.scaleTypeOf(it.fit)
                pic.setImageBitmap(bmp)
                pic.alpha = 0f
                pic.bringToFront()
                if (clockView.view.parent != null) clockView.view.bringToFront()
                pic.animate().alpha(1f).setDuration(FADE_MS).withEndAction {
                    if (g != generation) return@withEndAction
                    back.alpha = 0f
                    back.setImageDrawable(null)
                    video.stop()
                }
                schedule(it)
            }
        }
    }

    private fun playVideo(it: Item, loop: Boolean) {
        videoView.resizeMode = when (it.fit) {
            "slice" -> AspectRatioFrameLayout.RESIZE_MODE_ZOOM
            "fill" -> AspectRatioFrameLayout.RESIZE_MODE_FILL
            else -> AspectRatioFrameLayout.RESIZE_MODE_FIT
        }
        video.repeatMode = if (loop) Player.REPEAT_MODE_ONE else Player.REPEAT_MODE_OFF
        video.setMediaItem(MediaItem.fromUri(Uri.fromFile(fileOf(it.file))))
        video.prepare()
        video.play()
        if (it.durationMs > 0 && !loop) schedule(it)
    }

    private fun schedule(it: Item) {
        val g = generation
        val ms = if (it.durationMs > 0) it.durationMs else 10_000L
        main.postDelayed({ if (g == generation) next() }, ms)
    }

    private fun stopAll() {
        current = null
        showZone(null)
        showClock(null)
        video.stop()
        pictures.forEach { it.animate().cancel(); it.alpha = 0f; it.setImageDrawable(null) }
        setPlaying(false)
    }

    private fun setPlaying(on: Boolean) {
        if (on == playing) return
        playing = on
        onPlaying(on)
    }

    /** Decodes no larger than needed for the screen: cheap devices run out of
     *  memory on phone photos otherwise. */
    private fun decode(f: File): Bitmap? = try {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(f.path, bounds)
        var sample = 1
        val maxSide = maxOf(screenW, screenH)
        while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxSide) sample *= 2
        BitmapFactory.decodeFile(f.path, BitmapFactory.Options().apply { inSampleSize = sample })
    } catch (e: OutOfMemoryError) {
        null
    }

    companion object {
        private const val FADE_MS = 600L
    }
}
