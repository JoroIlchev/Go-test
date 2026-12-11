package app.marquee.player

import android.content.Context
import android.os.Environment
import android.os.Handler
import android.os.Looper
import android.os.StatFs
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
    private val app = context.applicationContext
    /** The device's own memory for the files. */
    private val internal = File(context.filesDir, "media").apply { mkdirs() }
    /** The USB stick's or SD card's folder for the files, while Android shows one. */
    @Volatile private var external: File? = externalDir()
    /** Where the files go now; a file still in the other memory plays from
     *  there until it is copied over. */
    @Volatile private var media = internal
    @Volatile private var latest: Manifest? = null

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val main = Handler(Looper.getMainLooper())
    private var downloads: Job? = null
    @Volatile private var progress: Progress? = null

    fun file(name: String): File {
        val here = File(media, name)
        if (here.exists()) return here
        return listOfNotNull(internal, external).map { File(it, name) }.firstOrNull { it.exists() } ?: here
    }

    private fun externalDir(): File? = try {
        // The first is Android's own shared storage; the removable ones follow.
        app.getExternalFilesDirs(null).drop(1).filterNotNull().firstOrNull {
            Environment.isExternalStorageRemovable(it) && Environment.getExternalStorageState(it) == Environment.MEDIA_MOUNTED
        }?.let { File(it, "media") }?.takeIf { (it.isDirectory || it.mkdirs()) && it.canWrite() }
    } catch (e: Exception) {
        null
    }

    /** The memory the manifest asks for, or the device's own without a stick. */
    private fun wanted(m: Manifest): File = external?.takeIf { m.storage == "external" } ?: internal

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
                    external = externalDir()
                    external?.let { dir ->
                        val fs = StatFs(dir.path)
                        report.put("ext_free_bytes", fs.availableBytes).put("ext_total_bytes", fs.totalBytes)
                    }
                    report.put("storage", if (media == internal) "internal" else "external")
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
                    } else {
                        // A stick put in or taken out: the files move.
                        latest?.let { cur -> if (wanted(cur) != media) fetch(cur) }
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
        latest = m
        val previous = downloads
        downloads = scope.launch {
            // One download at a time writes a file's part.
            previous?.cancelAndJoin()
            val target = wanted(m)
            media = target
            val others = listOfNotNull(internal, external).filter { it != target }
            val size = m.files.sumOf { it.size }
            fun report(error: String, coming: MediaFile? = null, have: Long = 0L) {
                val here = m.files.filter { File(target, it.name).exists() }
                val p = Progress(here.size, m.files.size, here.sumOf { it.size } + have, size, error, coming)
                progress = p
                post { listener.onProgress(p) }
            }
            var error = ""
            report(error)
            while (isActive) {
                var failed = false
                for (f in m.files.sortedBy { it.size }) {
                    val dest = File(target, f.name)
                    if (!dest.exists()) {
                        try {
                            // The other memory has it: copying beats downloading.
                            val there = others.map { File(it, f.name) }.firstOrNull { it.exists() }
                            if (there != null) {
                                copy(there, dest, alive = { isActive }) { have -> report(error, f, have) }
                            } else {
                                hub.download(f, dest, alive = { isActive }) { have -> report(error, f, have) }
                            }
                        } catch (e: Exception) {
                            if (!isActive) return@launch
                            Log.w(App.TAG, "download failed: $e")
                            failed = true
                            error = (e as? DownloadException)?.reason ?: "network"
                        }
                    }
                    report(error)
                    val ready = m.files.count { File(target, it.name).exists() }
                    post { listener.onFiles(ready, m.files.size) }
                    if (!isActive) return@launch
                }
                if (!failed) {
                    report("")
                    break
                }
                delay(30_000L)
            }
            // Everything is here: what the manifest no longer has goes, and so
            // does every copy in the other memory.
            val keep = m.files.map { it.name }.toSet()
            target.listFiles()?.filter { it.name !in keep }?.forEach { it.delete() }
            others.forEach { dir -> dir.listFiles()?.forEach { it.delete() } }
        }
    }

    /** Copies a file between the memories through a .part, as a download does. */
    private fun copy(from: File, dest: File, alive: () -> Boolean, progress: (Long) -> Unit) {
        val part = File(dest.path + ".part")
        if (dest.parentFile!!.usableSpace < from.length() + 20L * 1024 * 1024) {
            throw DownloadException("no_space", "${dest.name}: no room to copy")
        }
        try {
            from.inputStream().use { input ->
                part.outputStream().use { out ->
                    val buf = ByteArray(256 * 1024)
                    var have = 0L
                    var told = 0L
                    while (true) {
                        if (!alive()) throw java.io.IOException("${dest.name}: stopped")
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        have += n
                        if (have - told >= 4L * 1024 * 1024) {
                            told = have
                            progress(have)
                        }
                    }
                }
            }
            if (part.length() != from.length() || !part.renameTo(dest)) throw java.io.IOException("${dest.name}: copy failed")
        } catch (e: Exception) {
            part.delete()
            throw e
        }
    }

    private fun post(block: () -> Unit) {
        main.post(block)
    }
}
