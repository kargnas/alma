package app

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// syncFake is the Almas of three computers behind one address: this one's at
// the root, mbp3's and PC's under their tunnels. A fourth never answers.
type syncFake struct {
	mu     sync.Mutex
	hold   chan struct{} // gather/suggest waits for it
	fail   string        // the computer whose gather fails
	judged bool
	asked  []map[string]any
	made   map[string][]map[string]any
}

type syncFakePane struct{ core, id, title, folder string }

var syncFakePanes = []syncFakePane{
	{"M4", "t1h", "알마 한국어 UI 계급명 영어 복원 PR", "/me/alma-fork"},
	{"M4", "t1k", "PR #260 main 싱크 규칙 변경", "/me/alma-fork"},
	{"M4", "t1m", "PR 163 머지 확인", "/me/projects"},
	{"M4", "t1g", "고양이 3D 바디 Mac 재구성", "/me/cats-render"},
	{"M4", "t1r", "claude in home", "/me"},
	{"M3", "t1n", "페닌슐라 호텔 정면 빨간 등 적용", "/p/hk-citywalk"},
	{"M3", "t1p", "미니맵 북고정 및 전체화면 지도", "/p/hk-citywalk"},
	{"M3", "t1s", "트램 정류장 안내 방송을 광둥어, 영어, 만다린 순서로 재생", "/p/hk-citywalk"},
	{"M3", "t1d", "claude in p", "/p"},
	{"PC", "t6", "센트럴 맵 영역 확장", `C:\hk-citywalk`},
	{"PC", "t7", "Scottish Fold cats render", `C:\cats-render`},
	{"PC", "t9", "현재 대비 2배 실사화 그래픽", `C:\hk-citywalk`},
}

func (s *syncFake) snapshot(core string) map[string]any {
	peer := map[string]string{"M4": "mbp-m4", "M3": "mbp-m3", "PC": "pc"}
	var spaces, tabs, panes []any
	for _, p := range syncFakePanes {
		if core == "PC" && p.core != "PC" {
			continue // the PC's core knows no other
		}
		at := ""
		if p.core != core {
			at = peer[p.core] + "/"
		}
		ws := map[string]any{"workspace_id": "w-" + at + p.id, "label": "w", "tab_count": 1}
		if at != "" {
			ws["machine"] = peer[p.core]
		}
		spaces = append(spaces, ws)
		tabs = append(tabs, map[string]any{"tab_id": "t-" + at + p.id, "workspace_id": ws["workspace_id"], "number": 1, "label": ""})
		panes = append(panes, map[string]any{"pane_id": "hc:" + at + p.id, "terminal_id": at + p.id, "machine_id": p.core, "tab_id": "t-" + at + p.id,
			"workspace_id": ws["workspace_id"], "cwd": p.folder, "agent": "claude", "agent_status": "working", "terminal_title_stripped": p.title})
	}
	return map[string]any{"version": "1", "workspaces": spaces, "tabs": tabs, "panes": panes}
}

func (s *syncFake) boards(core string) []map[string]any {
	card := func(id, title, pane string) map[string]any {
		return map[string]any{"id": id, "title": title, "column": "doing", "chat": map[string]any{"paneId": pane}}
	}
	switch core {
	case "M3":
		return []map[string]any{
			{"id": "b_hk", "name": "HK Citywalk", "cwd": "/p/hk-citywalk", "cards": []any{card("c1", "옛 카드", "hc:gone")}},
			{"id": "b_alma", "name": "Alma Features", "cwd": "/me/alma-fork", "cards": []any{}},
		}
	case "PC":
		return []map[string]any{{"id": "b_gfx", "name": "HK graphics", "cwd": `C:\hk-citywalk`, "cards": []any{
			card("c1", "센트럴 맵 영역 확장", "hc:t6"), card("c2", "현재 대비 2배 실사화 그래픽", "hc:t9")}}}
	}
	return []map[string]any{}
}

