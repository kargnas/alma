package app

import (
	"reflect"
	"slices"
	"testing"
)

// syncDay is three computers as the app saw them the day a sync was added:
// tower and air list each other's chats and the PC's, the PC only its own.
// The PC's Alma is a release without suggestions, with a board of its own.
func syncDay() []syncComputer {
	pane := func(peer, machine, id, title, folder string) syncPane {
		p := syncPane{id: "hc:" + id, machine: machine, terminal: machine + "/" + id, peer: peer, title: title, folder: folder, agent: "claude"}
		if peer != "" {
			p.id = "hc:" + peer + "/" + id
		}
		return p
	}
	m3 := func(peer string) []syncPane {
		return []syncPane{pane(peer, "M3", "t1n", "Town hall lights", "/p/city-map"), pane(peer, "M3", "t1q", "Fill in the board", "/p/city-map")}
	}
	m4 := func(peer string) []syncPane {
		return []syncPane{pane(peer, "M4", "t1h", "English labels", "/me/notes-app"), pane(peer, "M4", "t1g", "Sprite sheet", "/me/sprites")}
	}
	pc := func(peer string) []syncPane {
		return []syncPane{pane(peer, "PC", "t6", "A larger old town", `C:\city-map`), pane(peer, "PC", "t7", "Idle frames", `C:\sprites`)}
	}
	return []syncComputer{
		{id: "m3", name: "tower", checked: true, suggest: true, panes: append(append(m3(""), m4("air-2")...), pc("pc")...), boards: []syncBoard{
			{id: "b_alma", name: "Notes App", folder: "/me/notes-app"},
			{id: "b_city", name: "City Map", folder: "/p/city-map", filler: "hc:t1q", cards: []syncCard{{"An old one", "hc:closed"}, {"To do", ""}}},
		}},
		{id: "pc", name: "PC", checked: true, panes: pc(""), boards: []syncBoard{
			{id: "b_gfx", name: "Map graphics", cards: []syncCard{{"Larger old town map", "hc:t6"}}},
		}},
	}
}

