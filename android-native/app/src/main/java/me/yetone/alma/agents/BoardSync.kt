// Sync from Agents, without its sheet (docs/board.md, From the agents).
// Boards are kept per computer, and computers whose Herdr Cores are connected
// each list the others' chats, so only the app, which sees them all, can tell
// that a chat has a card already. It finds that out here, says which computer
// to ask about the rest, and turns what the person made of the answers into
// each computer's cards. The desktop's is bd_sync_plan.go.

package me.yetone.alma.agents

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withTimeoutOrNull
import me.yetone.alma.support.ErrorText
import me.yetone.alma.support.JsonValue

/** One of the app's computers, as it answered. */
data class SyncComputer(
    val id: String,
    val name: String,
    /** It said which boards and cards it has. */
    val checked: Boolean = false,
    /** Its Alma suggests boards and takes picks. */
    val suggest: Boolean = false,
    val boards: List<SyncBoard> = emptyList(),
    val panes: List<SyncPane> = emptyList(),
) {
    fun key(p: SyncPane): String = p.terminal ?: "$id ${p.id}"

    /** Chat [key] as this computer lists it, null when it doesn't. */
    fun pane(key: String): SyncPane? = panes.firstOrNull { key(it) == key }
}

/** [filler] is the pane of the chat last sent to word the board's cards. */
data class SyncBoard(val id: String, val name: String, val folder: String = "", val filler: String? = null, val cards: List<SyncCard> = emptyList())

data class SyncCard(val title: String, val paneId: String?)

/** An agent's chat as one computer lists it. */
data class SyncPane(
    val id: String,
    /** The permanent id of the computer it runs on, and that with its id
     *  there: the same on every computer that lists it. Null from an old herdr. */
    val machine: String?,
    val terminal: String?,
    /** What the listing computer calls the other one it runs on; null for its own. */
    val peer: String?,
    val title: String,
    val folder: String,
    /** Null for a shell: one, or another computer's chat whose idle agent that
     *  computer put to sleep. */
    val agent: String?,
) {
    companion object {
        fun of(p: HerdrPane, snapshot: HerdrSnapshot): SyncPane {
            val w = snapshot.workspaces.firstOrNull { p.workspaceID in it.ids }
            val mesh = p.meshKey
            return SyncPane(p.id, p.machineID?.takeIf { it.isNotEmpty() }, mesh?.first, w?.machine, snapshot.name(p), p.cwd?.takeIf { it.isNotEmpty() } ?: w?.folder.orEmpty(), p.agent)
        }
    }
}

/** Where a chat goes: a board there is, or a new one by name, on a computer. */
data class SyncDest(val computer: String, val board: String? = null, val fresh: String? = null) {
    /** What it is told apart by: a new board's name in any case is one board. */
    val key: String get() = "$computer|${board.orEmpty()}|${fresh.orEmpty().lowercase()}"
}

/** A chat no card holds; with no [dest] and not [skip]ped, only the person can tell where it goes. */
data class SyncChat(
    val key: String,
    val title: String,
    val computer: String,
    val folder: String,
    val dest: SyncDest? = null,
    val skip: Boolean = false,
    val empty: Boolean = false,
    val sure: Boolean = false,
)

/** A chat with a card, on that board of that computer. */
data class SyncHeld(val title: String, val board: String, val computer: String)

/** What one computer is asked to suggest boards for: pane id there → chat key, and the request. */
data class SyncAsk(val computer: String, val panes: Map<String, String>, val body: JsonValue)

/** One chat of gather/suggest's answer. */
data class SyncSuggestion(
    val paneId: String,
    val title: String,
    val board: String? = null,
    val newBoard: String? = null,
    val skip: Boolean = false,
    val empty: Boolean = false,
    val sure: Boolean = false,
) {
    companion object {
        fun from(j: JsonValue): SyncSuggestion? {
            val pane = j["paneId"]?.string ?: return null
            return SyncSuggestion(
                pane, j["title"]?.string.orEmpty(),
                j["board"]?.string?.takeIf { it.isNotEmpty() }, j["newBoard"]?.string?.takeIf { it.isNotEmpty() },
                j["skip"]?.bool == true, j["empty"]?.bool == true, j["sure"]?.bool == true,
            )
        }
    }
}