func (s *syncFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	core, p := "M4", r.URL.Path
	for id, name := range map[string]string{"mbp3": "M3", "pc": "PC", "off": ""} {
		for _, pre := range []string{"/remote/" + id, "/api/herdr-remote/t/" + id} {
			if rest, ok := strings.CutPrefix(p, pre); ok {
				core, p = name, rest
			}
		}
	}
	if core == "" {
		http.Error(w, "no tunnel", http.StatusBadGateway)
		return
	}
	js := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case p == "/ws/herdr":
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for _, m := range []any{map[string]any{"type": "herdr", "online": true}, map[string]any{"type": "snapshot", "snapshot": s.snapshot(core)}} {
			b, _ := json.Marshal(m)
			_ = c.Write(r.Context(), websocket.MessageText, b)
		}
		_, _, _ = c.Read(r.Context())
	case p == "/api/herdr/info":
		js(map[string]any{"online": true})
	case p == "/api/boards":
		js(map[string]any{"boards": s.boards(core), "suggest": core != "PC"})
	case p == "/api/boards/gather/suggest":
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		s.mu.Lock()
		s.asked = append(s.asked, in)
		hold := s.hold
		s.mu.Unlock()
		if hold != nil {
			<-hold
		}
		js(map[string]any{"chats": s.suggested(in), "judged": s.judged})
	case p == "/api/boards/gather":
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fail == core {
			http.Error(w, `{"error":"disk full"}`, http.StatusInternalServerError)
			return
		}
		s.made[core] = append(s.made[core], in)
		js(map[string]any{"added": len(in["picks"].([]any)), "cards": []string{}})
	case strings.HasPrefix(p, "/api/boards/"):
		for _, b := range s.boards(core) {
			if b["id"] == strings.TrimPrefix(p, "/api/boards/") {
				js(map[string]any{"board": b, "cards": b["cards"]})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		js(map[string]any{})
	}
}

// suggested answers as the server would: t1m is a guess, t1d and t1r are empty.
func (s *syncFake) suggested(in map[string]any) (out []map[string]any) {
	for _, id := range in["chats"].([]any) {
		_, t, _ := strings.Cut(id.(string), ":")
		t = t[strings.LastIndex(t, "/")+1:]
		p := syncFakePanes[slices.IndexFunc(syncFakePanes, func(p syncFakePane) bool { return p.id == t })]
		a := map[string]any{"paneId": id, "title": p.title, "sure": true}
		switch {
		case t == "t1d" || t == "t1r":
			a["skip"], a["empty"] = true, true
		case strings.Contains(p.folder, "hk-citywalk"):
			a["board"] = "mbp3 b_hk"
		case !s.judged && !strings.Contains(p.folder, "alma-fork"):
			a["sure"] = false
		case strings.Contains(p.folder, "cats-render"):
			a["newBoard"] = "고양이 렌더"
		default:
			a["board"], a["sure"] = "mbp3 b_alma", t != "t1m"
		}
		if b, ok := a["board"].(string); ok && len(in["boards"].([]any)) == 1 { // asked on mbp3 itself
			a["board"] = strings.TrimPrefix(b, "mbp3 ")
		}
		out = append(out, a)
	}
	return out
}

type syncWin struct {
	t  *testing.T
	a  *App
	tt *ui.Tester
	ch chan func()
}

func newSyncWin(t *testing.T, f *syncFake, w, h int, dark bool) *syncWin {
	t.Helper()
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "ui-prefs.json"))
	f.made = map[string][]map[string]any{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	base := bdRemoteBase
	bdRemoteBase = func(host string) string { return srv.URL + "/remote/" + host }
	t.Cleanup(func() { bdRemoteBase = base })
	theme.RegisterFonts()
	s := &syncWin{t: t, a: New(), ch: make(chan func(), 256)}
	t.Cleanup(s.a.cancel)
	s.a.post = func(fn func()) {
		select {
		case s.ch <- fn:
		case <-s.a.ctx.Done():
		}
	}
	s.a.hds.reg = herdr.NewRegistry(srv.URL, rcFakeRemote{[]herdr.RemoteHost{{ID: "mbp3", Label: "mbp3"}, {ID: "pc", Label: "PC"}, {ID: "off", Label: "studio"}}}, hdsPrefs{})
	t.Cleanup(s.a.hds.reg.Close)
	s.a.hds.watched = map[string]bool{}
	s.a.hds.reg.Refresh()
	s.a.hds.reg.Select("mbp3")
	s.a.bdUse("mbp3")
	s.tt = ui.NewTester(func(c *ui.Context) {
		p := s.a.palette(c)
		ui.Column(c).Fill().Background(p.Background).Children(func() { s.a.bdPage(c, p) })
	}, w, h)
	s.tt.SetDark(dark)
	s.tt.SetLocale(i18n.Language())
	return s
}

