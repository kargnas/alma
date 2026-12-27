package app

import (
	"reflect"
	"testing"
)

// syncDay is three computers as the app saw them the day a sync was added:
// mbp3 and mbp4 list each other's chats and the PC's, the PC only its own.
// The PC's Alma is a release without suggestions, with a board of its own.
func syncDay() []syncComputer {
	pane := func(peer, machine, id, title, folder string) syncPane {
		p := syncPane{id: "hc:" + id, machine: machine, terminal: machine + "/" + id, peer: peer, title: title, folder: folder}
		if peer != "" {
			p.id = "hc:" + peer + "/" + id
		}
		return p
	}
	m3 := func(peer string) []syncPane {
		return []syncPane{pane(peer, "M3", "t1n", "Red lanterns", "/p/hk-citywalk"), pane(peer, "M3", "t1q", "Fill in the board", "/p/hk-citywalk")}
	}
	m4 := func(peer string) []syncPane {
		return []syncPane{pane(peer, "M4", "t1h", "English ranks", "/me/alma-fork"), pane(peer, "M4", "t1g", "Cat body", "/me/cats-render")}
	}
	pc := func(peer string) []syncPane {
		return []syncPane{pane(peer, "PC", "t6", "A larger Central", `C:\hk-citywalk`), pane(peer, "PC", "t7", "Scottish Fold", `C:\cats-render`)}
	}
	return []syncComputer{
		{id: "m3", name: "mbp3", checked: true, suggest: true, panes: append(append(m3(""), m4("mbp-m4")...), pc("pc")...), boards: []syncBoard{
			{id: "b_alma", name: "Alma Features", folder: "/me/alma-fork"},
			{id: "b_hk", name: "HK Citywalk", folder: "/p/hk-citywalk", filler: "hc:t1q", cards: []syncCard{{"An old one", "hc:closed"}, {"To do", ""}}},
		}},
		{id: "pc", name: "PC", checked: true, panes: pc(""), boards: []syncBoard{
			{id: "b_gfx", name: "HK graphics", cards: []syncCard{{"Larger Central map", "hc:t6"}}},
		}},
	}
}

// Whichever computer's board it is asked on, the same chats come, and one on
// a card of any computer is told by its board, under any pane id.
func TestSyncPlanIsTheSameEverywhere(t *testing.T) {
	want := []string{"hc:t1n", "hc:mbp-m4/t1h", "hc:mbp-m4/t1g", "hc:pc/t7"}
	for _, first := range []string{"m3", "pc"} {
		held, unchecked, asks := syncPlan(syncDay(), first)
		if !reflect.DeepEqual(held, []syncHeld{{"Larger Central map", "HK graphics", "PC"}}) {
			t.Errorf("from %s: held %v", first, held)
		}
		// mbp4's chats are seen, its boards are not: the app has no link to it.
		if !reflect.DeepEqual(unchecked, []string{"mbp-m4"}) {
			t.Errorf("from %s: unchecked %v", first, unchecked)
		}
		if len(asks) != 1 || asks[0].computer != "m3" || !reflect.DeepEqual(asks[0].body["chats"], want) {
			t.Errorf("from %s: asks %+v", first, asks)
		}
	}
}

// A computer that doesn't answer is named, and what it holds can't be known.
func TestSyncPlanUnchecked(t *testing.T) {
	cs := syncDay()
	cs[1] = syncComputer{id: "pc", name: "PC"}
	held, unchecked, asks := syncPlan(cs, "m3")
	if len(held) != 0 || !reflect.DeepEqual(unchecked, []string{"PC", "mbp-m4"}) {
		t.Errorf("held %v, unchecked %v", held, unchecked)
	}
	if n := len(asks[0].panes); n != 5 {
		t.Errorf("%d chats asked about, want 5", n)
	}
}

