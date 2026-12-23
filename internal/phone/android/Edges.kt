package dev.mygo

import android.os.Build
import android.view.View
import android.view.ViewGroup
import android.view.Window
import androidx.core.graphics.Insets
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsAnimationCompat
import androidx.core.view.WindowInsetsCompat

/**
 * What covers the screen's edges (the system's bars, the cutout, the keyboard), left clear once,
 * by the app's outermost view, and told to nothing in it. MyGo's content, its web view and the
 * page each leave the same room otherwise: the page stood below the status bar's height twice,
 * and shrank twice, a step at a time through Go, as the keyboard came.
 *
 * As the keyboard comes the page keeps its size until the keyboard is nearly up, so nothing bare
 * is seen under it; as it goes the page is whole again at once, behind it.
 */
object Edges {
    private var frame: View? = null
    private var bars = Insets.NONE
    private var asked = 0 // the keyboard's height once it is there
    private var given = 0 // the room left for it now
    private var coming = false
    private var paper: Int? = null

    fun open() {
        val root = HostImpl.root
        root.addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
            override fun onViewAttachedToWindow(v: View) = hold(root.parent as? ViewGroup)
            override fun onViewDetachedFromWindow(v: View) {}
        })
        if (root.isAttachedToWindow) hold(root.parent as? ViewGroup)
    }

    /** The page's ground, which shows under the system's bars. */
    fun paper(color: Int) {
        paper = color
        frame?.setBackgroundColor(color)
    }

    private fun hold(v: ViewGroup?) {
        if (v == null || v === frame) return
        frame = v
        paper?.let { v.setBackgroundColor(it) }
        PluginHost.activity?.window?.let(::fast)
        val barKinds = WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
        val keys = WindowInsetsCompat.Type.ime()
        ViewCompat.setOnApplyWindowInsetsListener(v) { _, insets ->
            bars = insets.getInsets(barKinds)
            asked = insets.getInsets(keys).bottom
            if (!coming || asked < given) given = asked
            lay()
            // None left, not consumed: a web view under a consumed one keeps what it was last told.
            WindowInsetsCompat.Builder(insets).setInsets(barKinds, Insets.NONE).setInsets(keys, Insets.NONE).build()
        }
        ViewCompat.setWindowInsetsAnimationCallback(v, object : WindowInsetsAnimationCompat.Callback(DISPATCH_MODE_STOP) {
            override fun onPrepare(a: WindowInsetsAnimationCompat) {
                if (a.typeMask and keys != 0) coming = true
            }

            override fun onProgress(insets: WindowInsetsCompat, running: List<WindowInsetsAnimationCompat>): WindowInsetsCompat {
                // The page draws itself at its new size meanwhile.
                if (coming && given < asked && insets.getInsets(keys).bottom >= asked * 0.85f) settle()
                return insets
            }

            override fun onEnd(a: WindowInsetsAnimationCompat) {
                if (a.typeMask and keys == 0) return
                coming = false
                settle()
            }
        })
        ViewCompat.requestApplyInsets(v)
    }

    private fun settle() {
        given = asked
        lay()
    }

    private fun lay() {
        val v = frame ?: return
        val foot = maxOf(bars.bottom, given)
        if (v.paddingLeft != bars.left || v.paddingTop != bars.top || v.paddingRight != bars.right || v.paddingBottom != foot) {
            v.setPadding(bars.left, bars.top, bars.right, foot)
        }
    }

    /** As many frames a second as the screen has: some phones give an app that asks for none 60. */
    private fun fast(w: Window) {
        @Suppress("DEPRECATION")
        val d = w.windowManager.defaultDisplay
        val now = d.mode
        val best = d.supportedModes.filter { it.physicalWidth == now.physicalWidth && it.physicalHeight == now.physicalHeight }.maxByOrNull { it.refreshRate }
        if (best != null) w.attributes = w.attributes.apply { preferredDisplayModeId = best.modeId }
        if (Build.VERSION.SDK_INT >= 35) w.isFrameRatePowerSavingsBalanced = false
    }
}
