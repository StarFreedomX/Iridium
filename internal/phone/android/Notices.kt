package dev.mygo

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.BitmapFactory
import android.graphics.drawable.Icon
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.util.Base64
import android.util.Log
import org.json.JSONObject

/** The app's notifications (internal/osnotice): each named by its ID, its keys told to Go. */
object Notices {
    private const val ASKS = "asks"
    private const val TOLD = "told"
    private const val KEPT = "kept"

    /** Go hears the keys: false in a process the system started for one, with no app in it. */
    private var open = false
    private var asked = false
    private var keptText = ""
    private lateinit var icon: Icon

    private val app: Context get() = PluginHost.context
    private val manager get() = app.getSystemService(NotificationManager::class.java)

    /** The kinds as the system's settings list them, and the picture in the status bar. */
    fun open(args: JSONObject) {
        val png = Base64.decode(args.getString("icon"), Base64.DEFAULT)
        icon = Icon.createWithBitmap(BitmapFactory.decodeByteArray(png, 0, png.size))
        keptText = args.getString("keptText")
        manager.createNotificationChannels(
            listOf(
                NotificationChannel(ASKS, args.getString("asks"), NotificationManager.IMPORTANCE_HIGH),
                NotificationChannel(TOLD, args.getString("told"), NotificationManager.IMPORTANCE_HIGH),
                NotificationChannel(KEPT, args.getString("kept"), NotificationManager.IMPORTANCE_LOW).apply { setShowBadge(false) },
            )
        )
        open = true
    }

    fun allowed() = manager.areNotificationsEnabled()

    private fun openApp(id: String?): PendingIntent {
        val i = Intent(app, MyGoActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        // As MyGo's own say they are pressed (MyGoActivity.openIntent).
        if (id != null) i.setData(Uri.fromParts("notice", id, null)).putExtra("mygo.notification", id)
        return PendingIntent.getActivity(app, 0, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    fun show(args: JSONObject) {
        val id = args.getString("id")
        val text = args.getString("body")
        val b = Notification.Builder(app, if (args.getBoolean("ask")) ASKS else TOLD)
            .setSmallIcon(icon)
            .setContentTitle(args.getString("title"))
            .setContentText(text)
            .setSubText(args.getString("subtitle"))
            .setStyle(Notification.BigTextStyle().bigText(text))
            .setContentIntent(openApp(id))
            .setAutoCancel(true)
            .setOnlyAlertOnce(true)
        args.optString("face").takeIf { it.isNotEmpty() }?.let {
            val f = Base64.decode(it, Base64.DEFAULT)
            BitmapFactory.decodeByteArray(f, 0, f.size)?.let(b::setLargeIcon)
        }
        val keys = args.optJSONArray("keys")
        for (n in 0 until (keys?.length() ?: 0)) {
            val k = keys!!.getJSONObject(n)
            val press = Intent(app, NoticeKeys::class.java).setData(Uri.fromParts("notice", id, k.getString("id")))
            val pi = PendingIntent.getBroadcast(app, 0, press, PendingIntent.FLAG_IMMUTABLE)
            b.addAction(Notification.Action.Builder(null as Icon?, k.getString("label"), pi).build())
        }
        manager.notify(id, 0, b.build())
    }

    fun remove(id: String) = manager.cancel(id, 0)

    fun pressed(at: Uri) {
        if (!open) return // nobody to answer: it stays, and pressed itself opens the app
        val id = at.schemeSpecificPart
        remove(id)
        PluginHost.emit("iridium", "notice", JSONObject().put("id", id).put("key", at.fragment))
    }

    /** Has the system keep the app running out of sight, or no more; first asks for the right to notify. */
    fun keep(on: Boolean) {
        if (!open) return
        if (on && !allowed() && !asked && Build.VERSION.SDK_INT >= 33 && PluginHost.activity != null) {
            asked = true
            PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { keep(on) }
            return
        }
        val i = Intent(app, KeepService::class.java)
        if (!on || !allowed()) {
            app.stopService(i)
            return
        }
        if (KeepService.up) return
        try {
            app.startForegroundService(i)
        } catch (e: IllegalStateException) {
            Log.w("iridium", "not kept running", e) // out of sight already: tried again in front
        }
    }

    fun kept(): Notification = Notification.Builder(app, KEPT)
        .setSmallIcon(icon)
        .setContentTitle(keptText)
        .setContentIntent(openApp(null))
        .setOngoing(true)
        .build()
}

/** A key of a notification, pressed. */
class NoticeKeys : BroadcastReceiver() {
    override fun onReceive(c: Context, i: Intent) {
        i.data?.let(Notices::pressed)
    }
}

/** While it is up, the app runs out of sight and hears its Iridiums. */
class KeepService : Service() {
    override fun onBind(i: Intent?): IBinder? = null

    override fun onStartCommand(i: Intent?, flags: Int, id: Int): Int {
        if (Build.VERSION.SDK_INT >= 34) startForeground(1, Notices.kept(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        else startForeground(1, Notices.kept())
        up = true
        return START_NOT_STICKY // the process gone, so is Go: started again there would be nothing to run
    }

    override fun onDestroy() {
        up = false
        super.onDestroy()
    }

    companion object {
        var up = false
    }
}
