package app.marquee.player

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.util.Log
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.io.File
import org.json.JSONObject

/** Keeps the manifest and the files fresh: syncs with the hub in a loop and
 *  downloads what the manifest needs. Everything survives a restart without
 *  network: the last manifest and the files stay on disk. */
class Syncer(
    context: Context,
    private val hub: Hub,
    private val listener: Listener,
) {
    interface Listener {
        fun onManifest(m: Manifest)
        fun onConnection(state: Connection)
        fun onFiles(ready: Int, total: Int)
        fun onProgress(p: Progress) {}
    }

    /** How the downloads go: files and bytes on disk of the manifest's, the
     *  file coming now (null when none), and why the last try failed (""
     *  while all is well). The hub shows it. */
    data class Progress(val ready: Int, val total: Int, val done: Long, val size: Long, val error: String = "", val current: MediaFile? = null) {
        val percent get() = if (size > 0) (done * 100 / size).toInt() else 0
    }

    enum class Connection { OK, OFFLINE, BLOCKED }

    private val info = DeviceInfo(context)
    private val updater = Updater(context, hub)
    private val manifestFile = File(context.filesDir, "manifest.json")
    val media = File(context.filesDir, "media").apply { mkdirs() }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val main = Handler(Looper.getMainLooper())
    private var downloads: Job? = null
    @Volatile private var progress: Progress? = null

    fun file(name: String) = File(media, name)

    /** The manifest from the last run, to play at once even without network. */
    fun cached(): Manifest? = try {
        if (manifestFile.exists()) Manifest.parse(manifestFile.readText()) else null
    } catch (e: Exception) {
        null
    }

    fun start() {
        val first = cached()
        first?.let { m -> fetch(m) }
        scope.launch {
            var version = first?.version ?: ""
            var backoff = 5_000L
            while (isActive) {
                try {
                    // The first call answers at once, so a fresh start reports itself quickly.
                    val report = info.toJson()
                    progress?.let { p ->
                        report.put("files", JSONObject().put("ready", p.ready).put("total", p.total)
                            .put("done_bytes", p.done).put("total_bytes", p.size).put("error", p.error)
                            .put("current", p.current?.name ?: ""))
                    }
                    val (m, raw) = hub.sync(report, version, wait = version.isNotEmpty())
                    post { listener.onConnection(Connection.OK) }
                    backoff = 5_000L
                    if (m.version != version) {
                        version = m.version
                        manifestFile.writeText(raw)
                        post { listener.onManifest(m) }
                        fetch(m)
                        m.app?.let { app -> scope.launch { updater.offer(app) } }
                    }
                } catch (e: BlockedException) {
                    post { listener.onConnection(Connection.BLOCKED) }
                    delay(60_000L)
                } catch (e: Exception) {
                    Log.w(App.TAG, "sync failed: $e")
                    post { listener.onConnection(Connection.OFFLINE) }
                    delay(backoff)
                    backoff = (backoff * 2).coerceAtMost(60_000L)
                }
            }
        }
    }

    fun stop() = scope.cancel()

    /** Downloads the manifest's files, the small ones first so they play
     *  while a long video still comes, retrying until all are here, then
     *  drops the files no longer needed. */
    private fun fetch(m: Manifest) {
        val previous = downloads
        downloads = scope.launch {
            // One download at a time writes a file's part.
            previous?.cancelAndJoin()
            val size = m.files.sumOf { it.size }
            fun report(error: String, coming: MediaFile? = null, have: Long = 0L) {
                val here = m.files.filter { file(it.name).exists() }
                val p = Progress(here.size, m.files.size, here.sumOf { it.size } + have, size, error, coming)
                progress = p
                post { listener.onProgress(p) }
            }
            var error = ""
            report(error)
            while (isActive) {
                var failed = false
                for (f in m.files.sortedBy { it.size }) {
                    val dest = file(f.name)
                    if (!dest.exists()) {
                        try {
                            hub.download(f, dest, alive = { isActive }) { have -> report(error, f, have) }
                        } catch (e: Exception) {
                            if (!isActive) return@launch
                            Log.w(App.TAG, "download failed: $e")
                            failed = true
                            error = (e as? DownloadException)?.reason ?: "network"
                        }
                    }
                    report(error)
                    val ready = m.files.count { file(it.name).exists() }
                    post { listener.onFiles(ready, m.files.size) }
                    if (!isActive) return@launch
                }
                if (!failed) {
                    report("")
                    break
                }
                delay(30_000L)
            }
            val keep = m.files.map { it.name }.toSet()
            media.listFiles()?.filter { it.name !in keep }?.forEach { it.delete() }
        }
    }

    private fun post(block: () -> Unit) {
        main.post(block)
    }
}
