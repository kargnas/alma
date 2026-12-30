package board

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/router"
)

func (r *rig) pick(board string, picks ...*jsonx.Object) *jsonx.Object {
	r.t.Helper()
	list := make([]any, len(picks))
	for i, p := range picks {
		list[i] = p
	}
	res, err := r.svc.GatherPicked(in("board", board, "picks", list), From{})
	if err != nil {
		r.t.Fatal(err)
	}
	r.svc.Wait()
	return res
}

// suggested is where each chat would go: its board's name, "new:<name>",
// "skip", "empty" or "?"; with ~ where it isn't sure.
func (r *rig) suggested(kv ...any) (map[string]string, *jsonx.Object) {
	r.t.Helper()
	res, err := r.svc.SuggestGather(context.Background(), in(kv...))
	if err != nil {
		r.t.Fatal(err)
	}
	names := map[string]string{}
	for _, b := range r.svc.List() {
		o := b.(*jsonx.Object)
		names[str(o, "id")] = str(o, "name")
	}
	out := map[string]string{}
	for _, x := range res.Val("chats").([]any) {
		c := x.(*jsonx.Object)
		to := "?"
		switch {
		case c.Val("empty") == true:
			to = "empty"
		case c.Val("skip") == true:
			to = "skip"
		case str(c, "newBoard") != "":
			to = "new:" + str(c, "newBoard")
		case names[str(c, "board")] != "":
			to = names[str(c, "board")]
		case str(c, "board") != "":
			to = str(c, "board")
		}
		if c.Val("sure") != true && to != "?" {
			to = "~" + to
		}
		out[str(c, "paneId")] = to
	}
	return out, res
}

func wantMap(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %q, want %q", k, got[k], w)
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %q, want it left out", k, g)
		}
	}
}

const cityMap = "/Volumes/Work/city-map"

// someDay is two boards and the chats of three computers, as they were on
// the day every one of them went on the board the sync was pressed on.
func someDay(t *testing.T, sort func(ctx context.Context, prompt string) (string, error)) (r *rig, city, alma string) {
	r = newRig(t, Options{SortChats: sort})
	r.open(
		Workspace{ID: "s1", Label: "city-map", Folder: cityMap},
		Workspace{ID: "s2", Label: "notes-app", Folder: "/Users/me/notes-app", Machine: "air"},
		Workspace{ID: "s3", Label: "sprites", Folder: "/Users/me/projects/sprites", Machine: "air"},
		Workspace{ID: "s4", Label: `C:\src\city-map`, Folder: `C:\src\city-map`, Machine: "pc"},
	)
	alma = r.board("name", "Notes App", "workspace", "notes-app")
	city = r.board("name", "City Map", "workspace", "city-map")
	filler := GatherPrompt(nil, &Board{ID: "b_pc", Name: "Map graphics"})
	r.herdr.asked = map[string][]string{
		"hc:t1n": {"Lights on the town hall"}, "hc:t1p": {"A minimap"}, "hc:t1d": {}, "hc:t1w": {},
		"hc:air/t1h": {"English labels"}, "hc:air/t1g": {"Draw the sprites"}, "hc:air/t1j": {filler},
	}
	for _, p := range []*Pane{
		{PaneID: "hc:t1n", WorkspaceID: "s1", Cwd: cityMap, AgentStatus: "working"},
		{PaneID: "hc:t1p", WorkspaceID: "s1", Cwd: cityMap, AgentStatus: "working"},
		{PaneID: "hc:t1d", WorkspaceID: "s1", Cwd: cityMap, AgentStatus: "idle"},
		{PaneID: "hc:t1w", WorkspaceID: "s1", Cwd: cityMap, AgentStatus: "working"}, // just asked
		{PaneID: "hc:air/t1h", WorkspaceID: "s2", Cwd: "/Users/me/notes-app", AgentStatus: "idle", Computer: "air"},
		{PaneID: "hc:air/t1j", WorkspaceID: "s2", Cwd: "/Users/me/notes-app", AgentStatus: "idle", Computer: "air"},
		{PaneID: "hc:air/t1g", WorkspaceID: "s3", Cwd: "/Users/me/projects/sprites", AgentStatus: "working", Computer: "air"},
		{PaneID: "hc:pc/t6", WorkspaceID: "s4", Cwd: `C:\src\city-map`, AgentStatus: "working", Computer: "pc", TerminalTitleStripped: "A larger old town"},
		{PaneID: "hc:pc/t7", WorkspaceID: "s4", Cwd: `C:\src\sprites`, AgentStatus: "working", Computer: "pc", TerminalTitleStripped: "Idle frames"},
	} {
		p.Agent = "claude"
		r.herdr.push(p)
	}
	return r, city, alma
}

