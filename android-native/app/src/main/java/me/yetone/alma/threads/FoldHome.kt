// The home of an opened passport-shaped foldable (a Galaxy Z Fold 8), laid out
// as iOS lays an iPhone Duo's (DuoHome.swift, ThreadsView's duo parts): on its
// side the list stands beside the page; held upright the page has the window
// and the list slides in over it; half open like a book each has its side of
// the hinge. In the first and the last the page's buttons and the tabs stand
// down a rail at the right edge. The same list and page move between the
// layouts, never rebuilt.

package me.yetone.alma.threads

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.hardware.display.DisplayManager
import android.view.Display
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.util.lerp
import me.yetone.alma.R
import me.yetone.alma.agents.AgentRoute
import me.yetone.alma.app.AppModel
import me.yetone.alma.design.*
import me.yetone.alma.inbox.InboxBadge
import me.yetone.alma.inbox.InboxDot
import me.yetone.alma.inbox.InboxL
import me.yetone.alma.inbox.InboxListPage
import me.yetone.alma.inbox.InboxRoute
import me.yetone.alma.support.Haptics
import me.yetone.alma.support.L10n
import me.yetone.alma.support.LocalFold
import me.yetone.alma.support.OrientationLock

/**
 * A passport-shaped foldable, whatever its name, on its screen inside. It is
 * the device's own screen that is asked, not the window, so it stays one
 * turned, half open or shared with another app. Folded, the screen in use is
 * the one outside, taller than wide. A tablet has no hinge.
 */
@Composable
internal fun isOpenPassport(): Boolean {
    val context = LocalContext.current
    // The other screen always brings a new configuration with it.
    val configuration = LocalConfiguration.current
    val passport = remember(context, configuration) {
        val screen = context.getSystemService(DisplayManager::class.java).getDisplay(Display.DEFAULT_DISPLAY)?.mode
        screen != null && isPassport(screen.physicalWidth, screen.physicalHeight)
    }
    val hinge = remember(context) { context.activity?.let(OrientationLock::isFoldable) == true }
    return passport && hinge && isRegularWidth()
}

private val Context.activity: Activity?
    get() = generateSequence(this) { (it as? ContextWrapper)?.baseContext }.filterIsInstance<Activity>().firstOrNull()

/** Whether an opened foldable's list is on show. */
@Stable
internal class FoldListState {
    var shown by mutableStateOf(true)
        private set
    private var placed: Pair<FoldLayout, String?>? = null

    /**
     * On its side the list stands until it is put away. Upright it lies over
     * the page: it is away until asked for, and goes as a page opens.
     * [inPlaceOf]: the page [open] took the place of, the two being one to
     * the reader (NavPath.handOver).
     */
    fun place(layout: FoldLayout, open: String?, inPlaceOf: String? = null) {
        val now = layout to open
        val before = placed
        if (now == before) return
        placed = now
        when {
            before?.first != layout -> shown = layout != FoldLayout.Tall
            layout == FoldLayout.Tall && open != null && (inPlaceOf == null || inPlaceOf != before.second) -> shown = false
        }
    }

    /** Lets go of the list's keyboard, which would type into a search field gone from sight. */
    var letGo: () -> Unit = {}

    /** A device is being paired; kept here, or turning the phone, which moves the button it began at, took the page away. */
    var addingDevice by mutableStateOf(false)

    fun show() { shown = true }
    fun hide() { letGo(); shown = false }
    fun toggle() { Haptics.selection(); if (shown) hide() else show() }

    /** A page was picked, maybe the one already open: a list lying over it goes. */
    fun stepAside() { if (placed?.first == FoldLayout.Tall) hide() }
}

/** What an opened foldable's list needs to know for its own bar. */
@Stable
internal class FoldList(val layout: FoldLayout, val rail: PageRail, private val sides: Boolean) {
    /** No bar over the list: its buttons are down the page's rail. */
    val raised: Boolean get() = layout == FoldLayout.Wide
    /** Alma's and herdr's tabs are both on the rail, so their lists leave out the buttons to each other. */
    val tabs: Boolean get() = layout.railed && sides
}

