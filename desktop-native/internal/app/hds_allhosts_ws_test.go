package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// allWsFake is three computers with a herdr each, by their id, and one that
// can't be reached. Their workspaces and tabs go by the same ids, and two
// workspaces by the same name.
type allWsFake struct {
	mu     sync.Mutex
	writes []string
}

type allWsChat struct{ ws, title, status string }

var allWsChats = map[string][]allWsChat{
	"local":  {{"alma", "Plan the release", "done"}, {"alma", "Move the queue", "working"}},
	"studio": {{"alma", "Port the relay", "blocked"}},
	"pc":     {{"games", "Draw the map", "working"}, {"games", "Fix the score", "idle"}},
}

func (f *allWsFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	core, p := "local", r.URL.Path
	if rest, ok := strings.CutPrefix(p, "/api/herdr-remote/t/"); ok {
		core, p, _ = strings.Cut(rest, "/")
		p = "/" + p
	}
	chats, on := allWsChats[core]
	if !on {
		http.Error(w, "no tunnel", http.StatusBadGateway)
		return
	}
	js := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	if r.Method != http.MethodGet {
		f.mu.Lock()
		f.writes = append(f.writes, core+" "+r.Method+" "+p)
		f.mu.Unlock()
	}
	switch p {
	case "/ws/herdr":
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		var tabs, panes []any
		for i, ch := range chats {
			id := string(rune('1' + i))
			tabs = append(tabs, map[string]any{"tab_id": "t" + id, "workspace_id": "w1", "number": i + 1, "label": ch.title, "agent_status": ch.status})
			panes = append(panes, map[string]any{"pane_id": "p" + id, "tab_id": "t" + id, "workspace_id": "w1", "cwd": "/code/" + ch.ws,
				"agent": "claude", "agent_status": ch.status, "terminal_title_stripped": ch.title})
		}
		for _, m := range []any{map[string]any{"type": "herdr", "online": true}, map[string]any{"type": "snapshot", "snapshot": map[string]any{
			"version": "1", "workspaces": []any{map[string]any{"workspace_id": "w1", "label": chats[0].ws, "tab_count": len(chats)}}, "tabs": tabs, "panes": panes}}} {
			b, _ := json.Marshal(m)
			_ = c.Write(r.Context(), websocket.MessageText, b)
		}
		_, _, _ = c.Read(r.Context())
	case "/api/herdr/info":
		js(map[string]any{"online": true})
	case "/api/herdr/done":
		if r.Method == http.MethodPut {
			js(map[string]any{"tabs": map[string]any{"t1": 1}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// newAllWsWin is the Herdr sidebar over them, on All computers.
func newAllWsWin(t *testing.T, style string, dark bool) (*syncWin, *allWsFake) {
	t.Helper()
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "ui-prefs.json"))
	artPrefSet(hdsWsStylePref, style)
	f := &allWsFake{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	theme.RegisterFonts()
	s := &syncWin{t: t, a: New(), ch: make(chan func(), 256)}
	t.Cleanup(s.a.cancel)
	s.a.post = func(fn func()) {
		select {
		case s.ch <- fn:
		case <-s.a.ctx.Done():
		}
	}
	s.a.hds.reg = herdr.NewRegistry(srv.URL, rcFakeRemote{[]herdr.RemoteHost{{ID: "studio", Label: "Studio"}, {ID: "off", Label: "Attic"}, {ID: "pc", Label: "Living room PC"}}}, hdsPrefs{})
	t.Cleanup(s.a.hds.reg.Close)
	s.a.hds.watched = map[string]bool{}
	s.a.hds.reg.Refresh()
	s.a.hdsSetAllHosts(true)
	s.a.navigate("/agents")
	s.tt = ui.NewTester(func(c *ui.Context) {
		p := s.a.palette(c)
		s.a.hdsFollowRoute()
		sel := s.a.hdsSelected()
		ui.Column(c).Fill().Background(p.Sidebar).Children(func() {
			hdsTestHead(s.a, c, p, sel)
			s.a.hdsNav(c, p, sel)
		})
		s.a.hdsCtxMenuView(c, p, sel)
		s.a.hdsDialogs(c, p, sel)
	}, 280, 760)
	s.tt.SetScale(2)
	s.tt.SetDark(dark)
	s.until("every computer's chats", func() bool {
		return s.tt.HasText("Plan the release") && s.tt.HasText("Port the relay") && s.tt.HasText("Draw the map")
	})
	return s, f
}

// settle runs the animations out.
func (s *syncWin) settle() {
	for range 30 {
		s.tt.Advance(16 * time.Millisecond)
	}
}

// allWsBar is whether the filter stands over the list.
func allWsBar(s *syncWin) bool { return s.tt.HasText("All") || s.tt.HasText("All workspaces") }

func allWsListed(s *syncWin) (out []string) {
	for _, title := range []string{"Plan the release", "Move the queue", "Port the relay", "Draw the map", "Fix the score"} {
		if s.tt.HasText(title) {
			out = append(out, title)
		}
	}
	return out
}

func TestHdsAllComputersWorkspaces(t *testing.T) {
	every := []string{"Plan the release", "Move the queue", "Port the relay", "Draw the map", "Fix the score"}
	for _, style := range []string{hdsWsFilter, hdsWsChips, hdsWsCards, hdsWsDeck, hdsWsDropdown, hdsWsTree} {
		t.Run(style, func(t *testing.T) {
			s, _ := newAllWsWin(t, style, false)
			artThumbShot(t, s.tt, "all-ws-"+style)
			if got := allWsListed(s); !slices.Equal(got, every) {
				t.Fatalf("All lists %q", got)
			}
			if !s.tt.HasText("Attic") || allWsBar(s) == (style == hdsWsTree || style == hdsWsFilter) {
				t.Fatalf("filter or the unreachable computer: %q", s.tt.Texts())
			}
			hdsTestGroupMenu(t, s.tt, s.settle)
			for _, want := range []string{"Workspace style", "Sort workspaces"} {
				if !s.tt.HasText(want) {
					t.Errorf("no %q in the menu", want)
				}
			}
			s.tt.Key(0, ui.KeyEscape)
			if style == hdsWsTree {
				return
			}
			s.a.hdsPickProject(s.a.hdsFilterSel(s.a.hdsSelected()), hdsLastKey("studio", "w1"))
			s.until("studio's alma alone", func() bool { return slices.Equal(allWsListed(s), []string{"Port the relay"}) })
			artThumbShot(t, s.tt, "all-ws-"+style+"-picked")
			if got := s.a.cvRoute(); got != herdr.PaneRoute("studio", "p1") {
				t.Errorf("the pick opened %q", got)
			}
		})
	}
}

// The filter icon's menu holds every computer's workspaces; the picked one is
// named under the tabs and managed on its own computer.
func TestHdsAllComputersFilterMenu(t *testing.T) {
	s, f := newAllWsWin(t, hdsWsFilter, false)
	s.a.hds.reg.Activity("local").MarkUnread("p1")
	s.click("Filter")
	s.settle()
	artThumbShot(t, s.tt, "all-ws-filter-menu")
	for _, want := range []string{"All workspaces", "alma · Studio", "games · Living room PC", "Unread only"} {
		if !s.tt.HasText(want) {
			t.Fatalf("no %q in the menu: %q", want, s.tt.Texts())
		}
	}
	s.click("games · Living room PC")
	s.until("games alone", func() bool { return slices.Equal(allWsListed(s), []string{"Draw the map", "Fix the score"}) })
	artThumbShot(t, s.tt, "all-ws-filter-named")
	s.click("games · Living room PC")
	s.settle()
	r, ok := s.tt.Find("Manage games")
	if !ok {
		t.Fatalf("no Manage games: %q", s.tt.Texts())
	}
	s.tt.Move(r.X+r.W/2, r.Y+r.H/2)
	s.settle()
	s.click("Close workspace…")
	s.settle()
	s.click("Close workspace")
	s.until("the close", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.writes) > 0 })
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.writes {
		if !strings.HasPrefix(w, "pc ") {
			t.Errorf("closed on another computer: %s", w)
		}
	}
	s.click("All workspaces")
	s.until("every chat again", func() bool { return len(allWsListed(s)) == 5 })
}

// The numbers are every computer's together, and two workspaces of the same
// name and id stay two.
func TestHdsAllComputersCounts(t *testing.T) {
	s, _ := newAllWsWin(t, hdsWsCards, true)
	artThumbShot(t, s.tt, "all-ws-dark")
	all := s.a.hdsFilterSel(s.a.hdsSelected())
	st := s.a.hdsWsStats(all, time.Now().UnixMilli())
	for id, want := range map[string]hdsWsStat{
		"":                         {tabs: 5, working: 2},
		hdsLastKey("local", "w1"):  {tabs: 2, working: 1},
		hdsLastKey("studio", "w1"): {tabs: 1, waiting: true},
		hdsLastKey("pc", "w1"):     {tabs: 2, working: 1},
	} {
		if st[id] != want {
			t.Errorf("%q: %+v, want %+v", id, st[id], want)
		}
	}
	for _, want := range []string{"5 tabs", "1 tab", "2 tabs"} {
		if !s.tt.HasText(want) {
			t.Errorf("no %q in %q", want, s.tt.Texts())
		}
	}

	// A click on a card keeps to it, a second one on All lists them again.
	s.click("games · Living room PC")
	if got := allWsListed(s); !slices.Equal(got, []string{"Draw the map", "Fix the score"}) {
		t.Fatalf("games lists %q", got)
	}
	s.click("All")
	if got := allWsListed(s); len(got) != 5 {
		t.Fatalf("All lists %q", got)
	}
	// It is All computers' own pick: the computer alone keeps to its own.
	s.a.hdsSetProject("pc", "w1")
	s.a.hdsShowHost("local")
	if got := s.a.hdsProject("pc"); got != "" {
		t.Errorf("the pick followed to the computer alone: %q", got)
	}
}

// A chat marked Done waits on nobody in the filter either, nor do the agents
// it started. One of the same id on another computer still does.
func TestHdsAllComputersDone(t *testing.T) {
	s, _ := newAllWsWin(t, hdsWsCards, false)
	a := s.a
	done := func(host string) {
		t.Helper()
		if err := a.hdsSelOf(a.hdsSelected(), host).Store.SetDone(a.ctx, "t1", 1, false); err != nil {
			t.Fatal(err)
		}
	}
	waiting := func() bool {
		all := a.hdsFilterSel(a.hdsSelected())
		return a.hdsWsStats(all, time.Now().UnixMilli())[hdsLastKey("studio", "w1")].waiting
	}
	done("local")
	if !waiting() {
		t.Error("a chat Done here silenced studio's")
	}
	done("studio")
	if waiting() {
		t.Error("studio's chat still waits after Done")
	}

	st := herdr.State{DoneTabs: map[string]int64{hdsLastKey("pc", "t1"): 1}}
	st.Snapshot = hdsAllSnapshot([]hdsSel{{Host: &herdr.Host{ID: "pc"}, State: herdr.State{Snapshot: herdr.Snapshot{
		Tabs:  []herdr.Tab{{ID: "t1"}, {ID: "t2"}},
		Panes: []herdr.Pane{{ID: "p1", TabID: "t1", Agent: "claude"}, {ID: "p2", TabID: "t2", Agent: "claude", Parent: "p1"}},
	}}}})
	if !st.PutAway(1)(hdsLastKey("pc", "t2")) {
		t.Error("an agent its chat started still waits after Done")
	}
}

func TestHdsAllComputersPinnedLaterUnread(t *testing.T) {
	s, _ := newAllWsWin(t, hdsWsChips, false)
	a := s.a
	a.hdsSetPinned("studio", "t1", true)
	a.hdsSetPinned("pc", "t1", true)
	a.hdsSaveLocalLater("pc", map[string]int64{"t2": 1 << 60})
	a.hdsSetProject("pc", "w1")
	s.until("the pick", func() bool { return !s.tt.HasText("Plan the release") })
	artThumbShot(t, s.tt, "all-ws-pinned-later")
	if got := allWsListed(s); !slices.Equal(got, []string{"Draw the map", "Fix the score"}) || !s.tt.HasText("Pinned") || !s.tt.HasText("Later") {
		t.Fatalf("pinned and later of the pick: %q", s.tt.Texts())
	}

	// Unread lists what is shown, on whichever computer.
	a.hdsSetProject(hdsAllID, "")
	a.hds.reg.Activity("local").MarkUnread("p1")
	a.hds.unreadOnly = true
	s.until("only unread", func() bool { return slices.Equal(allWsListed(s), []string{"Plan the release"}) })
	a.hdsSetProject("pc", "w1")
	s.until("none unread there", func() bool { return len(allWsListed(s)) == 0 })
	if !s.tt.HasText("All caught up") {
		t.Errorf("nothing said: %q", s.tt.Texts())
	}
}

// A menu acts on the computer its workspace or chat is on, not on the
// selected one, whose own go by the same ids.
func TestHdsAllComputersMenus(t *testing.T) {
	s, f := newAllWsWin(t, hdsWsCards, false)
	right := func(what string) {
		t.Helper()
		if err := s.tt.RightClick(what); err != nil {
			t.Fatal(err)
		}
		s.until("the menu", func() bool { return s.a.hds.ctxMenu != nil })
	}
	right("alma · Studio")
	s.click("Pin")
	if got := s.a.hdsPinnedWorkspaces("studio"); !slices.Equal(got, []string{"w1"}) || len(s.a.hdsPinnedWorkspaces("local")) > 0 {
		t.Fatalf("pinned %q on studio, %q here", got, s.a.hdsPinnedWorkspaces("local"))
	}
	if got := s.a.hdsWsSpacesOf(s.a.hdsFilterSel(s.a.hdsSelected())); got[1].ID != hdsLastKey("studio", "w1") {
		t.Errorf("the pinned one is not first: %q", got[1].ID)
	}
	for _, what := range []string{"games · Living room PC", "Draw the map"} {
		right(what)
		if what == "games · Living room PC" {
			s.click("Close workspace…")
			s.click("Close workspace")
		} else {
			s.click("Close tab…")
			s.click("Close tab")
		}
		s.until("the close", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.writes) > 0 })
		f.mu.Lock()
		for _, w := range f.writes {
			if !strings.HasPrefix(w, "pc ") {
				t.Errorf("%s closed on another computer: %s", what, w)
			}
		}
		f.writes = nil
		f.mu.Unlock()
	}
}

// One computer with one workspace has the filter and its menu items too.
func TestHdsOneWorkspaceHasFilter(t *testing.T) {
	for _, style := range []string{hdsWsFilter, hdsWsChips, hdsWsCards, hdsWsDeck, hdsWsDropdown} {
		s, _ := newAllWsWin(t, style, false)
		s.a.hdsShowHost("studio")
		s.until("studio alone", func() bool { return slices.Equal(allWsListed(s), []string{"Port the relay"}) })
		artThumbShot(t, s.tt, "one-ws-"+style)
		if style != hdsWsFilter && !allWsBar(s) {
			t.Errorf("%s: no filter: %q", style, s.tt.Texts())
		}
		hdsTestGroupMenu(t, s.tt, s.settle)
		if style == hdsWsFilter && !s.tt.HasText("All workspaces") {
			t.Errorf("no workspaces in the menu: %q", s.tt.Texts())
		}
		artThumbShot(t, s.tt, "one-ws-"+style+"-menu")
		if !s.tt.HasText("Workspace style") || !s.tt.HasText("Sort workspaces") {
			t.Errorf("%s: no menu items: %q", style, s.tt.Texts())
		}
	}
}
