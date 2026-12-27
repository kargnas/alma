package app

import (
	"path"
	"slices"
	"strings"
)

// Sync from agents, without the window (docs/board.md, From the agents).
// Boards are kept per computer, and computers whose Herdr Cores are
// connected each list the others' chats, so only the app, which sees them
// all, can tell that a chat has a card already. It finds that out here, says
// which computer to ask about the rest, and turns what the person made of
// the answers into each computer's cards. Android's is BoardSync.kt.

// syncComputer is one of the app's computers, as it answered.
type syncComputer struct {
	id, name string
	// checked: it said which boards and cards it has.
	checked bool
	// suggest: its Alma suggests boards and takes picks.
	suggest bool
	boards  []syncBoard
	panes   []syncPane
}

type syncBoard struct {
	id, name, folder string
	// filler is the pane of the chat last sent to word its cards.
	filler string
	cards  []syncCard
}

type syncCard struct{ title, paneID string }

// syncPane is an agent's chat as one computer lists it.
type syncPane struct {
	id string
	// machine is the permanent id of the computer it runs on, and terminal
	// that with its id there: the same on every computer that lists it. Both
	// are "" from an old herdr.
	machine, terminal string
	// peer is what the listing computer calls the other one it runs on, ""
	// for its own.
	peer   string
	title  string
	folder string
	// agent is "" for a shell: one, or another computer's chat whose idle
	// agent that computer put to sleep.
	agent string
}

// syncDest is where a chat goes: a board there is, or a new one by name, on
// a computer; the zero one is nowhere yet.
type syncDest struct{ computer, board, fresh string }

func (d syncDest) same(e syncDest) bool {
	return d.computer == e.computer && d.board == e.board && strings.EqualFold(d.fresh, e.fresh)
}

// syncChat is a chat no card holds.
type syncChat struct {
	key, title, computer, folder string
	dest                         syncDest
	skip, empty, sure            bool
}

// syncHeld is a chat with a card, on that board of that computer.
type syncHeld struct{ title, board, computer string }

// syncAsk is what one computer is asked to suggest boards for.
type syncAsk struct {
	computer string
	panes    map[string]string // pane id there → chat key
	body     map[string]any
}

func (c *syncComputer) keyOf(p syncPane) string {
	if p.terminal != "" {
		return p.terminal
	}
	return c.id + " " + p.id
}

// pane is chat key as c lists it, nil when it doesn't.
func (c *syncComputer) pane(key string) *syncPane {
	for i := range c.panes {
		if c.keyOf(c.panes[i]) == key {
			return &c.panes[i]
		}
	}
	return nil
}

// syncAgent is whose chat key is, as a computer that sees its agent says.
func syncAgent(cs []syncComputer, key string) string {
	for i := range cs {
		if p := cs[i].pane(key); p != nil && p.agent != "" {
			return p.agent
		}
	}
	return ""
}

func syncByID(cs []syncComputer, id string) *syncComputer {
	for i := range cs {
		if cs[i].id == id {
			return &cs[i]
		}
	}
	return nil
}

// syncOrder is the computers that can take chats, the one the sync was asked
// on first.
func syncOrder(cs []syncComputer, first string) []*syncComputer {
	var out []*syncComputer
	for i := range cs {
		if c := &cs[i]; c.suggest && c.id == first {
			out = append([]*syncComputer{c}, out...)
		} else if c.suggest {
			out = append(out, c)
		}
	}
	return out
}

// syncBoardID names a board of another computer to the one that is asked.
func syncBoardID(d syncDest) string { return d.computer + " " + d.board }