internal val LocalFoldList = compositionLocalOf<FoldList?> { null }

@Composable
internal fun FoldHome(
    app: AppModel,
    path: NavPath,
    state: FoldListState,
    alma: Boolean,
    herdr: Boolean,
    inbox: Boolean,
    openScreen: () -> Unit,
    list: @Composable () -> Unit,
    page: @Composable (String) -> Unit,
) {
    val side = when (path.ids.firstOrNull()) {
        AgentRoute.HOME -> SidebarSide.Herdr
        InboxRoute.HOME -> SidebarSide.Inbox
        else -> SidebarSide.Alma
    }
    val keep = if (side == SidebarSide.Alma) 1 else 2
    val open = path.ids.getOrNull(keep - 1)
    val deep = path.ids.size > keep
    val fold = LocalFold.current
    val density = LocalDensity.current
    val view = LocalView.current
    val rail = remember(view) { PageRail(view) }
    val still = LocalReduceMotion.current
    var originX by remember { mutableFloatStateOf(0f) }
    if (state.addingDevice) AddDeviceSheet(app) { state.addingDevice = false }

    BoxWithConstraints(
        Modifier.fillMaxSize().testTag("foldHome").clipToBounds().background(Theme.Surface.background)
            .onGloballyPositioned { originX = it.positionInWindow().x },
    ) {
        val window = maxWidth
        val crease = fold?.takeIf { it.book }?.let { with(density) { (it.bounds.left - originX).toDp() to it.bounds.width.toDp() } }
            ?.takeIf { (left, _) -> left > 200.dp && left < window - 200.dp }
        val layout = FoldLayout.of(window, maxHeight, book = crease != null)
        state.place(layout, open, path.handOver?.takeIf { it.to == open }?.from)
        val shown = state.shown || layout == FoldLayout.Book
        val railWidth = if (layout.railed) FoldMetrics.rail else 0.dp
        val book = crease?.takeIf { layout == FoldLayout.Book }
        val listWidth = if (book != null) book.first - FoldMetrics.hingeGap else FoldMetrics.list
        val pageStart = when {
            book != null -> book.first + book.second + FoldMetrics.hingeGap
            layout == FoldLayout.Wide && shown -> listWidth
            else -> 0.dp
        }
        val height = maxHeight

        BackHandler(enabled = side != SidebarSide.Alma && path.ids.size == 1) { path.set(emptyList()) }
        val focus = LocalFocusManager.current
        SideEffect { state.letGo = { focus.clearFocus() } }
        val showList = { focus.clearFocus(); state.show() }
        // As a Duo's swipe from the left edge, which here is the system's back.
        BackHandler(enabled = layout == FoldLayout.Tall && open != null && !deep && !shown) { showList() }

        val slide = remember(layout) { Animatable(if (shown) 1f else 0f) }
        LaunchedEffect(slide, shown) {
            val to = if (shown) 1f else 0f
            if (still) slide.snapTo(to) else slide.animateTo(to, Motion.settle())
        }
        val glide = rememberGlide(layout == FoldLayout.Book, still, with(density) {
            listOf(
                Rect(0f, 0f, listWidth.toPx(), height.toPx()),
                Rect(pageStart.toPx(), 0f, (window - railWidth).toPx(), height.toPx()),
            )
        })

        CompositionLocalProvider(LocalLevelFoot provides true) {
            Box(
                Modifier.offset { IntOffset(pageStart.roundToPx(), 0) }.width(window - railWidth - pageStart).fillMaxHeight()
                    .graphicsLayer {
                        // The page takes its new width at once and slides to its place, so its text is laid out once and not on every frame.
                        if (layout == FoldLayout.Wide) translationX = listWidth.toPx() * slide.value - pageStart.toPx()
                        glide.place(1, this)
                    },
            ) {
                CompositionLocalProvider(
                    LocalPageRail provides if (layout.railed) rail else null,
                    LocalSplitSidebar provides null,
                ) {
                    if (open != null) FoldPage(path, open, keep, if (layout == FoldLayout.Tall) showList else null, page)
                    else FoldEmptyPage(app, state, side, layout, if (layout == FoldLayout.Tall && !shown) showList else null, openScreen)
                }
            }

            if (layout.railed) {
                Box(Modifier.align(Alignment.TopEnd).width(railWidth).fillMaxHeight().background(Theme.Surface.background)) {
                    FoldRail(
                        app, rail,
                        toggle = if (layout == FoldLayout.Wide && !deep) ({ state.toggle() }) else null,
                        listShown = shown,
                        // On a chat or Alma's conversation the list's button heads the page's own group, as the Duo's bar has them.
                        grouped = side == SidebarSide.Alma && open != null && !deep,
                        tabs = switchSides(side, herdr, alma, app.hasScreen(), inbox),
                        side = side,
                    ) { picked ->
                        Haptics.selection()
                        when (picked) {
                            SidebarSide.Inbox -> path.set(listOf(InboxRoute.HOME))
                            SidebarSide.Alma -> path.set(emptyList())
                            SidebarSide.Herdr -> path.set(listOf(AgentRoute.HOME))
                            SidebarSide.Screen -> openScreen()
                        }
                    }
                }
            }

            if (layout == FoldLayout.Tall) {
                val dark = LocalDark.current
                Box(
                    Modifier.fillMaxSize()
                        .drawBehind { drawRect(Color.Black.copy(alpha = (if (dark) 0.385f else 0.2f) * slide.value)) }
                        .then(if (!shown) Modifier else Modifier
                            .semantics { contentDescription = L10n.tr("Hide Sidebar"); onClick { state.hide(); true } }
                            .pointerInput(Unit) {
                                awaitEachGesture {
                                    awaitFirstDown().consume()
                                    waitForUpOrCancellation()?.consume()
                                    state.hide()
                                }
                            }),
                )
            }

            val edge = Theme.Surface.separator
            Box(
                Modifier.width(listWidth).fillMaxHeight()
                    .graphicsLayer {
                        translationX = -size.width * (1f - slide.value)
                        alpha = if (slide.value == 0f) 0f else 1f
                        glide.place(0, this)
                    }
                    .clipToBounds().background(Theme.Surface.grouped)
                    // Or a touch between its buttons went through to the scrim, and put it away.
                    .pointerInput(Unit) {}
                    .then(if (layout != FoldLayout.Wide) Modifier else Modifier.drawWithContent {
                        drawContent()
                        drawRect(edge, topLeft = androidx.compose.ui.geometry.Offset(size.width - 1f, 0f), size = androidx.compose.ui.geometry.Size(1f, size.height))
                    })
                    .then(if (shown) Modifier else Modifier.clearAndSetSemantics {}),
            ) {
                CompositionLocalProvider(
                    LocalFoldList provides remember(layout, rail, alma, herdr) { FoldList(layout, rail, sides = alma && herdr) },
                    LocalHalfShown provides shown,
                ) {
                    FoldLists(app, path, state, side, open, slides = layout == FoldLayout.Tall && !still, list)
                }
            }
        }
    }
}

