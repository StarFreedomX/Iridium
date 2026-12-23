package dev.mygo

import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.webkit.CookieManager
import org.json.JSONObject

/** What internal/phone asks of the system. */
class IridiumPlugin : MyGoPlugin {
    init {
        Edges.open()
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        try {
            reply.success(answer(method, args))
        } catch (e: Exception) {
            reply.failure(PluginFailure(e.toString(), method))
        }
    }

    private fun answer(method: String, args: JSONObject): JSONObject? {
        when (method) {
            "cookies" -> return JSONObject().put("cookies", CookieManager.getInstance().getCookie(args.getString("url")) ?: "")
            "model" -> return JSONObject().put("model", Build.MODEL ?: "")
            "paper" -> Edges.paper(Color.parseColor(args.getString("color")))
            "leave" -> PluginHost.activity?.moveTaskToBack(true)
            "browse" -> browse(args.getString("url"))
            "front" -> front()
            "noticeSettings" -> show(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, PluginHost.context.packageName))
            "noticesOpen" -> Notices.open(args)
            "noticesAllowed" -> return JSONObject().put("allowed", Notices.allowed())
            "notice" -> Notices.show(args)
            "noticeRemove" -> Notices.remove(args.getString("id"))
            "keep" -> Notices.keep(args.getBoolean("on"))
            else -> throw IllegalArgumentException("no method")
        }
        return null
    }

    private fun show(i: Intent) {
        val a = PluginHost.activity
        if (a != null) a.startActivity(i) else PluginHost.context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /**
     * The page over the app, in its own task, as a custom tab where the browser has them (the
     * extra alone makes one; no androidx.browser): front puts it away.
     */
    private fun browse(url: String) = show(
        Intent(Intent.ACTION_VIEW, Uri.parse(url))
            .putExtras(Bundle().apply { putBinder("android.support.customtabs.extra.SESSION", null) })
    )

    /** What is over the app in its task goes. A browser with a task of its own stays in front: its page has the way back. */
    private fun front() {
        val a = PluginHost.activity ?: return
        a.startActivity(Intent(a, MyGoActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP))
    }
}
