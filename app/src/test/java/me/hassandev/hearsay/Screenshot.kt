package me.hassandev.hearsay

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Looper
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import androidx.test.core.app.ActivityScenario
import androidx.test.core.app.ApplicationProvider
import java.io.File
import java.time.Duration
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadows.ShadowDialog

/**
 * Opens the real home screen with made-up paired computers, taps through it and saves a PNG, with no
 * phone or emulator. Not a real test: skipped unless SHOT_OUT is set. Use scripts/screenshot.sh.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w411dp-h914dp-420dpi")
class Screenshot {
    @Test fun save() {
        val out = System.getenv("SHOT_OUT")
        assumeTrue("only for scripts/screenshot.sh", !out.isNullOrEmpty())
        if (System.getenv("SHOT_DARK") == "1") RuntimeEnvironment.setQualifiers("+night")
        val app = ApplicationProvider.getApplicationContext<Application>()
        shadowOf(app.packageManager).setInstallSourceInfo(app.packageName, null, null)
        val paired = PairedComputers(app)
        if (System.getenv("SHOT_SCREEN") != "new") {
            paired.add("3f9a1c0b7d2e", "desk")
            paired.add("a81e55c2904f", "laptop")
        }
        ActivityScenario.launch(HomeActivity::class.java).onActivity { activity ->
            settle()
            for (label in System.getenv("SHOT_TAPS").orEmpty().split('\n').filter { it.isNotBlank() }) {
                val root = ShadowDialog.getLatestDialog()?.takeIf { it.isShowing }?.window?.decorView ?: activity.window.decorView
                val target = views(root).firstOrNull { it.isShown && it.hasOnClickListeners() && (it as? TextView)?.text.toString() == label }
                    ?: error("nothing to tap named \"$label\". On screen: ${views(root).filter { it.hasOnClickListeners() }.mapNotNull { (it as? TextView)?.text }}")
                target.performClick()
                settle()
            }
            val screen = activity.window.decorView
            val png = Bitmap.createBitmap(screen.width, screen.height, Bitmap.Config.ARGB_8888)
            val canvas = Canvas(png)
            screen.draw(canvas)
            // A dialog is a window of its own: dim the screen and draw it in the middle, as Android does.
            ShadowDialog.getLatestDialog()?.takeIf { it.isShowing }?.window?.decorView?.let {
                canvas.drawColor(0x99000000.toInt())
                canvas.translate((screen.width - it.width) / 2f, (screen.height - it.height) / 2f)
                it.draw(canvas)
            }
            File(out!!).outputStream().use { png.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
    }

    private fun settle() = shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(500))

    private fun views(v: View): List<View> = listOf(v) + ((v as? ViewGroup)?.let { g -> (0 until g.childCount).flatMap { views(g.getChildAt(it)) } } ?: emptyList())
}