/** The page column: the open page, and the pages stacked over it. */
@Composable
private fun FoldPage(path: NavPath, open: String, keep: Int, showList: (() -> Unit)?, page: @Composable (String) -> Unit) {
    // A new chat's page gives its place to the chat: both are drawn meanwhile (NavPath.handOver).
    val handing = path.handOver?.takeIf { path.ids.size == keep }
    LaunchedEffect(handing) { handing?.run(path) }
    HandOver.layers(listOf(open), handing).forEach { id ->
        key(id) {
            val detail = remember(path, keep) { SubPath(path, keep) }
            val leaving = id != open
            CompositionLocalProvider(LocalLayerActive provides (LocalLayerActive.current && !leaving)) {
                Box(Modifier.fillMaxSize().graphicsLayer { alpha = if (leaving || handing?.to != id) 1f else handing.shown.value }) {
                    NavStack(detail, root = {
                        val sidebar = remember(showList != null) { showList?.let { show -> SplitSidebar(hidden = true) { Haptics.selection(); show() } } }
                        CompositionLocalProvider(LocalSplitSidebar provides sidebar) { page(id) }
                    }, page = page)
                }
            }
        }
    }
}

/** The list column: the inbox, the chats, or herdr's agents. Upright, with no tabs to switch by, one slides out for the other. */
@Composable
private fun FoldLists(app: AppModel, path: NavPath, state: FoldListState, side: SidebarSide, open: String?, slides: Boolean, list: @Composable () -> Unit) {
    val kept = rememberSaveableStateHolder()
    AnimatedContent(
        side,
        transitionSpec = {
            if (!slides) EnterTransition.None togetherWith ExitTransition.None
            else {
                val from = if (targetState > initialState) 1 else -1
                slideInHorizontally(Motion.snappyOffset) { it * from } togetherWith slideOutHorizontally(Motion.snappyOffset) { -it * from }
            }
        },
        label = "fold-side",
    ) { shown ->
        val home = when (shown) {
            SidebarSide.Herdr -> listOf(AgentRoute.HOME)
            SidebarSide.Inbox -> listOf(InboxRoute.HOME)
            else -> emptyList()
        }
        val nav = remember(path, shown) {
            object : SidebarPath(path, home, { if (home.isNotEmpty()) path.set(emptyList()) }) {
                override fun push(id: String) { state.stepAside(); super.push(id) }
            }
        }
        kept.SaveableStateProvider(shown) {
            CompositionLocalProvider(LocalNav provides nav) {
                when (shown) {
                    SidebarSide.Herdr -> AgentRoute.Page(app, AgentRoute.HOME)
                    SidebarSide.Inbox -> InboxListPage(app, beside = true) { nav.push(InboxRoute.CARD) }
                    else -> CompositionLocalProvider(LocalSidebarSelection provides open, LocalInSidebar provides true) { list() }
                }
            }
        }
    }
}

