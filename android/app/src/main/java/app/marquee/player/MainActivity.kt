package app.marquee.player

import android.app.Activity
import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.ActivityInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.content.res.Resources
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.text.InputType
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** The whole player: the stage plays content, the status screen covers it
 *  whenever there is nothing to play. Holding a click (or a finger, or OK on
 *  a remote) for 3 seconds anywhere opens the settings, as do the Menu key
 *  and Back pressed 5 times. */
class MainActivity : Activity(), Syncer.Listener {
    private lateinit var settings: Settings
    private lateinit var status: StatusView
    private lateinit var root: FrameLayout
    /** Turns [root] for a screen mounted turned. */
    private lateinit var turn: TurnLayout
    /** The orientation the screen is set up for now. */
    private var orientation = ""
    private var stage: Stage? = null
    private var syncer: Syncer? = null
    private var hub: Hub? = null

    private var manifest: Manifest? = null
    private var connection = Syncer.Connection.OK
    private var files = 0 to 0
    private var percent = 0
    private var coming = ""
    private var playing = false

    private val main = Handler(Looper.getMainLooper())
    private val openSettings = Runnable { showSettings() }
    private var dialog: AlertDialog? = null
    /** Texts in the language the hub chose, whatever the system's is. */
    private lateinit var texts: Resources
    private var backs = 0
    private var firstBack = 0L
    /** "Later" on the permissions question holds until the next start. */
    private var permsLater = false
    /** Gone to Android's home screen settings: back from there, go to the home screen chosen. */
    private var choosingHome = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        settings = Settings(this)
        useLang(settings.lang)
        status = StatusView(this)
        root = FrameLayout(this)
        turn = TurnLayout(this)
        turn.addView(root)
        setContentView(turn)
        root.addView(status, FrameLayout.LayoutParams(-1, -1))
        start()
        Watch.start(this)
    }

    override fun onResume() {
        super.onResume()
        askPerms()
    }

    /** Asks once per start for what the device needs to run on its own. */
    private fun askPerms() {
        if (permsLater || settings.hubUrl.isEmpty() || dialog?.isShowing == true) return
        val start = Perms.canStartItself(this)
        val install = Perms.canInstall(this)
        if (start && install) return
        val lines = listOfNotNull(
            tr(R.string.perm_start).takeIf { !start },
            tr(R.string.perm_install).takeIf { !install },
        )
        dialog = AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
            .setTitle(tr(R.string.perm_title))
            .setMessage(lines.joinToString("\n\n"))
            .setPositiveButton(tr(R.string.allow)) { _, _ ->
                if (!start) Perms.allowStart(this) else Perms.allowInstall(this)
            }
            .setNegativeButton(tr(R.string.later)) { _, _ -> permsLater = true }
            .show()
    }

    private fun start() {
        stop()
        val url = settings.hubUrl
        footer()
        if (url.isEmpty()) {
            status.show(tr(R.string.welcome), tr(R.string.setup), tr(R.string.enter_hub), 0.09f)
            main.post { showSettings() }
            return
        }
        val h = Hub(url, settings.deviceId)
        hub = h
        val s = Syncer(this, h, this)
        syncer = s
        manifest = s.cached()
        manifest?.let { orient(it.orientation) }
        newStage()
        s.start()
    }

    private fun stop() {
        syncer?.stop()
        syncer = null
        dropStage()
    }

    /** Builds the stage afresh and plays what the manifest says now. */
    private fun newStage() {
        val h = hub ?: return
        val s = syncer ?: return
        val st = Stage(this, turn.degrees != 0, h::now, s::file) { on -> playing = on; render() }
        stage = st
        root.addView(st.view, 0, FrameLayout.LayoutParams(-1, -1))
        manifest?.let { st.show(it) }
        render()
    }

    private fun dropStage() {
        stage?.let {
            it.release()
            root.removeView(it.view)
        }
        stage = null
        playing = false
    }

    // Away from the screen (Android's settings, another app) nothing plays:
    // a video going on without its surface comes back as green flashes on
    // some boxes. Back on the screen the stage starts clean; syncing goes on.
    override fun onStart() {
        super.onStart()
        // Back from choosing another home screen comes here, not to it: go there.
        if (choosingHome) {
            choosingHome = false
            val chosen = defaultHome()
            if (chosen != null && chosen != packageName && chosen != "android" && toHome(chosen)) return
        }
        if (stage == null) newStage()
    }

    override fun onStop() {
        dropStage()
        super.onStop()
    }

    override fun onDestroy() {
        stop()
        super.onDestroy()
    }

    private fun useLang(lang: String) {
        val conf = Configuration(resources.configuration)
        conf.setLocale(Locale(lang))
        texts = createConfigurationContext(conf).resources
    }

    private fun tr(id: Int, vararg args: Any): String = texts.getString(id, *args)

    private fun footer() {
        status.footer("Marquee Player ${BuildConfig.VERSION_NAME} · ${settings.hubUrl.ifEmpty { tr(R.string.no_hub) }}")
    }

    override fun onManifest(m: Manifest) {
        if (m.lang.isNotEmpty() && m.lang != settings.lang) {
            settings.lang = m.lang
            useLang(m.lang)
            footer()
        }
        manifest = m
        if (orient(m.orientation) && stage != null) {
            // The video view differs on a turned screen: build the stage anew.
            dropStage()
            newStage()
        } else {
            stage?.show(m)
        }
        render()
    }

    /** Sets the screen up as the hub says; true if the picture's turn changed. */
    private fun orient(o: String): Boolean {
        if (o == orientation) return false
        orientation = o
        requestedOrientation = when (o) {
            "landscape" -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
            "portrait" -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT
            else -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        }
        val degrees = when (o) {
            "rotate90" -> 90
            "rotate180" -> 180
            "rotate270" -> 270
            else -> 0
        }
        val changed = (degrees != 0) != (turn.degrees != 0)
        turn.degrees = degrees
        return changed
    }

    override fun onConnection(state: Syncer.Connection) {
        connection = state
        render()
    }

    override fun onFiles(ready: Int, total: Int) {
        files = ready to total
        stage?.fileReady()
        render()
    }

    override fun onProgress(p: Syncer.Progress) {
        percent = p.percent
        coming = p.current?.title ?: ""
        if (!playing) render()
    }

    /** What the status screen says, or hides it while content plays. */
    private fun render() {
        val m = manifest
        status.visibility = if (playing && connection != Syncer.Connection.BLOCKED) View.GONE else View.VISIBLE
        when {
            connection == Syncer.Connection.BLOCKED ->
                status.show("", tr(R.string.blocked), tr(R.string.blocked_hint), 0.09f)
            m == null && connection == Syncer.Connection.OFFLINE ->
                status.show(tr(R.string.offline), settings.hubUrl.removePrefix("http://"), tr(R.string.offline_hint), 0.07f)
            m == null -> status.show("", tr(R.string.connecting), "", 0.09f)
            m.status == "pending" ->
                status.show(tr(R.string.pairing_code), m.pairingCode, tr(R.string.pairing_hint))
            // The saved campaign plays offline by the device's clock; a wrong
            // clock is the usual reason it does not, so show it.
            connection == Syncer.Connection.OFFLINE ->
                status.show(tr(R.string.offline), m.name.ifEmpty { tr(R.string.no_name) },
                    tr(R.string.offline_cached, SimpleDateFormat("dd.MM.yyyy HH:mm", Locale.US).format(Date(hub?.now() ?: 0L))), 0.08f)
            files.second > 0 && files.first < files.second && m.segmentAt(hub?.now() ?: 0L) != null ->
                status.show(tr(R.string.downloading), tr(R.string.files_of, files.first, files.second) + " · $percent%",
                    coming.ifEmpty { m.name }, 0.12f)
            else ->
                status.show(tr(R.string.paired), m.name.ifEmpty { tr(R.string.no_name) },
                    listOf(m.site, tr(R.string.waiting)).filter { it.isNotEmpty() }.joinToString(" · "), 0.08f)
        }
    }

    override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN -> main.postDelayed(openSettings, 3000)
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> main.removeCallbacks(openSettings)
        }
        return super.dispatchTouchEvent(ev)
    }

    /** The remote: OK held for 3 s, Menu or Settings, or Back 5 times within
     *  3 s open the settings. Back alone does nothing: a player has nowhere
     *  to go back to. */
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        val up = event.action == KeyEvent.ACTION_UP
        when (event.keyCode) {
            KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER, KeyEvent.KEYCODE_BUTTON_A -> {
                if (up) main.removeCallbacks(openSettings)
                else if (event.repeatCount == 0) main.postDelayed(openSettings, 3000)
            }
            KeyEvent.KEYCODE_MENU, KeyEvent.KEYCODE_SETTINGS, KeyEvent.KEYCODE_S -> if (up) showSettings()
            KeyEvent.KEYCODE_BACK -> if (up) {
                val now = SystemClock.uptimeMillis()
                if (now - firstBack > 3000) {
                    firstBack = now
                    backs = 0
                }
                if (++backs >= 5) {
                    backs = 0
                    showSettings()
                }
            }
            else -> return super.dispatchKeyEvent(event)
        }
        return true
    }

    private fun showSettings() {
        if (dialog?.isShowing == true) return
        val pad = (resources.displayMetrics.density * 20).toInt()
        val input = EditText(this).apply {
            setText(settings.hubUrl.ifEmpty { Settings.DEFAULT_HUB })
            setSelection(text.length)
            // The dialog puts the cursor back at the start when it focuses the
            // field; at the end, typing adds to the address instead of before it.
            setOnFocusChangeListener { v, has -> if (has) v.post { setSelection(text.length) } }
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
            hint = Settings.DEFAULT_HUB
            setSingleLine()
        }
        val about = TextView(this).apply {
            text = tr(R.string.about, settings.deviceId.take(8).uppercase(), BuildConfig.VERSION_NAME)
            alpha = 0.7f
            setPadding(0, pad / 2, 0, 0)
        }
        val box = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad / 2, pad, 0)
            addView(TextView(this@MainActivity).apply { text = tr(R.string.hub_label) })
            addView(input)
            addView(about)
            if (!Perms.canStartItself(this@MainActivity)) addView(action(R.string.allow_start) { Perms.allowStart(this@MainActivity) })
            if (!Perms.canInstall(this@MainActivity)) addView(action(R.string.allow_install) { Perms.allowInstall(this@MainActivity) })
            if (otherHomes().isNotEmpty()) addView(action(R.string.to_android) { toHome(otherHomes().first()) })
            addView(leaveButton(R.string.exit, android.provider.Settings.ACTION_SETTINGS))
            addView(leaveButton(R.string.home_settings, android.provider.Settings.ACTION_HOME_SETTINGS))
        }
        dialog = AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
            .setTitle(tr(R.string.settings_title))
            .setView(box)
            .setPositiveButton(tr(R.string.save)) { _, _ ->
                val changed = Settings.normalizeHub(input.text.toString()) != settings.hubUrl
                settings.hubUrl = input.text.toString()
                if (changed) {
                    manifest = null
                    connection = Syncer.Connection.OK
                    start()
                }
                main.post { askPerms() }
            }
            .setNegativeButton(tr(R.string.cancel), null)
            .show()
    }

    /** The player is the home screen, so Home brings it back: these open
     *  Android's settings (Wi-Fi, apps) or let another home screen take over. */
    private fun leaveButton(label: Int, action: String) = action(label) {
        choosingHome = action == android.provider.Settings.ACTION_HOME_SETTINGS
        try {
            startActivity(Intent(action).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        } catch (e: ActivityNotFoundException) {
            startActivity(Intent(android.provider.Settings.ACTION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
    }

    private fun homeIntent() = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME)

    /** The package of the home screen Android starts on Home; "android" while it would ask. */
    private fun defaultHome(): String? =
        packageManager.resolveActivity(homeIntent(), PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.packageName

    /** Home screens other than the player, the device's own first. */
    private fun otherHomes(): List<String> = packageManager.queryIntentActivities(homeIntent(), 0)
        .filter { it.activityInfo.packageName != packageName }
        .sortedByDescending { it.activityInfo.applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM != 0 }
        .map { it.activityInfo.packageName }
        .distinct()

    /** Opens that home screen once; the player stays the home screen if it is one. */
    private fun toHome(pkg: String): Boolean = try {
        startActivity(homeIntent().setPackage(pkg).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        true
    } catch (e: ActivityNotFoundException) {
        false
    }

    private fun action(label: Int, run: () -> Unit) = Button(this).apply {
        text = tr(label)
        isAllCaps = false
        setOnClickListener {
            dialog?.dismiss()
            run()
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) immersive()
    }

    @Suppress("DEPRECATION")
    private fun immersive() {
        window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or
            View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or
            View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION or
            View.SYSTEM_UI_FLAG_LAYOUT_STABLE
    }
}