func (s *syncWin) until(what string, cond func() bool) {
	s.t.Helper()
	for end := time.Now().Add(8 * time.Second); !cond(); {
		select {
		case fn := <-s.ch:
			fn()
			s.tt.Frame()
		case <-time.After(5 * time.Millisecond):
			s.tt.Advance(16 * time.Millisecond)
		}
		if time.Now().After(end) {
			s.t.Fatalf("timed out waiting for %s: %q", what, s.tt.Texts())
		}
	}
	for range 30 {
		s.tt.Advance(16 * time.Millisecond)
	}
}

func (s *syncWin) click(what string) {
	s.t.Helper()
	if err := s.tt.Click(what); err != nil {
		s.t.Fatalf("%v: %q", err, s.tt.Texts())
	}
	for range 20 {
		s.tt.Advance(16 * time.Millisecond)
	}
}

func (s *syncWin) shot(name string) {
	if dir := os.Getenv("ALMA_SYNC_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			s.t.Fatal(err)
		}
		defer f.Close()
		_ = png.Encode(f, s.tt.Image())
	}
}

func (s *syncWin) open() {
	s.t.Helper()
	s.until("the board", func() bool { return s.tt.HasText("옛 카드") })
	s.click(i18n.T("board.gather", ""))
}

func (s *syncWin) ready() {
	s.t.Helper()
	s.until("the suggestions", func() bool { return s.a.bd.sync.step == bdSyncReady })
}

func syncPickedPanes(body map[string]any) map[string]string {
	out := map[string]string{}
	for _, v := range body["picks"].([]any) {
		m := v.(map[string]any)
		to, _ := m["board"].(string)
		if name, _ := m["newBoard"].(string); name != "" {
			to = "new " + name
		}
		out[m["paneId"].(string)] = to
	}
	return out
}