private val SearchFoot = 80.dp

/** Rows going under the list's search field fade out into the page behind it, whatever lies below: the window's foot or the keyboard. */
internal fun Modifier.footFade(page: Color): Modifier = drawBehind {
    drawRect(Brush.verticalGradient(0f to page.copy(alpha = 0f), 0.45f to page.copy(alpha = 0.85f), 1f to page, endY = SearchFoot.toPx()))
}

/** Nothing open: where to pick from, and the computers. Upright, while the list is away, its tools too, which are nowhere else then. */
@Composable
private fun FoldEmptyPage(app: AppModel, state: FoldListState, side: SidebarSide, layout: FoldLayout, showList: (() -> Unit)?, openScreen: () -> Unit) {
    when (side) {
        SidebarSide.Herdr -> NothingOpen("No agent open", null, "Pick a chat on the left.")
        SidebarSide.Inbox -> if (app.inbox.badge != InboxBadge()) NothingOpen(InboxL.nothingOpen, "tray", "")
        else -> NothingOpen("No chat open", "bubble.left.and.text.bubble.right", "Pick a chat, or start a new one.")
    }
    CompositionLocalProvider(LocalPageRail provides null) {
        NavBar(
            title = null,
            leading = { if (showList != null) NavCircleButton("sidebar.left", "Show Sidebar") { Haptics.selection(); showList() } },
            trailing = {
                if (side == SidebarSide.Alma && (layout == FoldLayout.Wide || showList != null)) {
                    FoldDevices(app, state)
                    if (showList != null) NavButtonGroup {
                        if (app.hasScreen()) NavGroupIcon("display", enabled = app.status.isOnline, contentDescription = "Control Computer", onClick = openScreen)
                        NavGroupIcon("gearshape", contentDescription = "Settings", badge = updateDot(app)) { app.settingsOpen = true }
                    }
                }
            },
        )
    }
}