// Two computers that can both take chats: each chat is asked about once, by
// the first that lists it, with the other's boards to choose from; its card
// is made by the board's computer, under that computer's pane id.
func TestSyncTwoComputers(t *testing.T) {
	cs := syncDay()
	m3 := cs[0]
	cs = append(cs, syncComputer{id: "m4", name: "mbp4", checked: true, suggest: true, boards: []syncBoard{{id: "b_cats", name: "Cats", folder: "/me/cats-render", cards: []syncCard{{"Fur", ""}}}}})
	for _, p := range m3.panes {
		switch p.peer {
		case "":
			p.id, p.peer = "hc:mbp-m3/"+p.id[3:], "mbp-m3"
		case "mbp-m4":
			p.id, p.peer = "hc:"+p.id[len("hc:mbp-m4/"):], ""
		}
		cs[2].panes = append(cs[2].panes, p)
	}
	_, unchecked, asks := syncPlan(cs, "m4")
	if len(unchecked) != 0 || len(asks) != 1 || asks[0].computer != "m4" {
		t.Fatalf("unchecked %v, asks %+v", unchecked, asks)
	}
	boards := asks[0].body["boards"].([]map[string]any)
	if len(boards) != 2 || boards[1]["id"] != "m3 b_hk" || boards[1]["folder"] != "/p/hk-citywalk" {
		t.Fatalf("boards %v", boards)
	}
	chats := syncChats(cs, asks[0], []syncSuggestion{
		{PaneID: "hc:mbp-m3/t1n", Title: "Red lanterns", Board: "m3 b_hk", Sure: true},
		{PaneID: "hc:t1g", Title: "Cat body", Board: "b_cats", Sure: true},
		{PaneID: "hc:pc/t7", Title: "Scottish Fold", NewBoard: "Folds"},
		{PaneID: "hc:t1h", Title: "English ranks", Skip: true},
	})
	if got := []string{chats[0].computer, chats[1].computer, chats[2].computer}; !reflect.DeepEqual(got, []string{"mbp3", "mbp4", "PC"}) {
		t.Errorf("computers %v", got)
	}
	if n := syncCount(chats); n != 3 {
		t.Errorf("%d cards, want 3", n)
	}
	to, bodies := syncPicks(cs, "m4", "b_cats", chats)
	if !reflect.DeepEqual(to, []string{"m4", "m3"}) {
		t.Fatalf("sent to %v", to)
	}
	if want := (map[string]any{"board": "b_cats", "picks": []map[string]any{
		{"paneId": "hc:t1g", "title": "Cat body", "board": "b_cats"},
		{"paneId": "hc:pc/t7", "title": "Scottish Fold", "newBoard": "Folds"},
	}}); !reflect.DeepEqual(bodies[0], want) {
		t.Errorf("mbp4 gets %v", bodies[0])
	}
	if want := (map[string]any{"picks": []map[string]any{{"paneId": "hc:t1n", "title": "Red lanterns", "board": "b_hk"}}}); !reflect.DeepEqual(bodies[1], want) {
		t.Errorf("mbp3 gets %v", bodies[1])
	}
}

// A chat can only go where its computer lists it, and never on a board of an
// Alma that can't take it.
func TestSyncFits(t *testing.T) {
	cs := syncDay()
	for _, c := range []struct {
		key  string
		dest syncDest
		want bool
	}{
		{"PC/t7", syncDest{computer: "m3", board: "b_hk"}, true},
		{"PC/t7", syncDest{computer: "pc", board: "b_gfx"}, false},
		{"M9/t1", syncDest{computer: "m3", board: "b_hk"}, false},
		{"PC/t7", syncDest{}, false},
	} {
		if got := syncFits(cs, c.key, c.dest); got != c.want {
			t.Errorf("syncFits(%s, %v) = %v", c.key, c.dest, got)
		}
	}
	_, _, asks := syncPlan(cs, "m3")
	chats := syncChats(cs, asks[0], []syncSuggestion{{PaneID: "hc:pc/t7", Title: "Fold", Board: "pc b_gfx", Sure: true}, {PaneID: "hc:gone"}})
	if len(chats) != 1 || chats[0].dest != (syncDest{}) || chats[0].sure {
		t.Errorf("chats %+v", chats)
	}
	if d := syncFresh(cs, "pc", &chats[0]); d != (syncDest{computer: "m3", fresh: "cats-render"}) {
		t.Errorf("its new board: %v", d)
	}
}

// Nothing new: the board it was asked on still has its cards worded again.
func TestSyncPicksNothing(t *testing.T) {
	to, bodies := syncPicks(syncDay(), "m3", "b_hk", nil)
	if len(to) != 1 || bodies[0]["board"] != "b_hk" {
		t.Errorf("%v %v", to, bodies)
	}
	if to, _ := syncPicks(syncDay(), "pc", "b_gfx", nil); len(to) != 0 {
		t.Errorf("a computer that can't take picks was sent some: %v", to)
	}
}
