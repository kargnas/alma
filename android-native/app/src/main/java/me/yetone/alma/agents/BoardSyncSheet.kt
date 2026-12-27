// Sync from Agents (docs/board.md, From the agents): the sheet where every
// computer's chats that no card holds wait in a bucket for the board
// suggested for them. A tap picks a chat up and a tap on a bucket puts it
// there. Nothing is made before the person says so.

package me.yetone.alma.agents

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import me.yetone.alma.app.AppModel
import me.yetone.alma.design.*
import me.yetone.alma.networking.AlmaApi
import me.yetone.alma.relay.RelayError
import me.yetone.alma.support.Haptics
import me.yetone.alma.support.JsonValue
import me.yetone.alma.support.L10n

/** The paired computers, as a sync asked on [board] reaches them. */
class PairedComputers(private val app: AppModel, private val board: String) : BoardSyncLink {
    override val computers: List<Pair<String, String>> = buildList {
        app.pairing?.let { add(it.id to it.title) }
        // A computer whose Alma has no herdr has neither boards nor chats.
        for (p in app.peerPairings) if (app.agents(p.id)?.available != false) add(p.id to p.title)
    }

    private fun api(id: String): AlmaApi = app.api(app.boardScope(id)) ?: throw RelayError.NotConnected()

    override suspend fun look(id: String, name: String): SyncComputer? {
        val api = api(id)
        val agents = app.agents(app.boardScope(id)) ?: return null
        val list = api.boardList()
        snapshotFlow { agents.connected && (agents.live || !agents.herdrOnline) }.first { it }
        // Its herdr is off: which chats its cards are is unknown.
        if (!agents.herdrOnline) return null
        val snapshot = agents.snapshot
        val boards = coroutineScope {
            list["boards"]?.array.orEmpty().mapNotNull { j -> Board.from(j)?.let { it to j["gather"]?.get("paneId")?.string } }.map { (b, filler) ->
                async {
                    val folder = b.cwd ?: b.workspaceFolder ?: snapshot.workspaces.firstOrNull { it.machine == null && it.label == b.workspace }?.folder
                    SyncBoard(b.id, b.name, folder.orEmpty(), filler, api.board(b.id).cards.map { SyncCard(it.title, it.chat?.paneId) })
                }
            }.awaitAll()
        }
        return SyncComputer(id, name, checked = true, suggest = list["suggest"]?.bool == true, boards, snapshot.panes.filter { it.agent != null }.map { SyncPane.of(it, snapshot) })
    }

    override suspend fun suggest(id: String, body: JsonValue): JsonValue = api(id).gatherSuggest(body)

    override suspend fun gather(id: String, body: JsonValue): BoardGather {
        val made = api(id).gather(body)
        val on = app.boardScope(id)
        if (on == app.boards.computer) app.boards.changed(board, app.boardsApi, on) else app.refreshBoardsElsewhere(id)
        return made
    }
}

