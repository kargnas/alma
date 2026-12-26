package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yetone/alma/server-go/internal/bots"
	"github.com/yetone/alma/server-go/internal/genreg"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/router"
	"github.com/yetone/alma/server-go/internal/threads"
	"github.com/yetone/alma/server-go/internal/threadshttp"
)

// A room's bots think in hidden lanes, so a proposal named a thread the user
// can't open. It belongs to the room, also once the lane is replaced, and
// only the user answers it.
func TestBotProposalNamesTheChatTheUserSees(t *testing.T) {
	ctx := context.Background()
	db, dir := openBotsServerTestDB(t)
	t.Setenv("ALMA_USER_DATA_DIR", dir)
	s := &Server{cfg: Config{DataDir: dir}, db: db, Registry: router.New("")}
	s.Threads = threads.New(func() string { return "" }, "", nil, nil, nil)
	s.Threads.EnableControls(&threads.Controls{Gen: &genreg.Registry{}, DB: s.DB})
	s.Threads.LocalHub = func() bool { return true }
	s.initBots(&threadshttp.Service{DB: s.DB}, nil)
	h := &serverBotHost{s: s, ths: &threadshttp.Service{DB: s.DB}}

	do := func(method, path, token string, body any, out any) int {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		if token != "" {
			req.Header.Set("X-Alma-Turn-Token", token)
		}
		rec := httptest.NewRecorder()
		if err := s.Registry.Lookup(req).Handler(rec, req, raw, false); err != nil {
			t.Fatal(err)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatalf("%s %s: %s", method, path, rec.Body.String())
			}
		}
		return rec.Code
	}
	thread := func(id string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	plain := func(title string, meta *jsonx.Object) string {
		return thread(s.createThreadForBots(ctx, title, "openai:gpt", meta))
	}
	room := thread(h.CreateRoomThread(ctx, "Room", "openai:gpt", ""))
	lane := thread(h.CreateRoomLane(ctx, room, bots.DefaultBotID, "Room lane", "openai:gpt"))
	chat, gone := plain("Chat", nil), plain("Gone", nil)
	run, task := jsonx.NewObject(), jsonx.NewObject()
	run.Set("botId", bots.DefaultBotID)
	run.Set("roomThreadId", room)
	task.Set("personalRun", run)
	goalTask := plain("Goal task", task)

	want := map[string]string{}
	propose := func(name, from, shown string) string {
		t.Helper()
		var p bots.BotProposal
		token := s.botBashEnv(ctx, from)["ALMA_TURN_TOKEN"]
		if code := do("POST", "/api/bots/proposals", token, map[string]any{"name": name, "sourceThreadId": from}, &p); code != 200 {
			t.Fatalf("proposing from %s: %d", name, code)
		}
		want[name] = shown
		return p.ID
	}
	first := propose("room", lane, room)
	propose("goal task", goalTask, room)
	propose("chat", chat, chat)
	propose("deleted chat", gone, "")
	if _, err := s.Bots.Registry.ProposeBot(bots.DefaultBotID, bots.CreateBotInput{Name: "stored under the lane"}, "", lane); err != nil {
		t.Fatal(err)
	}
	want["stored under the lane"] = room

	check := func(when string) {
		t.Helper()
		var got struct {
			Proposals []bots.BotProposal `json:"proposals"`
		}
		do("GET", "/api/bots?all=1", "", nil, &got)
		if len(got.Proposals) != len(want) {
			t.Fatalf("%s: %d proposals, want %d", when, len(got.Proposals), len(want))
		}
		for _, p := range got.Proposals {
			if p.SourceThreadID != want[p.Input.Name] {
				t.Errorf("%s: %q is answered in %q, want %q", when, p.Input.Name, p.SourceThreadID, want[p.Input.Name])
			}
		}
	}
	if err := h.DeleteThread(ctx, gone); err != nil {
		t.Fatal(err)
	}
	check("pending")
	if err := h.DeleteThread(ctx, lane); err != nil {
		t.Fatal(err)
	}
	want["stored under the lane"] = ""
	check("lane replaced")

	botToken := s.botBashEnv(ctx, room)["ALMA_TURN_TOKEN"]
	if code := do("POST", "/api/bots/proposals/"+first, botToken, map[string]any{"decision": "approve"}, nil); code != 403 {
		t.Fatalf("a bot approved a proposal: %d", code)
	}
	check("a bot tried to approve")
	if code := do("POST", "/api/bots/proposals/"+first, "", map[string]any{"decision": "approve"}, nil); code != 200 {
		t.Fatalf("the user's approval: %d", code)
	}
	delete(want, "room")
	check("approved")
}

func TestBotProposalReasonIsCutBetweenCharacters(t *testing.T) {
	db, dir := openBotsServerTestDB(t)
	reg := bots.NewRegistry((&Server{db: db}).DB, dir)
	p, err := reg.ProposeBot(bots.DefaultBotID, bots.CreateBotInput{Name: "Helper"}, strings.Repeat("가", 200), "")
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(p.Reason) || p.Reason != strings.Repeat("가", 133) {
		t.Fatalf("reason %q", p.Reason)
	}
}