/** The computers [computers], with a sync asked for on one of [first]. */
class SyncPlan(val computers: List<SyncComputer>, private val first: String) {
    /** Those that can take chats, the one the sync was asked on first. */
    val takers: List<SyncComputer> = computers.filter { it.suggest }.sortedByDescending { it.id == first }

    /** Every chat with a card. */
    val held: List<SyncHeld>
    /** The computers whose boards could not be looked through. */
    val unchecked: List<String>
    /** Each other chat once, asked of a computer that lists it, whichever computer the sync was asked on. */
    val asks: List<SyncAsk>

    init {
        val done = HashSet<String>()
        val owners = HashSet<String>()
        val off = ArrayList<String>()
        held = buildList {
            for (c in computers) {
                if (!c.checked) {
                    off += c.name
                    continue
                }
                for (p in c.panes) if (p.peer == null && p.machine != null) owners += p.machine
                for (b in c.boards) for (p in c.panes) {
                    val key = c.key(p)
                    if (p.id == b.filler) done += key
                    for (card in b.cards) if (card.paneId == p.id && done.add(key)) add(SyncHeld(card.title, b.name, c.name))
                }
            }
        }
        for (c in computers) for (p in c.panes) {
            if (p.agent != null && p.peer != null && p.machine != null && owners.add(p.machine) && off.none { it.equals(p.peer, ignoreCase = true) }) off += p.peer
        }
        unchecked = off
        asks = takers.mapNotNull { c ->
            val panes = LinkedHashMap<String, String>()
            for (p in c.panes) if (p.agent != null && done.add(c.key(p))) panes[p.id] = c.key(p)
            if (panes.isEmpty()) return@mapNotNull null
            val others = takers.filter { it !== c }.flatMap { o ->
                o.boards.map { b ->
                    JsonValue.of("id" to "${o.id} ${b.id}", "name" to b.name, "folder" to b.folder, "cards" to JsonValue.wrap(b.cards.map { it.title }))
                }
            }
            SyncAsk(c.id, panes, JsonValue.of("chats" to JsonValue.wrap(panes.keys.toList()), "boards" to JsonValue.Arr(others)))
        }
    }

    private fun computer(id: String): SyncComputer? = computers.firstOrNull { it.id == id }
    fun name(id: String): String = computer(id)?.name.orEmpty()

    /** Whether the chat can go to [dest]: its computer lists it. */
    fun fits(key: String, dest: SyncDest): Boolean = computer(dest.computer)?.let { it.suggest && it.pane(key) != null } == true

    /** The name of the computer a chat runs on. */
    private fun runsOn(c: SyncComputer, p: SyncPane): String {
        if (p.peer == null) return c.name
        return computers.firstOrNull { o -> p.machine != null && o.panes.any { it.peer == null && it.machine == p.machine } }?.name ?: p.peer
    }

    /** What a computer answered to [ask], as chats; [answer] null when it
     *  gave none. One suggested for a board of a computer that doesn't list
     *  it is left to the person: that computer could not follow it. */
    fun chats(ask: SyncAsk, answer: List<SyncSuggestion>?): List<SyncChat> {
        val c = computer(ask.computer) ?: return emptyList()
        val all = answer ?: ask.panes.map { (id, key) -> SyncSuggestion(id, c.pane(key)?.title.orEmpty()) }
        return all.mapNotNull { s ->
            val key = ask.panes[s.paneId] ?: return@mapNotNull null
            val p = c.pane(key) ?: return@mapNotNull null
            val dest = when {
                s.newBoard != null -> SyncDest(c.id, fresh = s.newBoard)
                s.board == null -> null
                ' ' in s.board -> SyncDest(s.board.substringBeforeLast(' '), s.board.substringAfterLast(' '))
                else -> SyncDest(c.id, s.board)
            }?.takeIf { fits(key, it) }
            SyncChat(key, s.title, runsOn(c, p), p.folder, dest, s.skip, s.empty, s.sure && (dest != null || s.skip))
        }
    }

