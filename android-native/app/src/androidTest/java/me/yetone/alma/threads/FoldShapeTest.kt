package me.yetone.alma.threads

import android.app.UiAutomation
import android.content.Intent
import android.os.ParcelFileDescriptor
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import me.yetone.alma.app.AlmaActivity
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * An opened foldable has the iPhone Duo's layout where its screen inside is
 * wider than tall, and the two columns of a tablet where it is not, however
 * it is held. Run it on an emulator with a hinge of each shape: 2448x1848 (a
 * Galaxy Z Fold 8) and 1968x2184 (a Fold 7).
 */
@RunWith(AndroidJUnit4::class)
class FoldShapeTest {
    @get:Rule val rule = createEmptyComposeRule()
    private val instrumentation = InstrumentationRegistry.getInstrumentation()

    private fun shell(command: String) = ParcelFileDescriptor.AutoCloseInputStream(instrumentation.uiAutomation.executeShellCommand(command))
        .use { it.readBytes().decodeToString() }

    private fun posture(name: String): String? = Regex("""identifier=(\d+), name='$name'""").find(shell("cmd device_state print-states"))?.groupValues?.get(1)

    @After fun putBack() {
        instrumentation.uiAutomation.setRotation(UiAutomation.ROTATION_UNFREEZE)
        shell("cmd device_state state reset")
    }

    @Test fun theScreenInsideDecidesHoweverItIsHeld() {
        val opened = posture("OPENED")
        val half = posture("HALF_OPENED")
        assumeTrue("no hinge", opened != null && half != null)
        val (width, height) = Regex("""Physical size: (\d+)x(\d+)""").find(shell("wm size"))!!.destructured
        val duos = if (width.toInt() > height.toInt()) 1 else 0
        shell("cmd device_state state $opened")
        val app = Intent(instrumentation.targetContext, AlmaActivity::class.java)
            .putExtra("ALMA_DEV_DUO", "1").putExtra("ALMA_DEV_SCREEN", "fold").putExtra("ALMA_DEV_FOLD_OPEN", "chat")
        ActivityScenario.launch<AlmaActivity>(app).use {
            for (state in listOf(opened, half, opened)) for (turn in listOf(UiAutomation.ROTATION_FREEZE_0, UiAutomation.ROTATION_FREEZE_90)) {
                shell("cmd device_state state $state")
                instrumentation.uiAutomation.setRotation(turn)
                Thread.sleep(1500)
                assertEquals("state $state, turn $turn", duos, rule.onAllNodesWithTag("foldHome").fetchSemanticsNodes().size)
            }
        }
    }
}
