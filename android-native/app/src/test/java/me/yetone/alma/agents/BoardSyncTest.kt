package me.yetone.alma.agents

import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import me.yetone.alma.support.JsonValue
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Sync from Agents without its sheet, as the desktop's bd_sync_plan_test.go. */
class BoardSyncTest {
    private fun pane(peer: String?, machine: String, id: String, title: String, folder: String) =
        SyncPane("hc:" + (peer?.let { "$it/" } ?: "") + id, machine, "$machine|$id", peer, title, folder, "claude")

    private fun m3(peer: String?) = listOf(pane(peer, "M3", "t1n", "Town hall lights", "/p/city-map"), pane(peer, "M3", "t1q", "Fill in the board", "/p/city-map"))
    private fun m4(peer: String?) = listOf(pane(peer, "M4", "t1h", "English labels", "/me/notes-app"), pane(peer, "M4", "t1g", "Sprite sheet", "/me/sprites"))
    private fun pc(peer: String?) = listOf(pane(peer, "PC", "t6", "A larger old town", """C:\city-map"""), pane(peer, "PC", "t7", "Idle frames", """C:\sprites"""))

    /** tower lists every chat and takes cards; the PC's Alma is a release
     *  without suggestions, with a board of its own; air isn't paired. */
    private val tower = SyncComputer(
        "m3", "tower", checked = true, suggest = true,
        boards = listOf(
            SyncBoard("b_alma", "Notes App", "/me/notes-app"),
            SyncBoard("b_city", "City Map", "/p/city-map", filler = "hc:t1q", cards = listOf(SyncCard("An old one", "hc:closed"), SyncCard("To do", null))),
        ),
        panes = m3(null) + m4("air-2") + pc("pc"),
    )
    private val thePc = SyncComputer("pc", "PC", checked = true, boards = listOf(SyncBoard("b_gfx", "Map graphics", cards = listOf(SyncCard("Larger old town map", "hc:t6")))), panes = pc(null))
    private val air = SyncComputer(
        "m4", "air", checked = true, suggest = true, boards = listOf(SyncBoard("b_sprites", "Sprites", "/me/sprites", cards = listOf(SyncCard("Walk", null)))),
        panes = m3("tower-2") + m4(null) + pc("pc"),
    )

    private fun SyncAsk.chats() = body["chats"]!!.array!!.map { it.string }

    /** Whichever computer's board it is asked on, the same chats come, and
     *  one on a card of any computer is told by its board, under any pane id. */
    @Test fun theSameEverywhere() {
        for (first in listOf("m3", "pc")) {
            val p = SyncPlan(listOf(tower, thePc), first)
            assertEquals(listOf(SyncHeld("Larger old town map", "Map graphics", "PC")), p.held)
            assertEquals(listOf("air-2"), p.unchecked)
            assertEquals("m3", p.asks.single().computer)
            assertEquals(listOf("hc:t1n", "hc:air-2/t1h", "hc:air-2/t1g", "hc:pc/t7"), p.asks.single().chats())
        }
    }

    @Test fun aComputerThatDoesNotAnswerIsNamed() {
        val p = SyncPlan(listOf(tower, SyncComputer("pc", "PC")), "m3")
        assertEquals(emptyList<SyncHeld>(), p.held)
        assertEquals(listOf("PC", "air-2"), p.unchecked)
        assertEquals(5, p.asks.single().panes.size)
    }

    /** Two computers that can both take chats: each chat is asked about once,
     *  with the other's boards to choose from; its card is made by the
     *  board's computer, under that computer's pane id. */
    @Test fun eachCardOnItsBoardsComputer() {
        val p = SyncPlan(listOf(tower, thePc, air), "m4")
        assertEquals(emptyList<String>(), p.unchecked)
        val ask = p.asks.single()
        assertEquals("m4", ask.computer)
        assertEquals(listOf("m3 b_alma", "m3 b_city"), ask.body["boards"]!!.array!!.map { it["id"]?.string })
        val chats = p.chats(
            ask,
            listOf(
                SyncSuggestion("hc:tower-2/t1n", "Town hall lights", board = "m3 b_city", sure = true),
                SyncSuggestion("hc:t1g", "Sprite sheet", board = "b_sprites", sure = true),
                SyncSuggestion("hc:pc/t7", "Idle frames", newBoard = "Frames"),
                SyncSuggestion("hc:t1h", "English labels", skip = true),
            ),
        )
        assertEquals(listOf("tower", "air", "PC", "air"), chats.map { it.computer })
        val picks = p.picks("b_sprites", chats)
        assertEquals(listOf("m4", "m3"), picks.keys.toList())
        assertEquals("b_sprites", picks["m4"]!!["board"]?.string)
        assertEquals(listOf("hc:t1g" to "b_sprites", "hc:pc/t7" to null), picks["m4"]!!["picks"]!!.array!!.map { it["paneId"]?.string to it["board"]?.string })
        assertEquals("Frames", picks["m4"]!!["picks"]!!.array!![1]["newBoard"]?.string)
        assertNull(picks["m3"]!!["board"])
        assertEquals("hc:t1n", picks["m3"]!!["picks"]!!.array!!.single()["paneId"]?.string)
    }