// The window: it says which computers were checked, shows each chat in the
// bucket suggested for it, lets one be moved by clicks and by a drag, and
// only then makes the cards, once, on the boards' own computer.
func TestSyncWindow(t *testing.T) {
	i18n.SetLanguage("ko")
	defer i18n.SetLanguage("en")
	bdSyncLookFor = 2 * time.Second
	defer func() { bdSyncLookFor = 12 * time.Second }()
	f := &syncFake{judged: true, hold: make(chan struct{})}
	s := newSyncWin(t, f, 1180, 820, false)
	s.open()
	s.until("mbp3 checked", func() bool { return s.tt.HasText("mbp3 검사함, 보드 2개") })
	s.shot("mac-1-checking")
	s.until("the sorting", func() bool { return s.a.bd.sync.step == bdSyncSorting })
	s.shot("mac-2-sorting")
	close(f.hold)
	s.ready()
	s.shot("mac-3-ready")
	for _, want := range []string{"studio 연결 안 됨, 검사하지 못함", "PC 검사함, Alma가 오래되어 카드를 넣을 수 없음", "새 보드 ‘고양이 렌더’", "이미 카드가 있음", "PC의 ‘HK graphics’ 보드", "확실하지 않음", "빈 채팅", "카드 8장 만들기"} {
		if !strings.Contains(strings.Join(s.tt.Texts(), "\n"), want) {
			t.Errorf("no %q in %q", want, s.tt.Texts())
		}
	}
	if len(f.asked) != 1 {
		t.Fatalf("asked %d times, want each chat once of one computer: %v", len(f.asked), f.asked)
	}

	// A click picks a chat up, a click on a bucket puts it there.
	s.click("PR 163 머지 확인")
	if !s.tt.HasText("새 보드 ‘projects’") || !s.tt.HasText("옮길 칸을 누르세요") {
		t.Errorf("nothing to move it to: %q", s.tt.Texts())
	}
	s.shot("mac-4-moving")
	s.click("넣지 않음")
	if !s.tt.HasText("카드 7장 만들기") || s.tt.HasText("새 보드 ‘projects’") {
		t.Errorf("not left out: %q", s.tt.Texts())
	}
	// A drag does both.
	from, _ := s.tt.Find("PR 163 머지 확인")
	to, _ := s.tt.Find("HK Citywalk")
	for _, r := range s.tt.FindAll("HK Citywalk") {
		if r.Y > to.Y {
			to = r // the bucket's, not the page's
		}
	}
	s.tt.Press(from.X+10, from.Y+5)
	for i := range 11 {
		k := float32(i) / 10
		s.tt.Move(from.X+10+(to.X-from.X)*k, from.Y+5+(to.Y-from.Y)*k)
		s.tt.Advance(16 * time.Millisecond)
	}
	s.shot("mac-5-dragging")
	s.tt.Release(to.X+10, to.Y+5)
	s.tt.Advance(200 * time.Millisecond)
	if !s.tt.HasText("카드 8장 만들기") {
		t.Errorf("the drag moved nothing: %q", s.tt.Texts())
	}

	if len(f.made) != 0 {
		t.Fatalf("made before it was asked to: %v", f.made)
	}
	s.click("카드 8장 만들기")
	s.until("the window to close", func() bool { return !s.a.bd.sync.open })
	if len(f.made) != 1 || len(f.made["M3"]) != 1 {
		t.Fatalf("made %v", f.made)
	}
	body := f.made["M3"][0]
	want := map[string]string{"hc:t1n": "b_hk", "hc:t1p": "b_hk", "hc:t1s": "b_hk", "hc:mbp-m4/t1m": "b_hk", "hc:mbp-m4/t1h": "b_alma", "hc:mbp-m4/t1k": "b_alma",
		"hc:mbp-m4/t1g": "new 고양이 렌더", "hc:pc/t7": "new 고양이 렌더"}
	if got := syncPickedPanes(body); body["board"] != "b_hk" || !reflect.DeepEqual(got, want) {
		t.Errorf("mbp3 was told %v on %v", got, body["board"])
	}
}

// Cancel makes nothing, and a computer that fails keeps its chats in the
// window. With no answer from the tool model the rest is the person's.
func TestSyncWindowUnjudged(t *testing.T) {
	i18n.SetLanguage("ko")
	defer i18n.SetLanguage("en")
	bdSyncLookFor = 2 * time.Second
	defer func() { bdSyncLookFor = 12 * time.Second }()
	f := &syncFake{fail: "M3"}
	s := newSyncWin(t, f, 620, 760, true)
	s.open()
	s.ready()
	s.shot("mac-6-unjudged-dark-narrow")
	if !s.tt.HasText("보드 선택 필요") || !s.tt.HasText("카드 5장 만들기") {
		t.Errorf("%q", s.tt.Texts())
	}
	s.click("카드 5장 만들기")
	s.until("the failure", func() bool { return s.a.bd.sync.step == bdSyncReady })
	if !s.a.bd.sync.open || !s.tt.HasText("카드 5장 만들기") {
		t.Errorf("the chats are gone though no card was made: %q", s.tt.Texts())
	}
	s.click("취소")
	s.until("the window to close", func() bool { return !s.a.bd.sync.open })
	if len(f.made) != 0 {
		t.Errorf("made %v", f.made)
	}
}