// Whichever computer's board it is asked on, the same chats come, and one on
// a card of any computer is told by its board, under any pane id.
func TestSyncPlanIsTheSameEverywhere(t *testing.T) {
	want := []string{"hc:t1n", "hc:air-2/t1h", "hc:air-2/t1g", "hc:pc/t7"}
	for _, first := range []string{"m3", "pc"} {
		held, unchecked, asks := syncPlan(syncDay(), first)
		if !reflect.DeepEqual(held, []syncHeld{{"Larger old town map", "Map graphics", "PC"}}) {
			t.Errorf("from %s: held %v", first, held)
		}
		// air's chats are seen, its boards are not: the app has no link to it.
		if !reflect.DeepEqual(unchecked, []string{"air-2"}) {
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
	if len(held) != 0 || !reflect.DeepEqual(unchecked, []string{"PC", "air-2"}) {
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
	cs = append(cs, syncComputer{id: "m4", name: "air", checked: true, suggest: true, boards: []syncBoard{{id: "b_sprites", name: "Sprites", folder: "/me/sprites", cards: []syncCard{{"Walk", ""}}}}})
	for _, p := range m3.panes {
		switch p.peer {
		case "":
			p.id, p.peer = "hc:tower-2/"+p.id[3:], "tower-2"
		case "air-2":
			p.id, p.peer = "hc:"+p.id[len("hc:air-2/"):], ""
		}
		cs[2].panes = append(cs[2].panes, p)
	}
	_, unchecked, asks := syncPlan(cs, "m4")
	if len(unchecked) != 0 || len(asks) != 1 || asks[0].computer != "m4" {
		t.Fatalf("unchecked %v, asks %+v", unchecked, asks)
	}
	boards := asks[0].body["boards"].([]map[string]any)
	if len(boards) != 2 || boards[1]["id"] != "m3 b_city" || boards[1]["folder"] != "/p/city-map" {
		t.Fatalf("boards %v", boards)
	}
	chats := syncChats(cs, asks[0], []syncSuggestion{
		{PaneID: "hc:tower-2/t1n", Title: "Town hall lights", Board: "m3 b_city", Sure: true},
		{PaneID: "hc:t1g", Title: "Sprite sheet", Board: "b_sprites", Sure: true},
		{PaneID: "hc:pc/t7", Title: "Idle frames", NewBoard: "Frames"},
		{PaneID: "hc:t1h", Title: "English labels", Skip: true},
	})
	if got := []string{chats[0].computer, chats[1].computer, chats[2].computer}; !reflect.DeepEqual(got, []string{"tower", "air", "PC"}) {
		t.Errorf("computers %v", got)
	}
	if n := syncCount(chats); n != 3 {
		t.Errorf("%d cards, want 3", n)
	}
	to, bodies := syncPicks(cs, "m4", "b_sprites", chats)
	if !reflect.DeepEqual(to, []string{"m4", "m3"}) {
		t.Fatalf("sent to %v", to)
	}
	if want := (map[string]any{"board": "b_sprites", "picks": []map[string]any{
		{"paneId": "hc:t1g", "title": "Sprite sheet", "board": "b_sprites"},
		{"paneId": "hc:pc/t7", "title": "Idle frames", "newBoard": "Frames"},
	}}); !reflect.DeepEqual(bodies[0], want) {
		t.Errorf("air gets %v", bodies[0])
	}
	if want := (map[string]any{"picks": []map[string]any{{"paneId": "hc:t1n", "title": "Town hall lights", "board": "b_city"}}}); !reflect.DeepEqual(bodies[1], want) {
		t.Errorf("tower gets %v", bodies[1])
	}
}

// A chat its own computer put to sleep is a shell from the others: it is
// still the one their cards hold, can go on their boards, and goes there with
// its agent's name. A new board suggested by two computers is one.
func TestSyncAsleep(t *testing.T) {
	cs := syncDay()
	air := syncComputer{id: "m4", name: "air", checked: true, suggest: true}
	for i := range cs[0].panes {
		if p := &cs[0].panes[i]; p.peer == "air-2" {
			p.agent = ""
			own := *p
			own.id, own.peer, own.agent = "hc:"+p.id[len("hc:air-2/"):], "", "claude"
			air.panes = append(air.panes, own)
		}
	}
	cs = append(cs, air)
	_, unchecked, asks := syncPlan(cs, "m3")
	if len(unchecked) != 0 || len(asks) != 2 || !reflect.DeepEqual(asks[1].body["chats"], []string{"hc:t1h", "hc:t1g"}) {
		t.Fatalf("unchecked %v, asks %+v", unchecked, asks)
	}
	chats := append(syncChats(cs, asks[0], []syncSuggestion{{PaneID: "hc:pc/t7", Title: "Idle frames", NewBoard: "Sprite art", Sure: true}}),
		syncChats(cs, asks[1], []syncSuggestion{{PaneID: "hc:t1h", Title: "English labels", Board: "m3 b_alma", Sure: true}, {PaneID: "hc:t1g", Title: "Sprite sheet", NewBoard: "sprite art", Sure: true}})...)
	chats = syncJoin(cs, chats)
	if d := syncFresh(cs, "m3", &chats[1]); d.computer != "m4" {
		t.Errorf("its new board would be on %q, which can't see its folder's workspace", d.computer)
	}
	to, bodies := syncPicks(cs, "m3", "", chats)
	if !reflect.DeepEqual(to, []string{"m3"}) || !reflect.DeepEqual(bodies[0]["picks"], []map[string]any{
		{"paneId": "hc:pc/t7", "title": "Idle frames", "newBoard": "Sprite art"},
		{"paneId": "hc:air-2/t1h", "title": "English labels", "agent": "claude", "board": "b_alma"},
		{"paneId": "hc:air-2/t1g", "title": "Sprite sheet", "agent": "claude", "newBoard": "Sprite art"},
	}) {
		t.Errorf("sent to %v: %v", to, bodies)
	}

	cs[0].boards[0].cards = []syncCard{{"Labels", "hc:air-2/t1h"}}
	held, _, asks := syncPlan(cs, "m3")
	if !slices.Contains(held, syncHeld{"Labels", "Notes App", "tower"}) || slices.Contains(asks[1].body["chats"].([]string), "hc:t1h") {
		t.Errorf("held %v, asked %v", held, asks[1].body["chats"])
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
		{"PC/t7", syncDest{computer: "m3", board: "b_city"}, true},
		{"PC/t7", syncDest{computer: "pc", board: "b_gfx"}, false},
		{"M9/t1", syncDest{computer: "m3", board: "b_city"}, false},
		{"PC/t7", syncDest{}, false},
	} {
		if got := syncFits(cs, c.key, c.dest); got != c.want {
			t.Errorf("syncFits(%s, %v) = %v", c.key, c.dest, got)
		}
	}
	_, _, asks := syncPlan(cs, "m3")
	chats := syncChats(cs, asks[0], []syncSuggestion{{PaneID: "hc:pc/t7", Title: "Frames", Board: "pc b_gfx", Sure: true}, {PaneID: "hc:gone"}})
	if len(chats) != 1 || chats[0].dest != (syncDest{}) || chats[0].sure {
		t.Errorf("chats %+v", chats)
	}
	if d := syncFresh(cs, "pc", &chats[0]); d != (syncDest{computer: "m3", fresh: "sprites"}) {
		t.Errorf("its new board: %v", d)
	}
}

// Nothing new: the board it was asked on still has its cards worded again.
func TestSyncPicksNothing(t *testing.T) {
	to, bodies := syncPicks(syncDay(), "m3", "b_city", nil)
	if len(to) != 1 || bodies[0]["board"] != "b_city" {
		t.Errorf("%v %v", to, bodies)
	}
	if to, _ := syncPicks(syncDay(), "pc", "b_gfx", nil); len(to) != 0 {
		t.Errorf("a computer that can't take picks was sent some: %v", to)
	}
}