    @Test fun onlyWhereItsComputerListsIt() {
        val p = SyncPlan(listOf(tower, thePc), "pc")
        assertTrue(p.fits("PC|t7", SyncDest("m3", "b_city")))
        assertFalse(p.fits("PC|t7", SyncDest("pc", "b_gfx")))
        assertFalse(p.fits("M9|t1", SyncDest("m3", "b_city")))
        val chat = p.chats(p.asks.single(), listOf(SyncSuggestion("hc:pc/t7", "Frames", board = "pc b_gfx", sure = true), SyncSuggestion("hc:gone", "?"))).single()
        assertNull(chat.dest)
        assertFalse(chat.sure)
        assertEquals(SyncDest("m3", fresh = "sprites"), p.fresh(chat))
    }

    /** A chat its own computer put to sleep is a shell from the others: it is
     *  still the one their cards hold, can go on their boards, and goes there
     *  with its agent's name. A new board suggested by two computers is one. */
    @Test fun asleep() {
        val sleepy = tower.copy(panes = tower.panes.map { if (it.peer == "air-2") it.copy(agent = null) else it })
        val own = SyncComputer("m4", "air", checked = true, suggest = true, panes = m4(null))
        val p = SyncPlan(listOf(sleepy, thePc, own), "m3")
        assertEquals(emptyList<String>(), p.unchecked)
        assertEquals(listOf("hc:t1h", "hc:t1g"), p.asks[1].chats())
        val chats = p.join(
            p.chats(p.asks[0], listOf(SyncSuggestion("hc:pc/t7", "Idle frames", newBoard = "Sprite art", sure = true))) +
                p.chats(p.asks[1], listOf(SyncSuggestion("hc:t1h", "English labels", board = "m3 b_alma", sure = true), SyncSuggestion("hc:t1g", "Sprite sheet", newBoard = "sprite art", sure = true))),
        )
        assertEquals("m4", p.fresh(chats[1])?.computer)
        val picks = p.picks("", chats)
        assertEquals(setOf("m3"), picks.keys)
        assertEquals(
            listOf(listOf("hc:pc/t7", null, "Sprite art"), listOf("hc:air-2/t1h", "claude", null), listOf("hc:air-2/t1g", "claude", "Sprite art")),
            picks["m3"]!!["picks"]!!.array!!.map { listOf(it["paneId"]?.string, it["agent"]?.string, it["newBoard"]?.string) },
        )

        val holding = sleepy.copy(boards = listOf(SyncBoard("b_alma", "Notes App", cards = listOf(SyncCard("Labels", "hc:air-2/t1h")))))
        val again = SyncPlan(listOf(holding, thePc, own), "m3")
        assertTrue(SyncHeld("Labels", "Notes App", "tower") in again.held)
        assertFalse("hc:t1h" in again.asks[1].chats())
    }

    /** Nothing new: the board it was asked on still has its cards worded again. */
    @Test fun nothingNew() {
        assertEquals("b_city", SyncPlan(listOf(tower), "m3").picks("b_city", emptyList())["m3"]!!["board"]?.string)
        assertTrue(SyncPlan(listOf(tower, thePc), "pc").picks("b_gfx", emptyList()).isEmpty())
    }

    private class Link(val found: List<SyncComputer>, val answer: JsonValue?, val fails: Set<String> = emptySet()) : BoardSyncLink {
        val made = ArrayList<Pair<String, JsonValue>>()
        override val computers = found.map { it.id to it.name }
        override suspend fun look(id: String, name: String): SyncComputer? {
            val c = found.first { it.id == id }
            if (!c.checked) delay(60_000)
            return c
        }
        override suspend fun suggest(id: String, body: JsonValue): JsonValue = answer ?: throw IllegalStateException("offline")
        override suspend fun gather(id: String, body: JsonValue): BoardGather {
            if (id in fails) throw IllegalStateException("disk full")
            made += id to body
            return BoardGather(body["picks"]!!.array!!.size)
        }
    }

    /** With no answer every chat is the person's to place; nothing is made
     *  until told to, and the chats of a computer that failed stay. */
    @Test fun theSheet() = runBlocking {
        val link = Link(listOf(tower, SyncComputer("off", "studio")), null)
        val s = BoardSync(link, "m3", "b_city", lookFor = 50)
        s.run()
        assertEquals(BoardSync.Step.Ready, s.step)
        assertFalse(s.judged)
        assertEquals(0, s.count)
        assertEquals(BoardSync.Bucket.Kind.Open, s.buckets().first().kind)
        assertEquals(5, s.buckets().first().chats.size)

        s.moving = "M4|t1g"
        val b = s.buckets().last()
        assertEquals("sprites", b.name)
        assertTrue(b.target(s.moving))
        s.put("M4|t1g", b.dest, false)
        s.put("M4|t1h", SyncDest("m3", "b_alma"), false)
        s.put("PC|t6", null, true)
        assertEquals(2, s.count)
        assertNull(s.moving)
        assertTrue(link.made.isEmpty())

        val r = s.make()
        assertEquals(2, r.cards)
        assertNull(r.error)
        assertEquals("m3", link.made.single().first)
        assertEquals(0, s.count)
        assertEquals(3, s.chats.size)

        val bad = BoardSync(Link(listOf(tower), null, fails = setOf("m3")), "m3", "b_city", lookFor = 50)
        bad.run()
        bad.put("M4|t1h", SyncDest("m3", "b_alma"), false)
        val f = bad.make()
        assertTrue(f.error!!.contains("disk full"))
        assertEquals(1, bad.count)
    }
}
