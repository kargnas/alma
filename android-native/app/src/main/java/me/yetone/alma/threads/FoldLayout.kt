// How an opened passport-shaped foldable lays its home out: the rules of
// iOS's DuoLayout (DuoHome.swift) and the sizes measured on an iPhone Duo.

package me.yetone.alma.threads

import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * Whether a foldable's screen, [width] by [height] as it is built, is a
 * passport's: wider than tall, as a Galaxy Z Fold 8's or an iPhone Duo's. A
 * Fold 7's is taller than wide, and its halves too narrow for a Duo's.
 */
internal fun isPassport(width: Int, height: Int): Boolean = width > height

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
        /** [book]: an upright hinge, half open. */
        fun of(width: Dp, height: Dp, book: Boolean): FoldLayout = when {
            width < height -> Tall
            book -> Book
            else -> Wide
        }
    }
}

internal object FoldMetrics {
    val list = 320.dp

    /** From the hinge of a book to the list, and to the page. */
    val hingeGap = 20.dp

    /** The rail with its margins. */
    val rail = 84.dp
    val button = 48.dp
    val railStart = 12.dp
    val railGap = 12.dp
    /** From one button of a group to the next, less the button. */
    val groupGap = 4.dp
    val tab = 50.dp
    /** The room over a list without a bar (iOS's RaisedList.air). */
    val air = 13.dp

    fun tabsHeight(tabs: Int): Dp = tab * tabs + railGap

    /** How many of [count] buttons stand in one group [room] tall; the rest wait in its "…", which takes a place too. */
    fun fitting(count: Int, room: Dp): Int {
        val places = ((room + groupGap) / (button + groupGap)).toInt()
        return if (count <= places) count else (places - 1).coerceAtLeast(0)
    }
}
