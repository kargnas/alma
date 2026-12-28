// How an opened foldable lays its home out: the rules of iOS's DuoLayout
// (DuoHome.swift) and the sizes measured on an iPhone Duo.

package me.yetone.alma.threads

import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.min

enum class FoldLayout {
    /** Taller than wide: the page has the window, the list slides in over it. */
    Tall,

    /** Wider than tall: the list beside the page, the buttons down the rail. */
    Wide,

    /** Half open like a book: the list and the page either side of the hinge. */
    Book;

    /** The page's buttons and the tabs stand down the window's right edge. */
    val railed: Boolean get() = this != Tall

    companion object {
        /**
         * [book]: an upright hinge, half open. It comes before the shape: a
         * Galaxy Z Fold opens upright with its hinge upright too, where a
         * Duo's hinge is only upright in a window wider than tall.
         */
        fun of(width: Dp, height: Dp, book: Boolean): FoldLayout = when {
            book -> Book
            width < height -> Tall
            else -> Wide
        }
    }
}

internal object FoldMetrics {
    val list = 320.dp
    /** The least a list is given, and the most of the window it takes beside a page. */
    private val leastList = 260.dp
    private const val MOST_OF_WINDOW = 0.4f

    val button = 48.dp
    val railStart = 12.dp
    val railGap = 12.dp
    /** From one button of a group to the next, less the button. */
    val groupGap = 4.dp
    val tab = 50.dp
    /** The room over a list without a bar (iOS's RaisedList.air). */
    val air = 13.dp

    fun listWidth(window: Dp): Dp = min(list, maxOf(leastList, window * MOST_OF_WINDOW))

    /**
     * The rail with its margins, 84dp on a Duo. A Galaxy Z Fold's half is
     * 375dp where a Duo's is 475, and the page beside the rail had no room
     * for the composer's tools: in the book the rail keeps to its buttons.
     */
    fun railWidth(layout: FoldLayout): Dp = when (layout) {
        FoldLayout.Tall -> 0.dp
        FoldLayout.Wide -> 84.dp
        FoldLayout.Book -> 68.dp
    }

    fun tabsHeight(tabs: Int): Dp = tab * tabs + railGap

    /** How many of [count] buttons stand in one group [room] tall; the rest wait in its "…", which takes a place too. */
    fun fitting(count: Int, room: Dp): Int {
        val places = ((room + groupGap) / (button + groupGap)).toInt()
        return if (count <= places) count else (places - 1).coerceAtLeast(0)
    }
}
