// ALMA_DEV_SCREEN=fold: the home of an opened foldable, over the chats iOS's
// DevThreadsSurface has, with herdr and Alma's conversation behind the tabs,
// for shots side by side with the iPhone Duo's.
// ALMA_DEV_FOLD_OPEN=chat|agents|agent|home opens that page; without it the
// chats' list stands alone. With ALMA_DEV_HERDR_RAIL=1 the agent has a chat.

package me.yetone.alma.threads

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import me.yetone.alma.agents.AgentRoute
import me.yetone.alma.agents.AgentsModel
import me.yetone.alma.agents.DevHerdrFixture
import me.yetone.alma.app.AppModel
import me.yetone.alma.chat.ChatMessage
import me.yetone.alma.chat.ChatThread
import me.yetone.alma.chat.Workspace
import me.yetone.alma.pairing.Pairing
import me.yetone.alma.pairing.PairingLink
import me.yetone.alma.personal.PersonalRoute
import me.yetone.alma.personal.PersonalThread
import me.yetone.alma.settings.PhoneUse
import me.yetone.alma.support.DevFlags
import me.yetone.alma.support.JsonValue
import java.net.URI
import java.time.Instant

@Composable
internal fun DevFoldSurface(app: AppModel) {
    remember { DevFoldFixture.seed(app) }
    LaunchedEffect(Unit) {
        app.requestedThreadId = when (DevFlags.env("ALMA_DEV_FOLD_OPEN")) {
            "chat" -> "c1"
            "agents" -> AgentRoute.HOME
            "agent" -> AgentRoute.PANE_PREFIX + "p3"
            "home" -> PersonalThread.devThread ?: PersonalRoute.HOME
            else -> return@LaunchedEffect
        }
    }
    ThreadsView(app)
}

internal object DevFoldFixture {
    private val now: Instant = Instant.now()
    private fun ago(minutes: Long) = now.minusSeconds(minutes * 60).toString()

    private fun chat(id: String, title: String, project: String?, minutes: Long, generating: Boolean = false, status: String? = null, favorite: Boolean = false) =
        ChatThread.from(JsonValue.of(
            "id" to id, "title" to title, "workspaceId" to project, "isGenerating" to generating, "isFavorited" to favorite,
            "createdAt" to ago(minutes + 30), "updatedAt" to ago(minutes), "metadata" to JsonValue.of("gtdStatus" to status),
        ))!!

    private val chats = listOf(
        chat("c1", "Fix the iOS archive on CI", "w1", 1, generating = true, status = "in_progress"),
        chat("c2", "Why is Friday's TestFlight build missing", "w1", 18, status = "todo"),
        chat("c3", "Landing page hero copy", "w2", 52, status = "todo", favorite = true),
        chat("c4", "Weekend trip to Hakone", null, 95),
        chat("c5", "Settings redesign review", "w1", 160, status = "done"),
        chat("c6", "Flaky UI tests on the Mac mini", "w1", 300, status = "in_progress"),
        chat("c7", "Pricing table for the docs", "w2", 60 * 26),
        chat("c9", "Tax receipts for October", null, 60 * 74),
    )

    private fun row(thread: String, id: String, minutes: Long, role: String, text: String) = ChatMessage.from(JsonValue.of(
        "id" to id, "threadId" to thread, "createdAt" to ago(minutes),
        "message" to mapOf("role" to role, "parts" to listOf(mapOf("type" to "text", "text" to text))),
    ))!!

    private fun conversation(thread: String) = (0 until 8).flatMap { i ->
        val reply = "The vendored SQLite framework had no slice for the new deployment target, so the linker skipped it and the archive step stopped there. ".repeat(1 + i % 3) +
            if (i < 7) "" else "\n\nRebuild it for both slices, with `xcodebuild`:\n\n```sh\nxcodebuild -create-xcframework \\\n  -framework build/ios/SQLite.framework \\\n  -framework build/sim/SQLite.framework \\\n  -output Vendor/SQLite.xcframework\n```\n"
        listOf(
            row(thread, "u$i", (8L - i) * 5, "user", if (i % 2 == 0) "Why did the archive fail on CI this morning?" else "Can you retry it with the cache cleared?"),
            row(thread, "a$i", (8L - i) * 5, "assistant", reply),
        )
    }

    private fun personal(thread: String) = (0 until 6).flatMap { i ->
        val at = (6L - i) * 5
        listOf(
            row(thread, "pu$i", at, "user", if (i % 2 == 0) "Can you check why the build is slow today?" else "Move my 3pm call to tomorrow morning"),
            row(thread, "pa$i", at, "assistant", "Done. The cache was cold after the toolchain update, so the first build compiled everything again; the next one takes a minute. ".repeat(1 + i % 3)),
        )
    }

    fun seed(app: AppModel): Boolean {
        app.devSeedPairing(Pairing("dev-fold", PairingLink(URI("https://here.local"), e2e = false, code = ""), now, "Alma"))
        app.devSeedThreads(chats, listOfNotNull(
            Workspace.from(JsonValue.of("id" to "w1", "name" to "alma", "path" to "/Users/me/code/alma")),
            Workspace.from(JsonValue.of("id" to "w2", "name" to "website", "path" to "/Users/me/code/website")),
        ))
        for (c in chats) app.threadModel(c.id).devSeed(chat(c.id, c.title, c.workspaceId, 1), conversation(c.id), null)
        PhoneUse.set(PhoneUse.BOTH)
        PersonalThread.devThread?.let { id -> app.threadModel(id).devSeed(chat(id, "Alma", null, 5), personal(id), null) }
        val agents = AgentsModel(DevHerdrFixture.Offline("Mac mini"), CoroutineScope(Dispatchers.Main))
        agents.devShow(DevHerdrFixture.here())
        app.devUseAgents(agents, asBackend = true)
        return true
    }
}