// answer is the tool model's: where each chat goes, by a word of its lines.
func answer(prompt string, to map[string]string) string {
	_, chats, _ := strings.Cut(prompt, "# Chats\n")
	var out []string
	for _, block := range strings.Split(chats, "\n") {
		n, rest, ok := strings.Cut(block, ". title: ")
		if !ok {
			continue
		}
		for word, dest := range to {
			if strings.Contains(rest, word) {
				out = append(out, `{"chat":`+n+`,`+dest+`}`)
			}
		}
	}
	return "```json\n{\"chats\":[" + strings.Join(out, ",") + "]}\n```"
}

// The folders settle most of it, whatever workspace a chat's tab is in; the
// tool model is asked about the rest only.
func TestSuggest(t *testing.T) {
	var prompt string
	r, _, _ := someDay(t, func(_ context.Context, p string) (string, error) {
		prompt = p
		return answer(p, map[string]string{
			"Draw the sprites":  `"to":"new","name":"Sprite art","sure":true`,
			"Idle frames":       `"to":"new","name":"Sprite art","sure":true`,
			"A larger old town": `"to":"B2","sure":false`,
		}), nil
	})
	got, res := r.suggested()
	eq(t, res.Val("judged"), any(true))
	wantMap(t, got, map[string]string{
		"hc:t1n": "City Map", "hc:t1p": "City Map", "hc:t1w": "City Map", "hc:t1d": "empty",
		"hc:air/t1h": "Notes App", "hc:air/t1g": "new:Sprite art",
		"hc:pc/t6": "~City Map", "hc:pc/t7": "new:Sprite art",
	})
	if strings.Contains(prompt, "town hall") || strings.Contains(prompt, "workspace") {
		t.Errorf("asked about a chat its folder settles, or told the workspace:\n%s", prompt)
	}
	if len(r.cards(str(r.svc.List()[0].(*jsonx.Object), "id"))) != 0 || len(r.herdr.starts()) != 0 {
		t.Error("a suggestion made something")
	}
}

// With no tool model, one that fails, or one that is late, only what the
// folders make sure is suggested; the rest is the person's to say.
func TestSuggestWithoutTheToolModel(t *testing.T) {
	want := map[string]string{
		"hc:t1n": "City Map", "hc:t1p": "City Map", "hc:t1w": "City Map", "hc:t1d": "empty",
		"hc:air/t1h": "Notes App", "hc:air/t1g": "?", "hc:pc/t6": "?", "hc:pc/t7": "?",
	}
	for name, sort := range map[string]func(context.Context, string) (string, error){
		"none":     nil,
		"empty":    func(context.Context, string) (string, error) { return "", nil },
		"fails":    func(context.Context, string) (string, error) { return "", errors.New("503") },
		"no JSON":  func(context.Context, string) (string, error) { return "I would say {the first}", nil },
		"no chats": func(context.Context, string) (string, error) { return `{"chats":[]}`, nil },
	} {
		t.Run(name, func(t *testing.T) {
			r, _, _ := someDay(t, sort)
			got, res := r.suggested()
			eq(t, res.Val("judged"), any(false))
			wantMap(t, got, want)
		})
	}
}

// The tool model against the folder: the folder's board stays, unsure. One
// it can't place, or puts on no board there is, is left to the person.
func TestSuggestTakesTheAnswer(t *testing.T) {
	r, _, _ := someDay(t, func(_ context.Context, p string) (string, error) {
		return answer(p, map[string]string{
			"Unread":           `"to":"B1","sure":true`,
			"Cards of a board": `"to":"none","sure":true`,
			"Draw the sprites": `"to":"B9","sure":true`,
			"Idle frames":      `"to":"new","name":"city map","sure":true`,
		}), nil
	})
	r.herdr.push(&Pane{PaneID: "hc:t2", WorkspaceID: "s1", Cwd: cityMap, Agent: "claude", TurnTitle: "Unread"})
	r.herdr.push(&Pane{PaneID: "hc:t3", WorkspaceID: "s1", Cwd: cityMap, Agent: "claude", TurnTitle: "Cards of a board"})
	got, _ := r.suggested("chats", []string{"hc:t2", "hc:t3", "hc:air/t1g", "hc:pc/t7", "hc:gone"})
	wantMap(t, got, map[string]string{"hc:t2": "~City Map", "hc:t3": "skip", "hc:air/t1g": "?", "hc:pc/t7": "City Map"})
}

