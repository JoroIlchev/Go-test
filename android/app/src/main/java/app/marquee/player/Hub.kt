package app.marquee.player

import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

class BlockedException : IOException("the device is blocked in the hub")

/** A download that failed, with why in a word the hub shows: "no_space",
 *  "hub" (the hub did not give the file) or "checksum". */
class DownloadException(val reason: String, message: String) : IOException(message)

/** Talks to the hub: the sync call and file downloads. */
class Hub(private val base: String, private val deviceId: String) {
    private val client = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        // The hub holds a waiting sync for up to 50 s.
        .readTimeout(80, TimeUnit.SECONDS)
        .build()

    /** Hub clock minus ours, from the Date header: schedules follow the hub
     *  even when the device's clock is wrong. */
    @Volatile
    var clockOffset = 0L
        private set

    fun now() = System.currentTimeMillis() + clockOffset

    /** Reports the device and returns the manifest. With [wait] the hub answers
     *  when the manifest differs from [version], or after about 50 s. */
    fun sync(info: JSONObject, version: String, wait: Boolean): Pair<Manifest, String> {
        val body = JSONObject().put("info", info).put("version", version).put("wait", wait)
        val req = Request.Builder()
            .url("$base/api/v1/sync")
            .header("X-Device-Id", deviceId)
            .post(body.toString().toRequestBody("application/json".toMediaType()))
            .build()
        client.newCall(req).execute().use { resp ->
            if (resp.code == 403) throw BlockedException()
            if (!resp.isSuccessful) throw IOException("hub answered ${resp.code}")
            resp.headers.getDate("Date")?.let { clockOffset = it.time - System.currentTimeMillis() }
            val raw = resp.body?.string() ?: throw IOException("empty answer")
            return Manifest.parse(raw) to raw
        }
    }

    /** Downloads [f] into [dest], checking its SHA-256. What arrived before a
     *  broken connection stays in a .part file and the next try goes on from
     *  there, so a long video on a weak network gets there in the end.
     *  [progress] hears the bytes on disk as they grow; [alive] false stops. */
    fun download(f: MediaFile, dest: File, alive: () -> Boolean = { true }, progress: (Long) -> Unit = {}) {
        val part = File(dest.path + ".part")
        var have = if (part.exists()) part.length() else 0L
        if (f.size > 0 && have > f.size) {
            part.delete()
            have = 0L
        }
        // Room for the rest and a little more, so Android is not left full.
        val need = f.size - have + 20L * 1024 * 1024
        if (f.size > 0 && dest.parentFile!!.usableSpace < need) {
            throw DownloadException("no_space", "${f.name}: ${dest.parentFile!!.usableSpace} bytes free, $need needed")
        }
        progress(have)
        if (f.size > 0 && have == f.size) {
            finish(f, part, dest, hash(part))
            return
        }
        val req = Request.Builder().url(f.url).apply { if (have > 0) header("Range", "bytes=$have-") }.build()
        client.newCall(req).execute().use { resp ->
            if (resp.code == 416) {
                part.delete()
                throw DownloadException("hub", "${f.name}: range from $have refused, starting over")
            }
            if (!resp.isSuccessful) throw DownloadException("hub", "${f.name}: hub answered ${resp.code}")
            // 206 goes on from the part; 200 is the whole file again.
            val resume = resp.code == 206 && resp.header("Content-Range")?.startsWith("bytes $have-") == true
            val digest = if (resume) hash(part) else MessageDigest.getInstance("SHA-256")
            if (!resume) have = 0L
            resp.body!!.byteStream().use { input ->
                java.io.FileOutputStream(part, resume).use { out ->
                    val buf = ByteArray(64 * 1024)
                    var told = have
                    while (true) {
                        if (!alive()) throw IOException("${f.name}: stopped")
                        val n = input.read(buf)
                        if (n < 0) break
                        digest.update(buf, 0, n)
                        out.write(buf, 0, n)
                        have += n
                        if (have - told >= 1024 * 1024) {
                            told = have
                            progress(have)
                        }
                    }
                }
            }
            progress(have)
            finish(f, part, dest, digest)
        }
    }

    private fun hash(part: File): MessageDigest {
        val digest = MessageDigest.getInstance("SHA-256")
        part.inputStream().use { input ->
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                digest.update(buf, 0, n)
            }
        }
        return digest
    }

    private fun finish(f: MediaFile, part: File, dest: File, digest: MessageDigest) {
        val sum = digest.digest().joinToString("") { "%02x".format(it) }
        if (f.sha256.isNotEmpty() && sum != f.sha256) {
            part.delete()
            throw DownloadException("checksum", "${f.name}: checksum mismatch")
        }
        if (!part.renameTo(dest)) {
            throw IOException("${f.name}: could not store")
        }
    }
}