    /** Chats suggested for new boards of one name go on one board, whichever computers they were suggested by. */
    fun join(chats: List<SyncChat>): List<SyncChat> {
        val first = HashMap<String, SyncDest>()
        return chats.map { chat ->
            val name = chat.dest?.fresh?.lowercase() ?: return@map chat
            val d = first.getOrPut(name) { chat.dest }
            if (fits(chat.key, d)) chat.copy(dest = d) else chat
        }
    }

    /** The new board a chat can go to: named for its folder, on the first computer that sees its agent. */
    fun fresh(chat: SyncChat): SyncDest? {
        val name = chat.folder.replace('\\', '/').trimEnd('/').substringAfterLast('/').ifEmpty { chat.title }
        return takers.firstOrNull { it.pane(chat.key)?.agent != null }?.let { SyncDest(it.id, fresh = name) }
    }

    /** What each computer is told to make. The board the sync was asked on
     *  is named, so its cards are worded again too. */
    fun picks(board: String, chats: List<SyncChat>): Map<String, JsonValue> = buildMap {
        for (c in takers) {
            val picks = chats.filter { !it.skip && it.dest?.computer == c.id }.mapNotNull { chat ->
                val pane = c.pane(chat.key) ?: return@mapNotNull null
                val to = if (chat.dest?.fresh != null) "newBoard" to chat.dest.fresh else "board" to chat.dest?.board
                // Asleep on its own computer, it is a shell here: whose chat it is goes along.
                val asleep = if (pane.agent == null) computers.firstNotNullOfOrNull { it.pane(chat.key)?.agent } else null
                if (asleep != null) JsonValue.of("paneId" to pane.id, "title" to chat.title, "agent" to asleep, to)
                else JsonValue.of("paneId" to pane.id, "title" to chat.title, to)
            }
            val asked = c.id == first && c.boards.any { it.id == board }
            if (picks.isEmpty() && !asked) continue
            put(c.id, if (asked) JsonValue.of("board" to board, "picks" to JsonValue.Arr(picks)) else JsonValue.of("picks" to JsonValue.Arr(picks)))
        }
    }

    /** Whether the board it was asked on has a card to word again. */
    fun hasCards(board: String): Boolean = computer(first)?.boards?.any { it.id == board && it.cards.isNotEmpty() } == true
}

/** The computers a sync reaches. */
interface BoardSyncLink {
    /** Every computer the app knows, id and name. */
    val computers: List<Pair<String, String>>
    /** Its boards, cards and chats; null or a throw when it can't say. */
    suspend fun look(id: String, name: String): SyncComputer?
    /** gather/suggest's answer. */
    suspend fun suggest(id: String, body: JsonValue): JsonValue
    /** Makes the cards. */
    suspend fun gather(id: String, body: JsonValue): BoardGather
}

/** Sync from Agents as its sheet shows it, asked on [board] of [computer]. */
class BoardSync(private val link: BoardSyncLink, val computer: String, val board: String, private val lookFor: Long = 12_000) {
    enum class Step { Looking, Sorting, Ready, Making }

    /** A computer's line: null [found] while it is asked. */
    class Look(val id: String, val name: String) {
        var found by mutableStateOf<SyncComputer?>(null)
    }

    val looks = link.computers.map { (id, name) -> Look(id, name) }
    var step by mutableStateOf(Step.Looking); private set
    var plan by mutableStateOf<SyncPlan?>(null); private set
    val chats = mutableStateListOf<SyncChat>()
    /** False when the tool model gave no answer: only what the folders make sure is suggested. */
    var judged by mutableStateOf(true); private set
    /** The chat tapped to be moved. */
    var moving by mutableStateOf<String?>(null)
    var heldAll by mutableStateOf(false)

    /** How many cards would be made. */
    val count: Int get() = chats.count { !it.skip && it.dest != null }

    private suspend fun <T> answer(ask: suspend () -> T): T? = try {
        ask()
    } catch (e: CancellationException) {
        throw e
    } catch (_: Throwable) {
        null
    }