// syncPlan is every chat with a card, the computers whose boards could not
// be looked through, and what to ask of whom: each other chat once, of a
// computer that lists it, whichever computer the sync was asked on.
func syncPlan(cs []syncComputer, first string) (held []syncHeld, unchecked []string, asks []syncAsk) {
	done, owners := map[string]bool{}, map[string]bool{}
	for i := range cs {
		c := &cs[i]
		if !c.checked {
			unchecked = append(unchecked, c.name)
			continue
		}
		for _, p := range c.panes {
			if p.peer == "" && p.machine != "" {
				owners[p.machine] = true
			}
		}
		for _, b := range c.boards {
			for _, p := range c.panes {
				key := c.keyOf(p)
				if p.id == b.filler {
					done[key] = true
				}
				for _, cd := range b.cards {
					if cd.paneID == p.id && !done[key] {
						done[key] = true
						held = append(held, syncHeld{cd.title, b.name, c.name})
					}
				}
			}
		}
	}
	for i := range cs {
		for _, p := range cs[i].panes {
			if p.agent == "" || p.peer == "" || p.machine == "" || owners[p.machine] {
				continue
			}
			owners[p.machine] = true
			if !slices.ContainsFunc(unchecked, func(name string) bool { return strings.EqualFold(name, p.peer) }) {
				unchecked = append(unchecked, p.peer)
			}
		}
	}
	order := syncOrder(cs, first)
	for _, c := range order {
		ask := syncAsk{computer: c.id, panes: map[string]string{}}
		var ids []string
		for _, p := range c.panes {
			if key := c.keyOf(p); p.agent != "" && !done[key] {
				done[key] = true
				ask.panes[p.id] = key
				ids = append(ids, p.id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		others := []map[string]any{}
		for _, o := range order {
			if o == c {
				continue
			}
			for _, b := range o.boards {
				cards := []string{}
				for _, cd := range b.cards {
					cards = append(cards, cd.title)
				}
				others = append(others, map[string]any{"id": syncBoardID(syncDest{computer: o.id, board: b.id}), "name": b.name, "folder": b.folder, "cards": cards})
			}
		}
		ask.body = map[string]any{"chats": ids, "boards": others}
		asks = append(asks, ask)
	}
	return held, unchecked, asks
}

// syncSuggestion is one chat of gather/suggest's answer.
type syncSuggestion struct {
	PaneID   string `json:"paneId"`
	Title    string `json:"title"`
	Board    string `json:"board"`
	NewBoard string `json:"newBoard"`
	Skip     bool   `json:"skip"`
	Empty    bool   `json:"empty"`
	Sure     bool   `json:"sure"`
}

// syncChats is what a computer answered to ask, as chats. One suggested for
// a board of a computer that doesn't list it is left to the person: that
// computer could not follow it.
func syncChats(cs []syncComputer, ask syncAsk, answer []syncSuggestion) []syncChat {
	c := syncByID(cs, ask.computer)
	var out []syncChat
	for _, s := range answer {
		p := c.pane(ask.panes[s.PaneID])
		if p == nil {
			continue
		}
		chat := syncChat{key: ask.panes[s.PaneID], title: s.Title, computer: syncComputerOf(cs, c, p), folder: p.folder, skip: s.Skip, empty: s.Empty, sure: s.Sure}
		switch {
		case s.NewBoard != "":
			chat.dest = syncDest{computer: c.id, fresh: s.NewBoard}
		case s.Board != "":
			chat.dest = syncDest{computer: c.id, board: s.Board}
			if on, board, other := strings.Cut(s.Board, " "); other {
				chat.dest = syncDest{computer: on, board: board}
			}
		}
		if chat.dest != (syncDest{}) && !syncFits(cs, chat.key, chat.dest) {
			chat.dest, chat.sure = syncDest{}, false
		}
		out = append(out, chat)
	}
	return out
}

// syncUnsorted is an answer to ask that leaves every chat to the person.
func syncUnsorted(cs []syncComputer, ask syncAsk) []syncSuggestion {
	var out []syncSuggestion
	for _, id := range ask.body["chats"].([]string) {
		out = append(out, syncSuggestion{PaneID: id, Title: syncByID(cs, ask.computer).pane(ask.panes[id]).title})
	}
	return out
}

// syncJoin puts the chats suggested for new boards of one name on one board,
// whichever computers they were suggested by.
func syncJoin(cs []syncComputer, chats []syncChat) []syncChat {
	for i := range chats {
		for j := 0; j < i && chats[i].dest.fresh != ""; j++ {
			if d := chats[j].dest; strings.EqualFold(d.fresh, chats[i].dest.fresh) && syncFits(cs, chats[i].key, d) {
				chats[i].dest = d
				break
			}
		}
	}
	return chats
}

// syncComputerOf is the name of the computer a chat runs on.
func syncComputerOf(cs []syncComputer, c *syncComputer, p *syncPane) string {
	if p.peer == "" {
		return c.name
	}
	for _, o := range cs {
		for _, q := range o.panes {
			if q.peer == "" && q.machine == p.machine && p.machine != "" {
				return o.name
			}
		}
	}
	return p.peer
}

// syncFits reports whether the chat can go to dest: its computer lists it.
func syncFits(cs []syncComputer, key string, dest syncDest) bool {
	c := syncByID(cs, dest.computer)
	return c != nil && c.suggest && c.pane(key) != nil
}

// syncFresh is the new board a chat can go to: named for its folder, on the
// first computer that sees its agent.
func syncFresh(cs []syncComputer, first string, chat *syncChat) syncDest {
	name := path.Base(strings.ReplaceAll(chat.folder, `\`, "/"))
	if name == "." || name == "/" {
		name = chat.title
	}
	for _, c := range syncOrder(cs, first) {
		if p := c.pane(chat.key); p != nil && p.agent != "" {
			return syncDest{computer: c.id, fresh: name}
		}
	}
	return syncDest{}
}

// syncPicks is what each computer is told to make, in syncOrder's order. The
// board the sync was asked on is named, so its cards are worded again too.
func syncPicks(cs []syncComputer, first, board string, chats []syncChat) (to []string, bodies []map[string]any) {
	for _, c := range syncOrder(cs, first) {
		picks := []map[string]any{}
		for _, chat := range chats {
			if chat.skip || chat.dest.computer != c.id {
				continue
			}
			p := c.pane(chat.key)
			pick := map[string]any{"paneId": p.id, "title": chat.title}
			if p.agent == "" {
				pick["agent"] = syncAgent(cs, chat.key)
			}
			if chat.dest.fresh != "" {
				pick["newBoard"] = chat.dest.fresh
			} else {
				pick["board"] = chat.dest.board
			}
			picks = append(picks, pick)
		}
		body := map[string]any{"picks": picks}
		asked := c.id == first && slices.ContainsFunc(c.boards, func(b syncBoard) bool { return b.id == board })
		if asked {
			body["board"] = board
		}
		if len(picks) > 0 || asked {
			to, bodies = append(to, c.id), append(bodies, body)
		}
	}
	return to, bodies
}

// syncCount is how many cards would be made.
func syncCount(chats []syncChat) (n int) {
	for _, c := range chats {
		if !c.skip && c.dest != (syncDest{}) {
			n++
		}
	}
	return n
}
