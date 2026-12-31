package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

const (
	bpRoom = "room-1"
	bpDM   = "dm-1"
	bpChat = "t1"
)

type bpServer struct {
	mu      sync.Mutex
	pending []map[string]any
	answers []string
}

func (s *bpServer) propose(id, name, thread string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = append(s.pending, map[string]any{"id": id, "proposedByBotId": "alma", "sourceThreadId": thread, "status": "pending",
		"reason": "Watches the release every two hours", "input": map[string]any{"name": name, "avatar": "🧪"}})
}

func (s *bpServer) drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = slices.DeleteFunc(s.pending, func(p map[string]any) bool { return p["id"] == id })
}

func (s *bpServer) answered() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.answers, ",")
}

func (s *bpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id, answer := strings.CutPrefix(r.URL.Path, "/api/bots/proposals/")
	switch {
	case answer:
		var body struct{ Decision string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.answers = append(s.answers, id+" "+body.Decision)
		s.mu.Unlock()
		s.drop(id)
		fmt.Fprint(w, `{}`)
	case r.URL.Path == "/api/bots":
		dm := bpDM
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"proposals": s.pending, "bots": []api.BotProfile{
			{ID: "alma", Slug: "alma", Name: "Alma", Color: "#7c6cf2", IsDefault: true, Enabled: true},
			{ID: "b-res", Slug: "researcher", Name: "Researcher", Color: "#3fa37a", Enabled: true, DmThreadID: &dm},
		}})
	case r.URL.Path == "/api/rooms":
		_ = json.NewEncoder(w).Encode(map[string]any{"rooms": []map[string]any{{"threadId": bpRoom, "title": "Launch room", "mode": "group",
			"members": []map[string]any{{"botId": "alma", "slug": "alma", "name": "Alma", "role": "member", "enabled": true}}}}})
	default:
		fmt.Fprint(w, `{}`)
	}
}

type bpApp struct {
	*App
	t      *testing.T
	srv    *bpServer
	tt     *ui.Tester
	posted chan func()
}

func newBPApp(t *testing.T, lang string, dark bool) *bpApp {
	t.Helper()
	prev := i18n.Language()
	i18n.SetLanguage(lang)
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	srv := &bpServer{}
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	a, _ := liveApp()
	t.Cleanup(a.Close)
	x := &bpApp{App: a, t: t, srv: srv, posted: make(chan func(), 256)}
	a.post = func(fn func()) { x.posted <- fn }
	a.client = api.NewClient(hs.URL)
	a.sidebarShown = true
	a.settingsTree = map[string]any{"ui": map[string]any{sbBotsUIKey: map[string]any{"bots": true, "rooms": true}}}
	at := time.Date(2026, 12, 26, 14, 30, 0, 0, time.UTC)
	for _, id := range []string{bpRoom, bpDM, bpChat} {
		ts := a.state(id)
		ts.data = &api.ThreadWithMessages{Thread: api.Thread{ID: id, Title: id}}
		ts.data.Messages = []api.Message{
			botIMMsgAt(t, id+"-u", "user", at, map[string]any{"type": "text", "text": "Can a bot watch the release?"}),
			botIMMsgAt(t, id+"-a", "assistant", at.Add(time.Second), map[string]any{"type": "text", "text": "I proposed one. Please approve it."}),
		}
	}
	x.tt = ui.NewTester(a.View, 1100, 700)
	x.tt.SetScale(2)
	x.tt.SetDark(dark)
	return x
}

func (x *bpApp) until(what string, cond func() bool) {
	x.t.Helper()
	deadline := time.After(30 * time.Second)
	for !cond() {
		select {
		case fn := <-x.posted:
			fn()
			x.tt.Frame()
		case <-deadline:
			x.t.Fatalf("%s: timed out: %q", what, x.tt.Texts())
		}
	}
}

func (x *bpApp) changed() { x.handleEvent(ev("bot_state_changed", map[string]any{})) }

func (x *bpApp) open(id string) {
	x.current = id
	x.tt.Frame()
}

func (x *bpApp) cards() int { return len(x.tt.FindAll("Proposed bots")) }

