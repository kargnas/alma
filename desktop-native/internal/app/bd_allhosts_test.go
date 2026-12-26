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

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// bdAllServer is this computer's Alma, and Studio's behind /remote/studio.
type bdAllServer struct {
	mu     sync.Mutex
	boards map[string][]bdBoard // by path prefix
	writes []string
}

func (s *bdAllServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, on := r.URL.Path, ""
	if rest, ok := strings.CutPrefix(path, "/remote/studio"); ok {
		path, on = rest, "studio"
	}
	id, isBoards := strings.CutPrefix(path, "/api/boards")
	if !isBoards {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet {
		s.writes = append(s.writes, r.Method+" "+r.URL.Path)
	}
	w.Header().Set("Content-Type", "application/json")
	js := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	id = strings.TrimPrefix(id, "/")
	switch {
	case id == "" && r.Method == http.MethodPost:
		var in struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		b := bdBoard{ID: "b_new", Name: in.Name}
		s.boards[on] = append(s.boards[on], b)
		js(map[string]any{"board": b})
	case id == "":
		js(map[string]any{"boards": append([]bdBoard{}, s.boards[on]...)})
	case strings.HasPrefix(id, "cards/"):
		js(map[string]any{"card": bdCard{ID: "c1", BoardID: "b_s", Title: "Port the relay", Column: "review"}})
	default:
		i := slices.IndexFunc(s.boards[on], func(b bdBoard) bool { return b.ID == id })
		if i < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		cards := []bdCard{}
		if id == "b_s" {
			cards = append(cards, bdCard{ID: "c1", BoardID: id, Title: "Port the relay", Column: "todo"})
		}
		js(map[string]any{"board": s.boards[on][i], "cards": cards})
	}
}

func (s *bdAllServer) wrote() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.writes, ", ")
}

// Under All computers the boards of every computer are managed from one
// place: only the selected computer's were, so with none on this Mac the
// others' were out of reach.
func TestBdAllComputers(t *testing.T) {
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "ui-prefs.json"))
	fake := &bdAllServer{boards: map[string][]bdBoard{
		"studio": {{ID: "b_s", Name: "Relay work", Counts: bdCounts{NeedsYou: 3}}, {ID: "b_s2", Name: "Site work"}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	old := bdRemoteBase
	bdRemoteBase = func(host string) string { return srv.URL + "/remote/" + host }
	defer func() { bdRemoteBase = old }()

	theme.RegisterFonts()
	ch := make(chan func(), 256)
	a := New()
	defer a.cancel()
	a.post = func(fn func()) {
		select {
		case ch <- fn:
		case <-a.ctx.Done():
		}
	}
	a.hds.reg = herdr.NewRegistry(srv.URL, rcFakeRemote{[]herdr.RemoteHost{{ID: "studio", Label: "Studio"}}}, hdsPrefs{})
	a.hds.watched = map[string]bool{}
	a.hds.reg.Refresh()
	a.hdsSetAllHosts(true)
	tt := ui.NewTester(func(c *ui.Context) {
		p := a.palette(c)
		ui.Row(c).Fill().Background(p.Background).Children(func() {
			ui.Column(c.Key("side")).Width(220).Children(func() { a.bdEntry(c, p, a.hdsSelected()) })
			ui.Column(c.Key("main")).Grow(1).FillHeight().Children(func() {
				if a.cvRoute() == bdRoute {
					a.bdPage(c, p)
				}
			})
		})
	}, 1200, 760)
	until := func(what string, cond func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !cond(); {
			select {
			case fn := <-ch:
				fn()
				tt.Frame()
			case <-time.After(5 * time.Millisecond):
				tt.Advance(16 * time.Millisecond)
			}
			if time.Now().After(end) {
				t.Fatalf("timed out waiting for %s: %q", what, tt.Texts())
			}
		}
		for range 30 {
			tt.Advance(16 * time.Millisecond)
		}
	}
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatalf("%v: %q", err, tt.Texts())
		}
		tt.Frame()
	}
	selected := func() string { return a.hds.reg.State().Selected }
	thisMac := hdsHostName(nil)

	// This Mac is selected and has no board: the entry still counts
	// Studio's cards, and opens Studio's board.
	until("the entry with every computer's count", func() bool { return tt.HasText("3") })
	if selected() != herdr.LocalHostID || !a.bdListed("studio") {
		t.Fatalf("selected %q, Studio listed %v", selected(), a.bdListed("studio"))
	}
	click("Boards")
	until("Studio's board", func() bool { return tt.HasText("Port the relay") })
	if selected() != "studio" || !tt.HasText("Studio") {
		t.Fatalf("selected %q: %q", selected(), tt.Texts())
	}

	// New board under This Mac makes it on this Mac.
	click("Switch board")
	until("the switcher", func() bool { return tt.HasText(thisMac) && tt.HasText("Site work") })
	mac, _ := tt.Find(thisMac)
	site, _ := tt.Find("Site work")
	news := tt.FindAll("New board")
	i := slices.IndexFunc(news, func(r ui.Rect) bool { return r.Y > mac.Y && r.Y < site.Y })
	if i < 0 {
		t.Fatalf("no New board under %s: %v", thisMac, news)
	}
	tt.ClickAt(news[i].X+news[i].W/2, news[i].Y+news[i].H/2)
	until("the dialog on this Mac", func() bool { return a.bdSt().newBoard && tt.HasText("Create board") })
	if selected() != herdr.LocalHostID || !tt.HasText(thisMac) {
		t.Fatalf("New board under %s selected %q", thisMac, selected())
	}
	tt.Type("Mac work")
	tt.Frame()
	click("Create board")
	until("the new board", func() bool { b := a.bdSt().board(); return b != nil && b.Name == "Mac work" })
	if got := fake.wrote(); got != "POST /api/boards" {
		t.Fatalf("writes = %s", got)
	}

	// Back to a board on Studio, whose cards are moved on Studio.
	click("Switch board")
	until("the switcher again", func() bool { return tt.HasText("Relay work") })
	click("Relay work")
	until("Studio's cards", func() bool { return selected() == "studio" && tt.HasText("Port the relay") })
	a.bdMove("c1", "review", 0)
	until("the move", func() bool { return a.bdSt().inflight == 0 })
	if got := fake.wrote(); got != "POST /api/boards, PATCH /remote/studio/api/boards/cards/c1" {
		t.Fatalf("writes = %s", got)
	}

	// One computer picked: its boards only.
	a.hdsSetAllHosts(false)
	click("Switch board")
	until("Studio's switcher", func() bool { return tt.HasText("Site work") })
	if tt.HasText("Mac work") || tt.HasText(thisMac) || a.bdListed(herdr.LocalHostID) {
		t.Fatalf("one computer still lists the others: %q", tt.Texts())
	}
}
