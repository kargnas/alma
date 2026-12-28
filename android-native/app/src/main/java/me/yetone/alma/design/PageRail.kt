// The rail down the right edge of an opened foldable, where iPhone Duo
// stands a page's navigation bar up: the bar's title stays over the page and
// its buttons go down the side. A page's NavBar hands its buttons to the
// rail beside it; the page on top is the one whose buttons show.

package me.yetone.alma.design

import android.view.View
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalContext
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.currentCompositionLocalContext
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.HorizontalAlignmentLine
import androidx.compose.ui.layout.Measured
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.dp
import me.yetone.alma.support.LocalFold

@Stable
class PageRail(internal val view: View) {
    /** Buttons to stand down the rail, drawn with what is around them where they were written. */
    @Stable
    internal class Bar {
        var leading by mutableStateOf<@Composable RowScope.() -> Unit>({})
        var trailing by mutableStateOf<@Composable RowScope.() -> Unit>({})
        var locals by mutableStateOf<CompositionLocalContext?>(null)
    }

    /** The bars of the pages on show, the top page's last. */
    internal val pages = mutableStateListOf<Bar>()

    /** The list's own buttons, which have no bar over the list to stand in: `leading` apart, `trailing` in the page's first group. */
    internal val tools = mutableStateListOf<Bar>()

    companion object {
        /** Buttons in one group, one pane of glass. */
        internal val buttonSize = 48.dp
        internal val groupGap = 4.dp
    }
}

val LocalPageRail = compositionLocalOf<PageRail?> { null }

/** Drawn in the rail: a button is 48dp and a group stands upright. */
internal val LocalInRail = staticCompositionLocalOf { false }

/** The button the list puts at the head of the page's first group in the rail. */
internal val LocalRailLead = compositionLocalOf<(@Composable () -> Unit)?> { null }

/** The bars at the window's foot (search, composer, tabs) end on one line, 24dp off its edge, as beside a Duo's rail. */
internal val LocalLevelFoot = staticCompositionLocalOf { false }

/** The rail beside this page; none for a sheet over it, which is a view of its own. */
@Composable
fun pageRail(): PageRail? {
    val view = LocalView.current
    return LocalPageRail.current?.takeIf { it.view === view }
}

/** The page has one half of a window folded like a book: no room for every tool of a composer. */
@Composable
internal fun halfPage(): Boolean = LocalPageRail.current != null && LocalFold.current?.book == true

/** Stands a page's buttons down the rail while the page is on show. */
@Composable
internal fun PageRail.Stand(leading: @Composable RowScope.() -> Unit, trailing: @Composable RowScope.() -> Unit) {
    if (LocalLayerActive.current) Hold(pages, leading, trailing)
}

@Composable
internal fun PageRail.StandTools(leading: @Composable RowScope.() -> Unit, trailing: @Composable RowScope.() -> Unit) = Hold(tools, leading, trailing)

@Composable
private fun Hold(bars: MutableList<PageRail.Bar>, leading: @Composable RowScope.() -> Unit, trailing: @Composable RowScope.() -> Unit) {
    val bar = remember { PageRail.Bar() }
    val locals = currentCompositionLocalContext
    SideEffect {
        bar.leading = leading
        bar.trailing = trailing
        bar.locals = locals
    }
    DisposableEffect(bars) {
        bars += bar
        onDispose { bars -= bar }
    }
}

/** Draws [content], one of this bar's two ends, in the rail. */
@Composable
internal fun PageRail.Bar.Draw(content: @Composable RowScope.() -> Unit) {
    val around = locals ?: return
    CompositionLocalProvider(around) {
        CompositionLocalProvider(LocalInRail provides true, LocalToolbarGlass provides true, LocalHaze provides null) { RailRow.content() }
    }
}

/** One pane of glass down the rail, its buttons one under another. */
@Composable
internal fun RailGroup(content: @Composable RowScope.() -> Unit) {
    val lead = LocalRailLead.current
    Column(
        Modifier.width(PageRail.buttonSize).floatingChrome(RoundedCornerShape(PageRail.buttonSize / 2)),
        verticalArrangement = Arrangement.spacedBy(PageRail.groupGap),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        CompositionLocalProvider(LocalRailLead provides null) {
            lead?.invoke()
            RailRow.content()
        }
    }
}

/** A bar's buttons are written for a row; upright, a row's own modifiers have nothing to say. */
private object RailRow : RowScope {
    override fun Modifier.weight(weight: Float, fill: Boolean) = this
    override fun Modifier.align(alignment: Alignment.Vertical) = this
    override fun Modifier.alignBy(alignmentLine: HorizontalAlignmentLine) = this
    override fun Modifier.alignByBaseline() = this
    override fun Modifier.alignBy(alignmentLineBlock: (Measured) -> Int) = this
}