// A bot asked for an approval that only Settings offered. Its proposal is
// answered in the room, the DM or the chat it was made in, there at once.
func TestBotProposalIsAnsweredWhereItWasMade(t *testing.T) {
	for _, tc := range []struct{ thread, button, decision string }{
		{bpRoom, "Approve", "approve"},
		{bpDM, "Dismiss", "deny"},
		{bpChat, "Approve", "approve"},
	} {
		t.Run(tc.thread, func(t *testing.T) {
			x := newBPApp(t, "en", false)
			x.open(tc.thread)
			x.srv.propose("p1", "Release Keeper", tc.thread)
			x.changed()
			x.until("the card in an open chat", func() bool { return x.cards() == 1 })
			if !x.tt.HasText("Watches the release every two hours") {
				t.Fatalf("no reason: %q", x.tt.Texts())
			}
			for _, other := range []string{bpRoom, bpDM, bpChat} {
				if x.open(other); (x.cards() == 1) != (other == tc.thread) {
					t.Errorf("%d cards in %s for a proposal of %s", x.cards(), other, tc.thread)
				}
			}
			x.open(tc.thread)
			if err := x.tt.Click(tc.button); err != nil {
				t.Fatal(err)
			}
			x.until("the answered proposal to go", func() bool { return !x.tt.HasText("Release Keeper") })
			if got, want := x.srv.answered(), "p1 "+tc.decision; got != want {
				t.Fatalf("answers %q, want %q", got, want)
			}
		})
	}
}

func TestBotProposalAnsweredElsewhereGoesAway(t *testing.T) {
	x := newBPApp(t, "en", false)
	x.open(bpRoom)
	x.srv.propose("p1", "Release Keeper", bpRoom)
	x.changed()
	x.until("the card", func() bool { return x.cards() == 1 })
	x.srv.drop("p1")
	x.changed()
	x.until("the card and the sidebar's row to go", func() bool { return !x.tt.HasText("Release Keeper") })
}

func TestSidebarProposalOpensWhereItIsAnswered(t *testing.T) {
	x := newBPApp(t, "en", false)
	x.sb.pers.id = bpChat
	x.srv.propose("p1", "Release Keeper", bpRoom)
	x.srv.propose("p2", "Alma's Pick", bpChat)
	x.srv.propose("p3", "Orphan", "")
	x.open(bpDM)
	x.changed()
	x.until("the sidebar's rows", func() bool { return len(x.tt.FindAll("Awaiting approval")) == 3 })
	for range 40 {
		x.tt.Advance(16 * time.Millisecond)
		x.tt.Frame()
	}
	click := func(name string) {
		t.Helper()
		if err := x.tt.Click(name); err != nil {
			t.Fatal(err)
		}
		x.tt.Frame()
	}
	click("Release Keeper")
	if x.current != bpRoom || x.cards() != 1 {
		t.Fatalf("opened %q with %d cards", x.current, x.cards())
	}
	x.td.on = true
	click("Alma's Pick")
	if x.current != bpChat || x.cards() != 1 {
		t.Fatalf("opened %q with %d cards over Today", x.current, x.cards())
	}
	click("Orphan")
	if !x.settingsOpen || x.sw.tab != "bots" {
		t.Fatalf("settings open %v on %q", x.settingsOpen, x.sw.tab)
	}
}

func TestSidebarProposalShowsAmongAllComputers(t *testing.T) {
	r, k, tt, frames := rcAllWindow(t, 280)
	k.bots.loaded = true
	k.client = api.NewClient("http://127.0.0.1:1")
	prop := api.BotProposal{ID: "p1", SourceThreadID: "k2"}
	prop.Input.Name = "Release Keeper"
	k.bots.proposals = []api.BotProposal{prop}
	r.rcSetAll(true)
	frames(40)
	if err := tt.Click("Release Keeper"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	frames(40)
	if r.rcFront() != k || k.current != "k2" {
		t.Fatalf("hq in front %v, chat %q", r.rcFront() == k, k.current)
	}
}

func TestBotProposalShots(t *testing.T) {
	for _, dark := range []bool{false, true} {
		x := newBPApp(t, "ko", dark)
		x.open(bpRoom)
		x.srv.propose("p1", "릴리스 지킴이", bpRoom)
		x.srv.propose("p2", "번역 검수자", bpRoom)
		x.changed()
		x.until("the Korean card", func() bool { return x.tt.HasText("제안된 봇") && x.tt.HasText("승인 대기 중") })
		botIMPump(x.tt)
		botIMShot(t, x.tt, map[bool]string{false: "bot-proposal-light.png", true: "bot-proposal-dark.png"}[dark])
	}
}
