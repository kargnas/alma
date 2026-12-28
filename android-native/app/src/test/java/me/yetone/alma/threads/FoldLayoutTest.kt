package me.yetone.alma.threads

import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** An opened foldable laid out by iPhone Duo's rules (FoldLayout.kt, FoldHome.kt). */
class FoldLayoutTest {
    @Test
    fun aWindowIsLaidOutByItsShapeAndABookByItsHinge() {
        // A Galaxy Z Fold 7 is 750x832dp, a Duo 669x951pt.
        assertEquals(FoldLayout.Tall, FoldLayout.of(750.dp, 832.dp, book = false))
        assertEquals(FoldLayout.Wide, FoldLayout.of(832.dp, 750.dp, book = false))
        assertEquals(FoldLayout.Tall, FoldLayout.of(669.dp, 951.dp, book = false))
        assertEquals(FoldLayout.Wide, FoldLayout.of(951.dp, 669.dp, book = false))
        // Half open it is a book though the window is taller than wide.
        assertEquals(FoldLayout.Book, FoldLayout.of(750.dp, 832.dp, book = true))
    }

    @Test
    fun theListLeavesTheNarrowerWindowMoreOfItself() {
        assertEquals(320.dp, FoldMetrics.listWidth(951.dp))
        assertEquals(320.dp, FoldMetrics.listWidth(832.dp))
        assertEquals(300f, FoldMetrics.listWidth(750.dp).value, 0.01f)
        assertEquals(260.dp, FoldMetrics.listWidth(620.dp))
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
    fun uprightTheListIsThereUntilAPageOpens() {
        val list = FoldListState()
        list.place(FoldLayout.Tall, null)
        assertTrue(list.shown)
        list.place(FoldLayout.Tall, "a")
        assertFalse(list.shown)
        list.show()
        // Drawn again with nothing changed: it stays where it was put.
        list.place(FoldLayout.Tall, "a")
        assertTrue(list.shown)
        list.place(FoldLayout.Tall, "b")
        assertFalse(list.shown)
        list.place(FoldLayout.Tall, null)
        assertTrue(list.shown)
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
