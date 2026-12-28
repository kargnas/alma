package me.yetone.alma.threads

import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** An opened passport-shaped foldable laid out by iPhone Duo's rules (FoldLayout.kt, FoldHome.kt). */
class FoldLayoutTest {
    @Test
    fun onlyAScreenInsideThatIsWiderThanTallIsAPassports() {
        assertTrue("Galaxy Z Fold 8", isPassport(2448, 1848))
        assertTrue("Pixel Fold", isPassport(2208, 1840))
        assertFalse("Galaxy Z Fold 7", isPassport(1968, 2184))
        assertFalse("Pixel 9 Pro Fold", isPassport(2076, 2152))
        assertFalse("Galaxy Z Fold 8, folded", isPassport(1248, 1972))
    }

    @Test
    fun aWindowIsLaidOutByItsShapeAndABookByItsHinge() {
        // A Galaxy Z Fold 8 is 1088x821dp, a Duo 951x669pt.
        for ((long, short) in listOf(1088.dp to 821.dp, 951.dp to 669.dp)) {
            assertEquals(FoldLayout.Wide, FoldLayout.of(long, short, book = false))
            assertEquals(FoldLayout.Tall, FoldLayout.of(short, long, book = false))
            assertEquals(FoldLayout.Book, FoldLayout.of(long, short, book = true))
        }
        // Two thirds of the screen beside another app, half open: too narrow to split again.
        assertEquals(FoldLayout.Tall, FoldLayout.of(725.dp, 821.dp, book = true))
    }

    @Test
    fun whatTheRailHasNoRoomForWaitsInItsMore() {
        val five = FoldMetrics.button * 5 + FoldMetrics.groupGap * 4
        assertEquals(5, FoldMetrics.fitting(5, five))
        // One dp short: "…" takes the fifth place, so two wait in it.
        assertEquals(3, FoldMetrics.fitting(5, five - 1.dp))
        assertEquals(0, FoldMetrics.fitting(5, 0.dp))
    }

    @Test
    fun uprightTheListIsAwayUntilAskedForAndGoesAsAPageOpens() {
        val list = FoldListState()
        list.place(FoldLayout.Tall, null)
        assertFalse(list.shown)
        list.show()
        list.place(FoldLayout.Tall, "a")
        assertFalse(list.shown)
        list.show()
        // Drawn again with nothing changed: it stays where it was put.
        list.place(FoldLayout.Tall, "a")
        assertTrue(list.shown)
        // The open chat deleted from the list lying over it, or herdr's list picked there: the list stays.
        list.place(FoldLayout.Tall, null)
        assertTrue(list.shown)
        list.place(FoldLayout.Tall, "b")
        assertFalse(list.shown)
    }

    @Test
    fun onItsSideTheListStaysAwayUntilItIsAskedFor() {
        val list = FoldListState()
        list.place(FoldLayout.Tall, "a")
        list.place(FoldLayout.Wide, "a")
        assertTrue(list.shown)
        list.hide()
        list.place(FoldLayout.Wide, "b")
        assertFalse(list.shown)
        // Turned upright and back, it is there again.
        list.place(FoldLayout.Tall, "b")
        list.place(FoldLayout.Wide, "b")
        assertTrue(list.shown)
    }

    @Test
    fun pickingThePageAlreadyOpenPutsTheListAwayOnlyWhereItCoversIt() {
        val list = FoldListState()
        list.place(FoldLayout.Tall, "a")
        list.show()
        list.stepAside()
        assertFalse(list.shown)
        list.place(FoldLayout.Wide, "a")
        list.stepAside()
        assertTrue(list.shown)
    }

    @Test
    fun aPageTakingItsOwnPendingOnesPlaceLeavesTheListAsItIs() {
        val list = FoldListState()
        list.place(FoldLayout.Tall, "pending")
        list.show()
        list.place(FoldLayout.Tall, "real", inPlaceOf = "pending")
        assertTrue(list.shown)
        list.place(FoldLayout.Tall, "other")
        assertFalse(list.shown)
    }

    @Test
    fun puttingTheListAwayLetsGoOfItsKeyboard() {
        var let = 0
        val list = FoldListState().apply { letGo = { let++ } }
        list.hide()
        assertEquals(1, let)
        list.show()
        assertEquals(1, let)
    }
}