    /** Looks through every computer, then asks which board each chat without a card goes to. */
    suspend fun run() = coroutineScope {
        val found = looks.map { l ->
            async {
                // A tunnel being dialled answers within it, one that is off never.
                (withTimeoutOrNull(lookFor) { answer { link.look(l.id, l.name) } } ?: SyncComputer(l.id, l.name)).also { l.found = it }
            }
        }.awaitAll()
        val p = SyncPlan(found, computer)
        plan = p
        step = Step.Sorting
        val sorted = p.asks.map { ask ->
            async {
                val j = answer { link.suggest(ask.computer, ask.body) }
                val list = j?.get("chats")?.array?.mapNotNull { SyncSuggestion.from(it) }
                if (list == null || j["judged"]?.bool == false) judged = false
                p.chats(ask, list)
            }
        }.awaitAll()
        chats.addAll(p.join(sorted.flatten()))
        step = Step.Ready
    }

    fun put(key: String, dest: SyncDest?, skip: Boolean) {
        val i = chats.indexOfFirst { it.key == key }
        if (i >= 0) chats[i] = chats[i].copy(dest = dest, skip = skip, sure = true)
        moving = null
    }

    class Made(val cards: Int, val computers: Set<String>, val failed: Boolean, val error: String?)

    /** Makes the cards, each on its board's computer. The chats of a computer that failed stay. */
    suspend fun make(): Made = coroutineScope {
        moving = null
        step = Step.Making
        val bodies = plan?.picks(board, chats).orEmpty()
        val results = bodies.map { (id, body) ->
            async {
                id to try {
                    Result.success(link.gather(id, body))
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Throwable) {
                    Result.failure(e)
                }
            }
        }.awaitAll()
        val done = results.filter { it.second.isSuccess }.map { it.first }.toSet()
        chats.removeAll { !it.skip && it.dest?.computer in done }
        step = Step.Ready
        val error = results.firstNotNullOfOrNull { (_, r) -> r.exceptionOrNull()?.let { ErrorText.of(it, it.toString()) } ?: r.getOrNull()?.error }
        Made(results.sumOf { it.second.getOrNull()?.added ?: 0 }, done, done.size < results.size, error)
    }

    /** A place chats are in; [takes] says which it takes. */
    class Bucket(val key: String, val kind: Kind, val dest: SyncDest?, val name: String, val on: String?, val chats: List<SyncChat>, val takes: (String) -> Boolean) {
        enum class Kind { Open, Board, Fresh, Held, Skip }
        /** Whether chat [moving] can be put here. */
        fun target(moving: String?): Boolean = moving != null && takes(moving) && chats.none { it.key == moving }
    }

    /** What the sheet shows: the chats that need the person first, the
     *  boards, the new ones, the chats that have a card, and the ones left
     *  out. The new board that the chat being moved could have comes last,
     *  so no bucket shifts under the finger. */
    fun buckets(): List<Bucket> {
        val p = plan ?: return emptyList()
        fun at(d: SyncDest, name: String) = Bucket(
            d.key, if (d.fresh != null) Bucket.Kind.Fresh else Bucket.Kind.Board, d, name,
            p.name(d.computer).takeIf { p.takers.size > 1 }, chats.filter { !it.skip && it.dest?.key == d.key }, { p.fits(it, d) },
        )
        return buildList {
            chats.filter { !it.skip && it.dest == null }.let { if (it.isNotEmpty()) add(Bucket("open", Bucket.Kind.Open, null, "", null, it, { false })) }
            for (c in p.takers) for (b in c.boards) add(at(SyncDest(c.id, b.id), b.name))
            val fresh = chats.filter { !it.skip && it.dest?.fresh != null }.mapNotNull { it.dest }.distinctBy { it.key }
            for (d in fresh) add(at(d, d.fresh.orEmpty()))
            if (p.held.isNotEmpty()) add(Bucket("held", Bucket.Kind.Held, null, "", null, emptyList(), { false }))
            if (chats.isNotEmpty()) add(Bucket("skip", Bucket.Kind.Skip, null, "", null, chats.filter { it.skip }, { true }))
            val own = chats.firstOrNull { it.key == moving }?.let { p.fresh(it) }
            if (own != null && fresh.none { it.key == own.key }) add(at(own, own.fresh.orEmpty()))
        }
    }
}
