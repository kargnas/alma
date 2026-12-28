// Alma's home beside an opened foldable's rail: Chat | Today | Routines and
// what else her header holds go down the rail, as on iPhone Duo
// (PersonalHomeView.swift's railButton), and she stands over the page alone.

package me.yetone.alma.personal

import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import me.yetone.alma.app.AppModel
import me.yetone.alma.design.IosMenu
import me.yetone.alma.design.LocalRailLead
import me.yetone.alma.design.MenuItem
import me.yetone.alma.design.NavButtonGroup
import me.yetone.alma.design.NavGroupIcon
import me.yetone.alma.design.Theme
import me.yetone.alma.support.Haptics
import me.yetone.alma.threads.FoldMetrics
import me.yetone.alma.threads.LocalRailRoom

private class RailTool(val title: String, val symbol: String, val picked: Boolean = false, val action: () -> Unit)

@Composable
internal fun PersonalRailTools(
    app: AppModel, tab: PersonalTab, setTab: (PersonalTab) -> Unit, runs: PersonalRunsModel,
    onRuns: () -> Unit, onBots: () -> Unit, onMemory: () -> Unit, onWorkspace: () -> Unit,
) {
    fun page(t: PersonalTab, symbol: String) = RailTool(t.title, symbol, picked = tab == t) { if (tab != t) setTab(t) }
    val tools = listOf(
        page(PersonalTab.Chat, "bubble.left.and.bubble.right.fill"),
        page(PersonalTab.Today, "sun.max"),
        page(PersonalTab.Routines, "alarm"),
        RailTool("Bots & Rooms", "person.2", action = onBots),
        RailTool("Running tasks", "timer", action = onRuns),
        RailTool("About you", "person", action = onMemory),
        RailTool("Workspace", "folder", action = onWorkspace),
    )
    val lead = if (LocalRailLead.current == null) 0 else 1
    val shown = (FoldMetrics.fitting(tools.size + lead, LocalRailRoom.current) - lead).coerceAtLeast(0)
    val waiting = app.bots.pendingProposals.isNotEmpty()
    val running = runs.tasks(app.agents).any { it.isActive }
    @Composable
    fun badge(t: RailTool) = when {
        t.symbol == "person.2" && waiting -> Theme.Status.waiting
        t.symbol == "timer" && running -> Theme.Personal.teal
        else -> null
    }
    var more by remember { mutableStateOf(false) }
    NavButtonGroup {
        for (t in tools.take(shown)) NavGroupIcon(t.symbol, contentDescription = t.title, badge = badge(t), tint = if (t.picked) Theme.accent else Theme.Text.primary) {
            Haptics.selection()
            t.action()
        }
        if (shown < tools.size) Box {
            NavGroupIcon("ellipsis", contentDescription = "More", badge = tools.drop(shown).firstNotNullOfOrNull { badge(it) }) { Haptics.selection(); more = true }
            IosMenu(more, { more = false }, tools.drop(shown).map { t -> MenuItem(t.title, t.symbol, checked = t.picked, action = t.action) }, alignment = Alignment.TopEnd, tint = Theme.Text.primary)
        }
    }
}