@Composable
internal fun BoardSyncSheet(sync: BoardSync, onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    var alert by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(sync) { sync.run() }
    val busy = sync.step == BoardSync.Step.Making
    val ready = sync.step >= BoardSync.Step.Ready

    IosSheet({ if (!busy) onDismiss() }, rememberSheetState(mayClose = { sync.step != BoardSync.Step.Making }), background = Theme.Surface.grouped) {
        NavBar(
            title = { NavTitle("Sync from Agents") },
            leading = { NavTextButton("Cancel", enabled = !busy) { onDismiss() } },
        )
        BoxWithConstraints(Modifier.fillMaxWidth().weight(1f, fill = false)) {
            val columns = if (maxWidth >= 560.dp) 4 else 2
            Column(
                Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp).padding(top = 4.dp, bottom = 12.dp)
                    .then(if (ready) Modifier else Modifier.iosBottomSafeArea()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                SyncStatus(sync)
                if (ready) for (row in sync.buckets().chunked(columns)) {
                    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (b in row) key(b.key) { SyncBucket(sync, b, Modifier.weight(1f).fillMaxHeight()) }
                        repeat(columns - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
        if (ready) Column(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(top = 8.dp, bottom = 8.dp).iosBottomSafeArea(),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val n = sync.count
            ProminentButton(
                Modifier.fillMaxWidth(), enabled = !busy && (n > 0 || sync.plan?.hasCards(sync.board) == true && sync.plan?.takers?.any { it.id == sync.computer } == true),
                onClick = {
                    scope.launch {
                        val made = sync.make()
                        Haptics.notify(if (made.error == null) Haptics.Notify.Success else Haptics.Notify.Error)
                        alert = made.error
                        if (made.error == null) onDismiss()
                    }
                },
            ) {
                when {
                    busy -> Spinner()
                    n == 0 -> T("Reword the board's cards", IosFont.headline)
                    n == 1 -> T("Make 1 card", IosFont.headline)
                    else -> T("Make $n cards", IosFont.headline)
                }
            }
            if (sync.chats.isNotEmpty()) T(if (sync.moving != null) "Tap where it goes" else "Tap a chat to move it", IosFont.footnote, Theme.Text.secondary)
        }
    }
    alert?.let { why ->
        // The cards that were made stand; those of a computer that failed are still in the sheet.
        IosAlert("Couldn't sync from agents", why, listOf(AlertButton("OK")), onDismiss = { alert = null; if (sync.count == 0) onDismiss() })
    }
}

/** A line per computer, then what the person should know of the suggestions. */
@Composable
private fun SyncStatus(sync: BoardSync) {
    @Composable
    fun line(text: String, mark: Color?, color: Color = Theme.Text.secondary) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Box(Modifier.size(width = 12.dp, height = 18.dp), contentAlignment = Alignment.Center) {
                if (mark == null) Spinner(12.dp) else Box(Modifier.size(7.dp).clip(CircleShape).background(mark))
            }
            T(text, IosFont.footnote, color, Modifier.weight(1f))
        }
    }
    @Composable
    fun off(name: String) = line("$name isn't connected and couldn't be checked", Theme.Status.waiting, Theme.Text.primary)

    Column(Modifier.fillMaxWidth().padding(horizontal = 4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        for (l in sync.looks) {
            val c = l.found
            when {
                c == null -> line("Checking ${l.name}…", null)
                !c.checked -> off(l.name)
                !c.suggest -> line("${l.name} checked, but its Alma is too old to take cards", Theme.Text.secondary)
                c.boards.size == 1 -> line("${l.name} checked, 1 board", Theme.Text.secondary)
                else -> line("${l.name} checked, ${c.boards.size} boards", Theme.Text.secondary)
            }
        }
        val plan = sync.plan
        val unchecked = plan?.unchecked.orEmpty()
        for (name in unchecked) if (sync.looks.none { it.name == name }) off(name)
        if (unchecked.isNotEmpty()) T("A chat may already have a card on a computer that wasn't checked.", IosFont.footnote, Theme.Text.secondary)
        when {
            sync.step == BoardSync.Step.Sorting -> line("Finding a board for each chat…", null)
            sync.step < BoardSync.Step.Ready || plan == null -> {}
            plan.takers.isEmpty() -> line("None of these computers can take cards. Update Alma on them.", Theme.Status.waiting, Theme.Text.primary)
            sync.chats.isEmpty() -> line("No new chats to add", Theme.Text.secondary, Theme.Text.primary)
            !sync.judged -> line("The tool model didn't answer, so only chats whose folder is a board's were sorted.", Theme.Status.waiting, Theme.Text.primary)
        }
    }
}

/** One bucket. While a chat is being moved, each that can take it is one
 *  button, outlined, its chats part of it. */
@Composable
private fun SyncBucket(sync: BoardSync, b: BoardSync.Bucket, modifier: Modifier) {
    val target = sync.step == BoardSync.Step.Ready && b.target(sync.moving)
    val shape = RoundedCornerShape(16.dp)
    val title = when (b.kind) {
        BoardSync.Bucket.Kind.Open -> L10n.tr("Needs a board")
        BoardSync.Bucket.Kind.Board -> b.name
        BoardSync.Bucket.Kind.Fresh -> L10n.tr("New board “${b.name}”")
        BoardSync.Bucket.Kind.Held -> L10n.tr("Already on a card")
        BoardSync.Bucket.Kind.Skip -> L10n.tr("Leave out")
    }
    Column(
        modifier.clip(shape).background(Theme.Surface.cell)
            .then(
                if (!target) Modifier
                else Modifier.border(2.dp, Theme.accent, shape).pressable(scale = 0.98f) {
                    Haptics.impact(Haptics.Impact.Light)
                    sync.moving?.let { sync.put(it, b.dest, b.kind == BoardSync.Bucket.Kind.Skip) }
                }.semantics { contentDescription = L10n.tr("Move to $title") },
            )
            .padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Column(Modifier.padding(horizontal = 4.dp).padding(top = 2.dp)) {
            Raw(title, IosFont.subheadline.copy(fontWeight = FontWeight.SemiBold).wholeWords(), Theme.Text.primary, maxLines = 2)
            b.on?.let { Raw(it, IosFont.caption, Theme.Text.secondary, maxLines = 1) }
        }
        for (chat in b.chats) key(chat.key) { SyncChip(sync, chat, target) }
        if (b.kind == BoardSync.Bucket.Kind.Held) SyncHeldChips(sync)
    }
}

/** Lines a few words wide: Korean and Japanese break between words, not inside them. */
private fun TextStyle.wholeWords(): TextStyle =
    copy(lineBreak = LineBreak.Paragraph.copy(wordBreak = LineBreak.WordBreak.Phrase), localeList = LocaleList(L10n.lang))

@Composable
private fun SyncTile(title: String, sub: String, color: Color, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(Theme.Palette.secondary).padding(horizontal = 10.dp, vertical = 8.dp)) {
        Raw(title, IosFont.subheadline.wholeWords(), color, maxLines = 5)
        Raw(sub, IosFont.caption.wholeWords(), Theme.Text.secondary, maxLines = 2)
    }
}

@Composable
private fun SyncChip(sync: BoardSync, chat: SyncChat, inTarget: Boolean) {
    val unsure = !chat.sure && !chat.skip && chat.dest != null
    val moving = sync.moving == chat.key
    SyncTile(
        if (chat.empty) L10n.tr("Empty chat") else chat.title,
        if (unsure) "${chat.computer} · ${L10n.tr("not sure")}" else chat.computer,
        Theme.Text.primary,
        Modifier
            .then(if (moving) Modifier.border(2.dp, Theme.Text.primary, RoundedCornerShape(10.dp)) else Modifier)
            .then(
                if (inTarget || sync.step != BoardSync.Step.Ready) Modifier
                else Modifier.pressable(scale = 0.98f) {
                    Haptics.impact(Haptics.Impact.Light)
                    sync.moving = if (moving) null else chat.key
                },
            ),
    )
}

/** The chats that have a card and where, a few until asked for the rest:
 *  they are only there to be told apart from the new ones. */
@Composable
private fun SyncHeldChips(sync: BoardSync) {
    val held = sync.plan?.held.orEmpty()
    val shown = if (sync.heldAll || held.size <= HELD_SHOWN + 1) held else held.take(HELD_SHOWN)
    for (h in shown) SyncTile(h.title, L10n.tr("${h.board} board on ${h.computer}"), Theme.Text.secondary)
    if (shown.size < held.size) {
        Box(Modifier.fillMaxWidth().pressable { sync.heldAll = true }.padding(vertical = 6.dp), contentAlignment = Alignment.Center) {
            T("${held.size - shown.size} more", IosFont.footnote, Theme.Text.secondary, align = TextAlign.Center)
        }
    }
}

private const val HELD_SHOWN = 3
