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
        SyncPane("hc:" + (peer?.let { "$it/" } ?: "") + id, machine, "$machine|$id", peer, title, folder)

    private fun m3(peer: String?) = listOf(pane(peer, "M3", "t1n", "Red lanterns", "/p/hk-citywalk"), pane(peer, "M3", "t1q", "Fill in the board", "/p/hk-citywalk"))
    private fun m4(peer: String?) = listOf(pane(peer, "M4", "t1h", "English ranks", "/me/alma-fork"), pane(peer, "M4", "t1g", "Cat body", "/me/cats-render"))
    private fun pc(peer: String?) = listOf(pane(peer, "PC", "t6", "A larger Central", """C:\hk-citywalk"""), pane(peer, "PC", "t7", "Scottish Fold", """C:\cats-render"""))

    /** mbp3 lists every chat and takes cards; the PC's Alma is a release
     *  without suggestions, with a board of its own; mbp4 isn't paired. */
    private val mbp3 = SyncComputer(
        "m3", "mbp3", checked = true, suggest = true,
        boards = listOf(
            SyncBoard("b_alma", "Alma Features", "/me/alma-fork"),
            SyncBoard("b_hk", "HK Citywalk", "/p/hk-citywalk", filler = "hc:t1q", cards = listOf(SyncCard("An old one", "hc:closed"), SyncCard("To do", null))),
        ),
        panes = m3(null) + m4("mbp-m4") + pc("pc"),
    )
    private val thePc = SyncComputer("pc", "PC", checked = true, boards = listOf(SyncBoard("b_gfx", "HK graphics", cards = listOf(SyncCard("Larger Central map", "hc:t6")))), panes = pc(null))
    private val mbp4 = SyncComputer(
        "m4", "mbp4", checked = true, suggest = true, boards = listOf(SyncBoard("b_cats", "Cats", "/me/cats-render", cards = listOf(SyncCard("Fur", null)))),
        panes = m3("mbp-m3") + m4(null) + pc("pc"),
    )

    private fun SyncAsk.chats() = body["chats"]!!.array!!.map { it.string }

    /** Whichever computer's board it is asked on, the same chats come, and
     *  one on a card of any computer is told by its board, under any pane id. */
    @Test fun theSameEverywhere() {
        for (first in listOf("m3", "pc")) {
            val p = SyncPlan(listOf(mbp3, thePc), first)
            assertEquals(listOf(SyncHeld("Larger Central map", "HK graphics", "PC")), p.held)
            assertEquals(listOf("mbp-m4"), p.unchecked)
            assertEquals("m3", p.asks.single().computer)
            assertEquals(listOf("hc:t1n", "hc:mbp-m4/t1h", "hc:mbp-m4/t1g", "hc:pc/t7"), p.asks.single().chats())
        }
    }

    @Test fun aComputerThatDoesNotAnswerIsNamed() {
        val p = SyncPlan(listOf(mbp3, SyncComputer("pc", "PC")), "m3")
        assertEquals(emptyList<SyncHeld>(), p.held)
        assertEquals(listOf("PC", "mbp-m4"), p.unchecked)
        assertEquals(5, p.asks.single().panes.size)
    }

    /** Two computers that can both take chats: each chat is asked about once,
     *  with the other's boards to choose from; its card is made by the
     *  board's computer, under that computer's pane id. */
    @Test fun eachCardOnItsBoardsComputer() {
        val p = SyncPlan(listOf(mbp3, thePc, mbp4), "m4")
        assertEquals(emptyList<String>(), p.unchecked)
        val ask = p.asks.single()
        assertEquals("m4", ask.computer)
        assertEquals(listOf("m3 b_alma", "m3 b_hk"), ask.body["boards"]!!.array!!.map { it["id"]?.string })
        val chats = p.chats(
            ask,
            listOf(
                SyncSuggestion("hc:mbp-m3/t1n", "Red lanterns", board = "m3 b_hk", sure = true),
                SyncSuggestion("hc:t1g", "Cat body", board = "b_cats", sure = true),
                SyncSuggestion("hc:pc/t7", "Scottish Fold", newBoard = "Folds"),
                SyncSuggestion("hc:t1h", "English ranks", skip = true),
            ),
        )
        assertEquals(listOf("mbp3", "mbp4", "PC", "mbp4"), chats.map { it.computer })
        val picks = p.picks("b_cats", chats)
        assertEquals(listOf("m4", "m3"), picks.keys.toList())
        assertEquals("b_cats", picks["m4"]!!["board"]?.string)
        assertEquals(listOf("hc:t1g" to "b_cats", "hc:pc/t7" to null), picks["m4"]!!["picks"]!!.array!!.map { it["paneId"]?.string to it["board"]?.string })
        assertEquals("Folds", picks["m4"]!!["picks"]!!.array!![1]["newBoard"]?.string)
        assertNull(picks["m3"]!!["board"])
        assertEquals("hc:t1n", picks["m3"]!!["picks"]!!.array!!.single()["paneId"]?.string)
    }

    @Test fun onlyWhereItsComputerListsIt() {
        val p = SyncPlan(listOf(mbp3, thePc), "pc")
        assertTrue(p.fits("PC|t7", SyncDest("m3", "b_hk")))
        assertFalse(p.fits("PC|t7", SyncDest("pc", "b_gfx")))
        assertFalse(p.fits("M9|t1", SyncDest("m3", "b_hk")))
        val chat = p.chats(p.asks.single(), listOf(SyncSuggestion("hc:pc/t7", "Fold", board = "pc b_gfx", sure = true), SyncSuggestion("hc:gone", "?"))).single()
        assertNull(chat.dest)
        assertFalse(chat.sure)
        assertEquals(SyncDest("m3", fresh = "cats-render"), p.fresh(chat))
    }

    /** Nothing new: the board it was asked on still has its cards worded again. */
    @Test fun nothingNew() {
        assertEquals("b_hk", SyncPlan(listOf(mbp3), "m3").picks("b_hk", emptyList())["m3"]!!["board"]?.string)
        assertTrue(SyncPlan(listOf(mbp3, thePc), "pc").picks("b_gfx", emptyList()).isEmpty())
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
        val link = Link(listOf(mbp3, SyncComputer("off", "studio")), null)
        val s = BoardSync(link, "m3", "b_hk", lookFor = 50)
        s.run()
        assertEquals(BoardSync.Step.Ready, s.step)
        assertFalse(s.judged)
        assertEquals(0, s.count)
        assertEquals(BoardSync.Bucket.Kind.Open, s.buckets().first().kind)
        assertEquals(5, s.buckets().first().chats.size)

        s.moving = "M4|t1g"
        val b = s.buckets().last()
        assertEquals("cats-render", b.name)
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

        val bad = BoardSync(Link(listOf(mbp3), null, fails = setOf("m3")), "m3", "b_hk", lookFor = 50)
        bad.run()
        bad.put("M4|t1h", SyncDest("m3", "b_alma"), false)
        val f = bad.make()
        assertTrue(f.error!!.contains("disk full"))
        assertEquals(1, bad.count)
    }
}