// Boards of other computers can be where a chat goes: by its folder, and by
// the tool model.
func TestSuggestOtherComputersBoards(t *testing.T) {
	var prompt string
	r, _, _ := someDay(t, func(_ context.Context, p string) (string, error) {
		prompt = p
		return answer(p, map[string]string{"Idle frames": `"to":"B3","sure":true`}), nil
	})
	sprites := in("id", "air/b_sprites", "name", "Sprites", "folder", "/Users/me/projects/sprites", "cards", []string{"Walk cycle"})
	got, _ := r.suggested("chats", []string{"hc:air/t1g", "hc:pc/t7"}, "boards", []any{sprites})
	wantMap(t, got, map[string]string{"hc:air/t1g": "air/b_sprites", "hc:pc/t7": "air/b_sprites"})
	if !strings.Contains(prompt, "B3: \"Sprites\"\n  folder: /Users/me/projects/sprites\n  card: Walk cycle") {
		t.Error(prompt)
	}
	if _, err := r.svc.SuggestGather(context.Background(), in("boards", []any{in("id", "x")})); err == nil {
		t.Error("took a board without a name")
	}
}

// Two boards on one folder: the folder doesn't say which.
func TestSuggestTwoBoardsOfAFolder(t *testing.T) {
	r, _, _ := someDay(t, nil)
	r.board("name", "Map graphics", "workspace", "", "cwd", cityMap)
	got, _ := r.suggested("chats", []string{"hc:t1n"})
	wantMap(t, got, map[string]string{"hc:t1n": "?"})
}

// A chat whose idle agent its own computer put to sleep is a shell here: its
// pick says whose chat it is, and there is nobody to read for a better title.
func TestGatherPickedAsleep(t *testing.T) {
	r, city, alma := someDay(t, nil)
	r.herdr.mu.Lock()
	for _, p := range r.herdr.panes {
		if p.PaneID == "hc:air/t1h" || p.PaneID == "hc:t1d" {
			p.Agent = ""
		}
	}
	r.herdr.mu.Unlock()
	eq(t, r.pick("", in("paneId", "hc:air/t1h", "board", alma)).Val("added"), any(0))
	eq(t, r.pick("", in("paneId", "hc:t1d", "board", city, "agent", "claude")).Val("added"), any(0)) // a shell of this computer is one
	asleep := in("paneId", "hc:air/t1h", "board", alma, "agent", "claude", "title", "English labels")
	res := r.pick("", asleep)
	eq(t, res.Val("added"), any(1))
	eq(t, len(res.Val("cards").([]any)), 0)
	eq(t, len(r.herdr.starts()), 0)
	card := r.cards(alma)[0]
	eq(t, str(card, "column")+" "+str(card, "title"), "review English labels")
	eq(t, str(card.Val("chat").(*jsonx.Object), "agent"), "claude")
	eq(t, r.pick("", asleep).Val("added"), any(0))
}

// What the person picked becomes cards on each board, with one chat sent to
// word them all; a new board is made once, in its chat's own folder.
func TestGatherPicked(t *testing.T) {
	r, city, alma := someDay(t, nil)
	picks := []*jsonx.Object{
		in("paneId", "hc:t1n", "board", city, "title", "Lights on the town hall"),
		in("paneId", "hc:air/t1h", "board", alma),
		in("paneId", "hc:pc/t7", "newBoard", "Sprite art"),
		in("paneId", "hc:air/t1g", "newBoard", "sprite art"),
		in("paneId", "hc:closed", "board", city),
		in("paneId", "hc:closed", "newBoard", "Nobody's"),
	}
	res := r.pick(city, picks...)
	eq(t, res.Val("added"), any(4))
	eq(t, len(res.Val("cards").([]any)), 4)
	eq(t, len(r.herdr.starts()), 1)
	eqList(t, titlesIn(r.cards(city), "doing"), "Lights on the town hall")
	eqList(t, titlesIn(r.cards(alma), "review"), "claude in s2")
	boards := r.svc.List()
	eq(t, len(boards), 3)
	sprites := boards[2].(*jsonx.Object)
	eq(t, str(sprites, "name"), "Sprite art")
	eq(t, len(r.cards(str(sprites, "id"))), 2)
	eq(t, str(sprites, "workspace")+" "+str(sprites, "workspaceFolder"), "sprites /Users/me/projects/sprites")

	// The chat that words them runs beside this Alma, and is no board's card.
	sent := r.herdr.last()
	eq(t, str(sent, "workspace"), "s1")
	if !IsFiller(str(sent, "text")) || !strings.HasPrefix(str(sent, "text"), `Fill in the boards "City Map" (`+city+`), "Notes App" (`+alma+`), "Sprite art" (`) {
		t.Error(str(sent, "text"))
	}
	for _, id := range []string{city, alma, str(sprites, "id")} {
		g, _ := r.svc.Get(id)
		eq(t, str(g.Val("board").(*jsonx.Object).Val("gather").(*jsonx.Object), "paneId"), str(res, "paneId"))
	}

	// The same again: nothing twice, and no second chat while it works.
	res = r.pick(city, picks...)
	eq(t, res.Val("added"), any(0))
	eq(t, len(r.svc.List()), 3)
	eq(t, len(r.herdr.starts()), 1)
	got, _ := r.suggested()
	if slices.ContainsFunc([]string{"hc:t1n", "hc:air/t1h", "hc:pc/t7", "hc:air/t1g", str(res, "paneId")}, func(id string) bool { return got[id] != "" }) {
		t.Errorf("a chat on a card is suggested again: %v", got)
	}
}

