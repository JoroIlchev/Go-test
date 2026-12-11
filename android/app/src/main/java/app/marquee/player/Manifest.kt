package app.marquee.player

import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Locale

/** What the hub tells the player to show; see the hub's internal/player/api.go. */
data class Manifest(
    val version: String,
    val status: String, // pending | active
    /** How to turn the picture: "" as Android has it, "landscape"/"portrait"
     *  held so, or "rotate90"/"rotate180"/"rotate270" for a turned screen. */
    val orientation: String,
    /** Where to keep the files: "" the device's own memory, "external" a
     *  USB stick or SD card while Android shows one. */
    val storage: String = "",
    val pairingCode: String,
    val name: String,
    val site: String,
    /** Language of the player's own screens, chosen on the hub: "bg" or "en" ("" from older hubs). */
    val lang: String,
    /** The hub's time zone (e.g. "Europe/Sofia"): the clock shows time in it. */
    val timezone: String,
    val segments: List<Segment>,
    /** Side zones the items refer to (Item.zone, 1-based). */
    val zones: List<Zone>,
    val files: List<MediaFile>,
    /** The player version on the hub. */
    val app: MediaFile?,
) {
    /** The segment playing at [now] (hub time), if any. */
    fun segmentAt(now: Long): Segment? = segments.lastOrNull { it.start <= now && (it.end == null || now < it.end) }

    companion object {
        fun parse(json: String): Manifest {
            val o = JSONObject(json)
            return Manifest(
                version = o.optString("version"),
                status = o.optString("status"),
                orientation = o.optString("orientation"),
                storage = o.optString("storage"),
                pairingCode = o.optString("pairing_code"),
                name = o.optString("name"),
                site = o.optString("site"),
                lang = o.optString("lang"),
                timezone = o.optString("timezone"),
                segments = o.optJSONArray("segments").objects().map { s ->
                    Segment(
                        start = parseTime(s.optString("start")) ?: 0L,
                        end = parseTime(s.optString("end")),
                        items = s.optJSONArray("items").objects().map(::item),
                        audio = s.optString("audio").ifEmpty { null },
                    )
                },
                zones = o.optJSONArray("zones").objects().map {
                    Zone(it.optString("side"), it.optInt("percent"), it.optJSONArray("items").objects().map(::item))
                },
                files = o.optJSONArray("files").objects().map {
                    MediaFile(
                        name = it.optString("name"),
                        url = it.optString("url"),
                        sha256 = it.optString("sha256"),
                        size = it.optLong("size"),
                        kind = it.optString("kind"),
                        title = it.optString("title"),
                    )
                },
                app = o.optJSONObject("app")?.let {
                    MediaFile(name = "marquee-player.apk", url = it.optString("url"), sha256 = it.optString("sha256"),
                        size = it.optLong("size"), kind = "app")
                },
            )
        }

        private fun item(o: JSONObject) =
            Item(o.optString("file"), o.optLong("duration_ms"), o.optString("fit", "meet"), o.optInt("zone"),
                o.optJSONObject("clock")?.let { Clock(it.optString("corner"), it.optString("size"), it.optBoolean("date")) })

        private fun JSONArray?.objects(): List<JSONObject> =
            if (this == null) emptyList() else (0 until length()).map { getJSONObject(it) }

        /** RFC 3339 as the hub writes it ("2026-11-12T08:00:00+02:00" or "...Z"). */
        private fun parseTime(s: String): Long? {
            if (s.isEmpty()) return null
            return try {
                SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US).parse(s)?.time
            } catch (e: Exception) {
                null
            }
        }
    }
}

data class Segment(val start: Long, val end: Long?, val items: List<Item>, val audio: String?)

/** One entry of the loop. durationMs 0: a video plays to its end. zone: the
 *  side zone shown while it plays (1-based into Manifest.zones), 0 for none. */
data class Item(val file: String, val durationMs: Long, val fit: String, val zone: Int = 0, val clock: Clock? = null)

/** The time drawn over a [corner] (tl, tr, bl, br) while an item plays; [size] s, m or l. */
data class Clock(val corner: String, val size: String, val date: Boolean)

/** A strip along one side of the screen (left, right, top, bottom) taking
 *  [percent] of its width or height; its pictures loop beside the playlist. */
data class Zone(val side: String, val percent: Int, val items: List<Item>)

data class MediaFile(val name: String, val url: String, val sha256: String, val size: Long, val kind: String, val title: String = "")