/** The computer by name, and a menu of the others. */
@Composable
private fun FoldDevices(app: AppModel, state: FoldListState) {
    var open by remember { mutableStateOf(false) }
    Box {
        Row(
            Modifier.height(44.dp).widthIn(max = 200.dp).floatingChrome(CircleShape).pressable { Haptics.selection(); open = true }.padding(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically,
        ) {
            T(app.pairing?.title ?: L10n.tr("Devices"), IosFont.body, Theme.Text.primary, Modifier.weight(1f, fill = false), maxLines = 1)
            Sym("chevron.down", 11.dp, Theme.Text.primary)
        }
        IosMenu(open, { open = false }, computerMenuItems(app) { state.addingDevice = true }, alignment = Alignment.TopEnd)
    }
}

/** The computer has an Alma update, or its relay sign-in ran out: a dot on Settings, where it is. */
@Composable
internal fun updateDot(app: AppModel): Color? =
    if (app.settingsNeedsAttention) Theme.accent else null

/** The gear of an opened foldable's list: down the rail over a page, or in the bar of a list lying over the page, a menu with what else has no room there. */
@Composable
internal fun FoldGear(app: AppModel, state: FoldListState, menu: Boolean, more: List<MenuItem> = emptyList()) {
    var open by remember { mutableStateOf(false) }
    Box {
        NavCircleButton("gearshape", "Settings", badge = updateDot(app)) {
            Haptics.selection()
            if (menu) open = true else app.settingsOpen = true
        }
        IosMenu(
            open, { open = false },
            listOf(
                MenuItem("Settings", "gearshape") { app.settingsOpen = true },
                MenuItem(app.pairing?.title ?: L10n.tr("Devices"), "desktopcomputer", children = computerMenuItems(app) { state.addingDevice = true }),
            ) + more,
            alignment = if (LocalInRail.current) Alignment.TopEnd else Alignment.TopStart,
        )
    }
}

@Composable
private fun BoxScope.FoldRail(
    app: AppModel,
    rail: PageRail,
    toggle: (() -> Unit)?,
    listShown: Boolean,
    grouped: Boolean,
    tabs: List<SidebarSide>,
    side: SidebarSide,
    pick: (SidebarSide) -> Unit,
) {
    val foot = iosBottomInset + 8.dp
    val railStart = FoldMetrics.railStart
    val tabsRoom = foot + FoldMetrics.tabsHeight(tabs.size) + FoldMetrics.railGap
    BoxWithConstraints(
        Modifier.fillMaxSize().statusBarsPadding().windowInsetsPadding(WindowInsets.ime.union(WindowInsets(bottom = tabsRoom)))
            .padding(top = 3.dp, start = railStart),
    ) {
        val page = rail.pages.lastOrNull()
        val tools = rail.tools.lastOrNull()
        // What stands over the page's group: the head's button, and the list's apart.
        val over = (if (toggle != null) 1 else 0) + (if (tools != null && side == SidebarSide.Alma) 1 else 0)
        CompositionLocalProvider(LocalRailRoom provides maxHeight - (FoldMetrics.button + FoldMetrics.railGap) * over) {
            Column(Modifier.width(FoldMetrics.button).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(FoldMetrics.railGap)) {
                CompositionLocalProvider(LocalInRail provides true, LocalToolbarGlass provides true, LocalHaze provides null) {
                    if (toggle != null) NavCircleButton("sidebar.left", if (listShown) "Hide Sidebar" else "Show Sidebar", onClick = toggle)
                }
                page?.Draw(page.leading)
                tools?.Draw(tools.leading)
                val lead: (@Composable () -> Unit)? = tools?.let { t -> { t.Draw(t.trailing) } }
                if (lead != null && (!grouped || page == null)) RailGroup { lead() }
                CompositionLocalProvider(LocalRailLead provides lead.takeIf { grouped }) { page?.Lead() }
            }
        }
    }
    RailTabs(app, tabs, side, Modifier.align(Alignment.BottomStart).padding(start = railStart, bottom = foot), pick)
}

/** The page's own buttons, with [LocalRailLead] handed on past the page's own surroundings. */
@Composable
private fun PageRail.Bar.Lead() {
    val lead = LocalRailLead.current
    val room = LocalRailRoom.current
    Draw { CompositionLocalProvider(LocalRailLead provides lead, LocalRailRoom provides room) { trailing() } }
}

/** How tall the page's buttons can stand before some have to wait in a "…". */
internal val LocalRailRoom = compositionLocalOf { Dp.Infinity }

/** Inbox | Alma | herdr | Remote Desktop down the rail's foot. */
@Composable
private fun RailTabs(app: AppModel, tabs: List<SidebarSide>, side: SidebarSide, modifier: Modifier, pick: (SidebarSide) -> Unit) {
    if (tabs.size < 2) return
    val at by animateDpAsState(FoldMetrics.tab * tabs.indexOf(side).coerceAtLeast(0), Motion.snappy(), label = "rail-tab")
    val picked = Color.Black.copy(alpha = if (LocalDark.current) 0.32f else 0.08f)
    CompositionLocalProvider(LocalToolbarGlass provides true, LocalHaze provides null) {
        Box(modifier.width(FoldMetrics.button).height(FoldMetrics.tabsHeight(tabs.size)).floatingChrome(RoundedCornerShape(FoldMetrics.button / 2))) {
            Box(Modifier.offset { IntOffset(0, at.roundToPx()) }.padding(2.dp).size(44.dp, 58.dp).background(picked, RoundedCornerShape(22.dp)))
            Column(Modifier.padding(vertical = FoldMetrics.railGap / 2)) {
                for (t in tabs) {
                    val on = t == side
                    val ink = if (on) Theme.accent else Theme.Text.primary
                    val name = when (t) { SidebarSide.Inbox -> InboxL.title; SidebarSide.Alma -> "Alma"; SidebarSide.Herdr -> "herdr"; SidebarSide.Screen -> L10n.tr("Remote Desktop") }
                    Box(
                        Modifier.size(FoldMetrics.button, FoldMetrics.tab).pressable(enabled = t != SidebarSide.Screen || app.status.isOnline) { if (!on) pick(t) }
                            .semantics { contentDescription = name; selected = on },
                        contentAlignment = Alignment.Center,
                    ) {
                        when (t) {
                            SidebarSide.Inbox -> Box {
                                Sym("tray", 24.dp, ink)
                                InboxDot(app, Modifier.align(Alignment.TopEnd).offset(3.dp, (-2).dp))
                            }
                            SidebarSide.Alma -> Sym("bubble.left.and.bubble.right.fill", 24.dp, ink)
                            SidebarSide.Herdr -> Box {
                                androidx.compose.foundation.Image(painterResource(R.drawable.herdr_mark), null, Modifier.size(24.dp), colorFilter = ColorFilter.tint(ink))
                                HerdrBlockedDot(app, Modifier.align(Alignment.TopEnd).offset(3.dp, (-2).dp))
                            }
                            SidebarSide.Screen -> Sym("display", 22.dp, ink)
                        }
                    }
                }
            }
        }
    }
}

/**
 * The panes on their way into or out of the book, each from where it was to
 * where it now lies, as DuoHome's glide: they are laid out in their new
 * places at once, and only drawn on the way.
 */
private class PaneGlide(val from: List<Rect>?, val to: List<Rect>, val at: Animatable<Float, *>) {
    fun place(pane: Int, layer: androidx.compose.ui.graphics.GraphicsLayerScope) {
        val before = from?.get(pane) ?: return
        val t = at.value
        if (t >= 1f) return
        val now = to[pane]
        layer.transformOrigin = TransformOrigin(0f, 0f)
        layer.scaleX = lerp(before.width / now.width, 1f, t)
        layer.scaleY = lerp(before.height / now.height, 1f, t)
        layer.translationX += lerp(before.left - now.left, 0f, t)
        layer.translationY += lerp(before.top - now.top, 0f, t)
    }
}

@Composable
private fun rememberGlide(book: Boolean, still: Boolean, panes: List<Rect>): PaneGlide {
    val last = remember { arrayOfNulls<List<Rect>>(1) }
    val from = remember(book) { last[0].takeIf { !still } }
    val at = remember(book) { Animatable(if (from == null) 1f else 0f) }
    LaunchedEffect(at) { at.animateTo(1f, spring(dampingRatio = 1f, stiffness = 280f)) }
    SideEffect { last[0] = panes }
    return PaneGlide(from, panes, at)
}