// A pick for a board that is gone changes nothing at all.
func TestGatherPickedAllOrNothing(t *testing.T) {
	r, city, _ := someDay(t, nil)
	for _, bad := range [][]any{
		{in("paneId", "hc:t1n", "board", city), in("paneId", "hc:t1p", "board", "b_gone")},
		{in("paneId", "hc:t1n", "newBoard", "New"), in("board", city)},
	} {
		if _, err := r.svc.GatherPicked(in("board", city, "picks", bad), From{}); err == nil {
			t.Error("no error")
		}
	}
	eq(t, len(r.cards(city)), 0)
	eq(t, len(r.svc.List()), 2)
}

func TestIsFiller(t *testing.T) {
	a, b := &Board{ID: "b_1", Name: "One"}, &Board{ID: "b_2", Name: "Two"}
	for _, text := range []string{GatherPrompt(nil, a), GatherPrompt(nil, a, b), "❯ " + GatherPrompt(nil, a)} {
		if !IsFiller(text) {
			t.Errorf("not known again: %.80s", text)
		}
	}
	for _, text := range []string{"", "Fill in the board with my notes", fmt.Sprintf("Look at board %s", a.ID)} {
		if IsFiller(text) {
			t.Errorf("taken for one: %s", text)
		}
	}
}

// Over HTTP: an app asks a computer it knows can suggest, and the paths are
// not taken for a board called "gather".
func TestSuggestRoutes(t *testing.T) {
	r, city, _ := someDay(t, nil)
	reg := router.New("")
	r.svc.Register(reg, "")
	call := func(method, path, body string) (int, *jsonx.Object) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if err := reg.Lookup(req).Handler(w, req, []byte(body), false); err != nil {
			t.Fatal(err)
		}
		v, _ := jsonx.Parse(w.Body.Bytes())
		o, _ := jsonx.AsObject(v)
		return w.Code, o
	}
	_, list := call("GET", "/api/boards", "")
	eq(t, list.Val("suggest"), any(true))
	code, res := call("POST", "/api/boards/gather/suggest", `{"chats":["hc:t1n"]}`)
	eq(t, code, 200)
	eq(t, len(res.Val("chats").([]any)), 1)
	code, res = call("POST", "/api/boards/gather", `{"picks":[{"paneId":"hc:t1n","board":"`+city+`"}]}`)
	r.svc.Wait()
	eq(t, code, 200)
	eq(t, res.Val("added"), any(1.0))
	code, _ = call("POST", "/api/boards/gather", `{}`)
	eq(t, code, 400)
}

// A run's card holds the chats of all its tracks, also once it has stopped.
func TestSuggestLeavesOutAutopilotTracks(t *testing.T) {
	dir := initTestGitRepo(t)
	r := newRig(t, Options{File: filepath.Join(t.TempDir(), "boards.json")})
	b := r.board("name", "Perf", "cwd", dir, "parallel", 0)
	added, err := r.svc.AddCard(context.Background(), b, in("title", "Faster",
		"verify", in("command", "true"),
		"autopilot", in("enabled", true, "tracks", []any{in("id", "t1"), in("id", "t2")})), From{})
	if err != nil {
		t.Fatal(err)
	}
	card := str(added.Val("card").(*jsonx.Object), "id")
	if _, err := r.svc.StartCardRun(card, in()); err != nil {
		t.Fatal(err)
	}
	r.svc.Wait()
	if n := len(r.herdr.Panes()); n != 2 {
		t.Fatalf("%d chats for two tracks", n)
	}
	r.herdr.push(&Pane{PaneID: "hc:t1n", Cwd: dir, Agent: "claude", AgentStatus: "working"})
	got, _ := r.suggested()
	wantMap(t, got, map[string]string{"hc:t1n": "Perf"})
	if _, err := r.svc.StopCardRun(card, in()); err != nil {
		t.Fatal(err)
	}
	got, _ = r.suggested()
	wantMap(t, got, map[string]string{"hc:t1n": "Perf"})
}
