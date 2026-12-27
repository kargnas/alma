package me.yetone.alma.agents

import android.graphics.Bitmap
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.CompletableDeferred
import me.yetone.alma.design.LocalDark
import me.yetone.alma.design.Theme
import me.yetone.alma.support.JsonValue
import me.yetone.alma.support.L10n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

/** Sync from Agents' sheet in Korean, to look at by eye, moved through by
 *  taps: the computers looked through, twelve chats in their buckets, one
 *  picked up and put elsewhere, and the cards made. */
@RunWith(AndroidJUnit4::class)
class BoardSyncShotTest {
    @get:Rule val rule = createComposeRule()

    private fun pane(core: String, on: String, id: String, title: String, folder: String): SyncPane {
        val peer = on.takeIf { core != it }
        return SyncPane("hc:" + (peer?.let { "$it/" } ?: "") + id, on, "$on|$id", peer, title, folder)
    }

    private fun panes(core: String) = listOf(
        pane(core, "M4", "t1h", "알마 한국어 UI 계급명 영어 복원 PR", "/me/alma-fork"),
        pane(core, "M4", "t1k", "PR #260 main 싱크 규칙 변경", "/me/alma-fork"),
        pane(core, "M4", "t1m", "PR 163 머지 확인", "/me/projects"),
        pane(core, "M4", "t1g", "고양이 3D 바디 Mac 재구성", "/me/cats-render"),
        pane(core, "M4", "t1r", "claude in home", "/me"),
        pane(core, "M3", "t1n", "페닌슐라 호텔 정면 빨간 등 적용", "/p/hk-citywalk"),
        pane(core, "M3", "t1p", "미니맵 북고정 및 전체화면 지도", "/p/hk-citywalk"),
        pane(core, "M3", "t1s", "트램 정류장 안내 방송을 광둥어, 영어, 만다린 순서로 재생", "/p/hk-citywalk"),
        pane(core, "M3", "t1d", "claude in p", "/p"),
        pane(core, "PC", "t6", "센트럴 맵 영역 확장", """C:\hk-citywalk"""),
        pane(core, "PC", "t7", "Scottish Fold cats render", """C:\cats-render"""),
        pane(core, "PC", "t9", "현재 대비 2배 실사화 그래픽", """C:\hk-citywalk"""),
    )

    private inner class Fake(val judged: Boolean) : BoardSyncLink {
        val hold = CompletableDeferred<Unit>()
        val made = ArrayList<Pair<String, JsonValue>>()
        override val computers = listOf("m3" to "mbp3", "m4" to "mbp4", "pc" to "PC", "off" to "studio")
        override suspend fun look(id: String, name: String): SyncComputer? = when (id) {
            "m3" -> SyncComputer(
                id, name, checked = true, suggest = true, panes = panes("M3"),
                boards = listOf(SyncBoard("b_hk", "HK Citywalk", "/p/hk-citywalk", cards = listOf(SyncCard("옛 카드", "hc:gone"))), SyncBoard("b_alma", "Alma Features", "/me/alma-fork")),
            )
            "m4" -> SyncComputer(id, name, checked = true, suggest = true, panes = panes("M4"))
            "pc" -> SyncComputer(
                id, name, checked = true, panes = panes("PC").filter { it.peer == null },
                boards = listOf(SyncBoard("b_gfx", "HK graphics", cards = listOf(SyncCard("센트럴 맵 영역 확장", "hc:t6"), SyncCard("현재 대비 2배 실사화 그래픽", "hc:t9")))),
            )
            else -> null
        }
        override suspend fun suggest(id: String, body: JsonValue): JsonValue {
            hold.await()
            return JsonValue.of("judged" to judged, "chats" to body["chats"]!!.array!!.map { j ->
                val pane = j.string!!
                val p = panes("M3").first { it.id == pane }
                val t = pane.substringAfterLast('/').substringAfterLast(':')
                val to = when {
                    t == "t1r" || t == "t1d" -> arrayOf("skip" to true, "empty" to true, "sure" to true)
                    "hk-citywalk" in p.folder -> arrayOf("board" to "b_hk", "sure" to true)
                    "alma-fork" in p.folder -> arrayOf("board" to "b_alma", "sure" to true)
                    !judged -> arrayOf("sure" to false)
                    t == "t1m" -> arrayOf("board" to "b_alma", "sure" to false)
                    else -> arrayOf("newBoard" to "고양이 렌더", "sure" to true)
                }
                JsonValue.of("paneId" to pane, "title" to p.title, *to)
            })
        }
        override suspend fun gather(id: String, body: JsonValue): BoardGather {
            made += id to body
            return BoardGather(body["picks"]!!.array!!.size)
        }
    }

    @Test fun sync() {
        val before = L10n.choice
        L10n.set(L10n.KO)
        var dark by mutableStateOf(false)
        var sheet by mutableStateOf<BoardSync?>(null)
        rule.mainClock.autoAdvance = false
        rule.setContent {
            CompositionLocalProvider(LocalDark provides dark) {
                Box(Modifier.fillMaxSize().background(Theme.Surface.background)) {
                    sheet?.let { key(it) { BoardSyncSheet(it) { sheet = null } } }
                }
            }
        }
        val width = rule.activityWidth()
        val dir = InstrumentationRegistry.getInstrumentation().targetContext.getExternalFilesDir("board-sync-shots")!!
        fun settle() = repeat(3) {
            rule.mainClock.advanceTimeBy(700)
            rule.waitForIdle()
            Thread.sleep(150)
        }
        fun save(name: String) {
            settle()
            val bmp = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
            File(dir, "$width-$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
        try {
            for (scheme in listOf("light", "dark")) {
                dark = scheme == "dark"
                val link = Fake(judged = true)
                val s = BoardSync(link, "m3", "b_hk")
                sheet = s
                save("1-sorting-$scheme")
                link.hold.complete(Unit)
                save("2-ready-$scheme")
                assertEquals(8, s.count)
                rule.onNodeWithText("PR 163 머지 확인").performClick()
                save("3-moving-$scheme")
                rule.onNodeWithContentDescription("‘HK Citywalk’ 칸으로 옮기기").performClick()
                settle()
                assertEquals("b_hk", s.chats.first { it.key == "M4|t1m" }.dest?.board)
                assertTrue(link.made.isEmpty())
                rule.onNodeWithText("카드 8장 만들기").performClick()
                settle()
                assertEquals(listOf("m3"), link.made.map { it.first })
                assertEquals(null, sheet)

                val unjudged = Fake(judged = false).also { it.hold.complete(Unit) }
                sheet = BoardSync(unjudged, "m3", "b_hk")
                save("4-unjudged-$scheme")
                rule.onNodeWithText("취소").performClick()
                settle()
                assertEquals(null, sheet)
                assertTrue(unjudged.made.isEmpty())
            }
        } finally {
            L10n.set(before)
        }
    }

    private fun androidx.compose.ui.test.junit4.ComposeContentTestRule.activityWidth(): Int =
        InstrumentationRegistry.getInstrumentation().targetContext.resources.configuration.screenWidthDp
}
