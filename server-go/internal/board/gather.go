package board

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// GatherTitle is gatherTitle: the title of the chat Gather sends.
func GatherTitle(boards ...*Board) string {
	names := make([]string, len(boards))
	for i, b := range boards {
		names[i] = "“" + b.Name + "”"
	}
	return clip("Sync "+strings.Join(names, ", ")+" from agents", 60)
}

// GatherCard is one card the chat Gather sends is told to fill in.
type GatherCard struct {
	ID, PaneID, Agent, Status string
}

// GatherPrompt is gatherPrompt: what the chat Gather sends is told. Its
// first line is how fillerAsk knows such a chat again.
func GatherPrompt(cards []GatherCard, boards ...*Board) string {
	names := make([]string, len(boards))
	for i, b := range boards {
		names[i] = `"` + trim(collapse(b.Name)) + `" (` + b.ID + `)`
	}
	what, its := "board ", "the board"
	if len(boards) > 1 {
		what, its = "boards ", "its board"
	}
	lines := []string{
		`Fill in the ` + what + strings.Join(names, ", ") + ` with what every coding agent on this computer is working on.`,
		"",
		"Alma has put each agent chat on " + its + " as one card, in the column of its state (In progress: working, or waiting on the user; Review: stopped). Make each of these cards say what its chat is doing:",
	}
	for _, c := range cards {
		lines = append(lines, "- "+c.ID+"  chat "+c.PaneID+" ("+c.Agent+", "+c.Status+")")
	}
	lines = append(lines,
		"",
		"For each card: read its chat with `alma herdr read --pane <chat> --lines 200`, then run",
		"`alma board edit <card> --title \"<its task, 3-8 words>\" --body \"<2-4 short lines: what it is doing, where it stands, what it waits on>\"`.",
		"Write both in the language the user writes to that chat in. (If `alma` is not found, it is `~/.local/bin/alma`.)",
		"",
		"Only edit these cards: do not add, move or delete cards, and send nothing to the chats. Running this again edits the same cards. When done, answer with one line: how many cards you filled in.",
	)
	return strings.Join(lines, "\n")
}

// picked is a chat to put on a board, with the title its card starts with.
type picked struct {
	paneID, title string
	// agent is whose chat it is, where only its own computer knows: its Alma put
	// the idle agent to sleep, and the others see a shell there.
	agent string
	board *Board
}

// agentName is a coding agent's name as herdr says it.
var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// wake gives the panes of picks whose agent sleeps on another computer that
// agent, and returns them.
func wake(all map[string]*Pane, picks []picked) (asleep []*Pane) {
	for _, x := range picks {
		if p := all[x.paneID]; p != nil && p.Agent == "" && p.Computer != "" && x.agent != "" {
			p.Agent = x.agent
			asleep = append(asleep, p)
		}
	}
	return asleep
}

// Gather takes in only the chats that are surely the board's own: whoever
// calls it (alma board gather, an app without the suggestions) has nobody
// check them. left is how many others go somewhere else or need a person.
func (s *Service) Gather(ctx context.Context, idOrName string, from From) (*jsonx.Object, error) {
	s.lock()
	s.syncProjects()
	b, err := s.findBoard(idOrName)
	s.unlock()
	if err != nil {
		return nil, err
	}
	found, _, err := s.suggest(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	var picks []picked
	left := 0
	for _, g := range found {
		switch {
		case g.sure && g.board == b.ID:
			picks = append(picks, picked{paneID: g.pane.PaneID, title: g.title, board: b})
		case !g.skip:
			left++
		}
	}
	s.lock()
	defer s.unlock()
	if !s.hasBoard(b) {
		return nil, &Error{404, "not_found", `no board "` + trim(idOrName) + "\"; run `alma board`"}
	}
	out, err := s.gather(b, picks, from)
	if err != nil {
		return nil, err
	}
	if _, wrong := boardPlace(b).spaces(s.workspaces()); wrong != nil && len(out.cards) == 0 {
		out.err = wrong.Error()
	}
	o := out.json()
	o.Set("board", s.boardView(b, s.panes()))
	o.Set("left", left)
	return o, nil
}

// GatherPicked puts the chats the person checked on the boards they are for:
// { board?, picks: [{ paneId, title?, agent?, board | newBoard }] }, board being the
// one the sync was asked on, whose cards are worded again too. A board named
// by newBoard is made once, in its chats' project.
func (s *Service) GatherPicked(in *jsonx.Object, from From) (*jsonx.Object, error) {
	list, ok := in.Val("picks").([]any)
	if !ok {
		return nil, bad("picks is a list of { paneId, board } or { paneId, newBoard }")
	}
	s.lock()
	defer s.unlock()
	s.syncProjects()
	var asked *Board
	if id := str(in, "board"); id != "" {
		b, err := s.findBoard(id)
		if err != nil {
			return nil, err
		}
		asked = b
	}
	h, err := s.onlineHost()
	if err != nil {
		return nil, err
	}
	picks, names := make([]picked, len(list)), make([]string, len(list))
	for i, x := range list {
		e, _ := jsonx.AsObject(x)
		if e == nil || str(e, "paneId") == "" {
			return nil, bad("each pick has a paneId")
		}
		picks[i] = picked{paneID: str(e, "paneId"), title: str(e, "title"), agent: str(e, "agent")}
		if a := picks[i].agent; a != "" && !agentName.MatchString(a) {
			return nil, bad("agent is an agent's name, such as claude")
		}
		if names[i] = slice16(trim(collapse(str(e, "newBoard"))), titleMax); names[i] == "" {
			if picks[i].board, err = s.findBoard(str(e, "board")); err != nil {
				return nil, err
			}
		}
	}
	all := h.Panes()
	wake(all, picks)
	free, fresh := map[string]*Pane{}, map[string][]*Pane{}
	for _, p := range s.loose(all) {
		free[p.PaneID] = p
	}
	for i, name := range names {
		if chat := free[picks[i].paneID]; chat != nil {
			fresh[strings.ToLower(name)] = append(fresh[strings.ToLower(name)], chat)
		}
	}
	for i, name := range names {
		if name == "" || free[picks[i].paneID] == nil {
			continue
		}
		b, err := s.boardNamed(name, fresh[strings.ToLower(name)])
		if err != nil {
			return nil, err
		}
		picks[i].board = b
	}
	out, err := s.gather(asked, picks, from)
	if err != nil {
		return nil, err
	}
	return out.json(), nil
}

// boardNamed is the board of that name, made if there is none, in the place
// of the first of its chats whose folder is one its cards' chats can open in.
// Called with the lock, which CreateBoard takes itself.
func (s *Service) boardNamed(name string, chats []*Pane) (*Board, error) {
	if b, err := s.findBoard(name); err == nil {
		return b, nil
	}
	in := jsonx.NewObject()
	in.Set("name", name)
	for _, p := range chats {
		dir, ws := folderOfPane(p, s.workspaces())
		if ws != nil && ws.Folder != "" && under(ws.Folder, dir) {
			in.Set("workspace", ws.Label)
			in.Set("workspaceFolder", ws.Folder)
			break
		}
		if p.Computer == "" && FolderPath(dir) != "" {
			in.Set("cwd", dir)
			break
		}
	}
	s.unlock()
	_, err := s.CreateBoard(in)
	s.lock()
	if err != nil {
		return nil, err
	}
	return s.findBoard(name)
}

// gathered is what a sync did: the cards it made, those a chat was sent to
// word, that chat, and why none could be sent.
type gathered struct {
	added  int
	cards  []GatherCard
	paneID string
	err    string
}

func (g *gathered) json() *jsonx.Object {
	o := jsonx.NewRecord(6)
	o.Set("added", g.added)
	ids := make([]any, len(g.cards))
	for i, c := range g.cards {
		ids[i] = c.ID
	}
	o.Set("cards", ids)
	if g.paneID != "" {
		o.Set("paneId", g.paneID)
	}
	if g.err != "" {
		o.Set("error", g.err)
	}
	return o
}

// gather makes a card of each picked chat, in the column of its state and
// followed like a card's own chat, then sends one chat, whatever the number
// of boards, to read the chats and word their cards. A chat that a card
// holds by now, or that has closed, is passed over, so asking again makes
// nothing twice; the chat sent before is used again, and left alone while it
// works. asked is the board the sync was asked on, nil for none here.
func (s *Service) gather(asked *Board, picks []picked, from From) (*gathered, error) {
	h, err := s.onlineHost()
	if err != nil {
		return nil, err
	}
	all := h.Panes()
	asleep := wake(all, picks)
	free := map[string]bool{}
	for _, p := range s.loose(all) {
		free[p.PaneID] = true
	}
	out, boards := &gathered{}, []*Board(nil)
	if asked != nil {
		boards = append(boards, asked)
	}
	for _, x := range picks {
		p := all[x.paneID]
		if !free[x.paneID] || !s.hasBoard(x.board) { // none for a new board with no chat left
			continue
		}
		free[x.paneID] = false
		s.track(x.board, p, x.title)
		out.added++
		if !slices.Contains(boards, x.board) {
			boards = append(boards, x.board)
		}
	}
	for _, p := range asleep {
		p.Agent = "" // nobody there to read what it did: its card keeps the title it came with
	}
	if out.added > 0 {
		s.save()
		for _, b := range boards {
			s.changed(b.ID)
		}
	}
	filled := boards[:0:0]
	for _, b := range boards {
		n := len(out.cards)
		for _, c := range s.cardsOf(b.ID, "") {
			if c.Tracked && c.Chat != nil && isOpen(all, c.Chat.PaneID) {
				out.cards = append(out.cards, GatherCard{ID: c.ID, PaneID: c.Chat.PaneID, Agent: c.Chat.Agent, Status: statusOf(all[c.Chat.PaneID])})
			}
		}
		if len(out.cards) > n {
			filled = append(filled, b)
		}
	}
	if len(out.cards) > 0 {
		s.fillIn(h, all, filled, out, from)
	}
	return out, nil
}

func isOpen(all map[string]*Pane, paneID string) bool {
	return all[paneID] != nil && all[paneID].Agent != ""
}

// track puts chat p on board b as a card.
func (s *Service) track(b *Board, p *Pane, title string) {
	at, column := s.nowIso(), columnFor(p)
	workspace := p.Workspace
	if workspace == "" {
		workspace = p.WorkspaceID
	}
	if title = trim(collapse(title)); title == "" {
		title = chatTitle(p, nil)
	}
	c := &Card{
		ID: newID("c"), BoardID: b.ID, Title: clip(title, titleMax), Column: column,
		Order: len(s.cardsOf(b.ID, column)), Chat: &Chat{PaneID: p.PaneID, WorkspaceID: p.WorkspaceID, Workspace: workspace, Agent: p.Agent},
		Tracked: true, CreatedAt: at, UpdatedAt: at, StartedAt: at,
	}
	if column == "review" {
		c.FinishedAt = at
	}
	s.log(c, Event{Event: "created", To: column, PaneID: p.PaneID, Note: "from its " + p.Agent + " chat"})
	s.cards = append(s.cards, c)
}

// fillIn sends the chat that words the boards' cards. Called with the lock,
// which it lets go while the chat starts.
func (s *Service) fillIn(h Host, all map[string]*Pane, boards []*Board, out *gathered, from From) {
	var before *Pane
	for _, b := range boards {
		if before == nil && b.Gather != nil && isOpen(all, b.Gather.PaneID) {
			before = all[b.Gather.PaneID]
		}
	}
	body := jsonx.NewObject()
	body.Set("text", GatherPrompt(out.cards, boards...))
	if before != nil {
		if columnFor(before) == "doing" {
			out.paneID = before.PaneID
			return
		}
		body.Set("pane", before.PaneID)
	} else {
		to, err := s.fillerPlace(boards)
		if err != nil {
			out.err = err.Error()
			return
		}
		if to.workspace != "" {
			body.Set("workspace", to.workspace)
		}
		if to.cwd != "" {
			body.Set("cwd", to.cwd)
		}
		if to.fresh {
			body.Set("new_workspace", true)
		}
		b := boards[0]
		if b.Agent != "" {
			body.Set("agent", b.Agent)
		}
		body.Set("title", GatherTitle(boards...))
		if b.Model != "" {
			body.Set("args", []any{"--model", b.Model})
		}
	}
	if from.ThreadID != "" {
		body.Set("thread_id", from.ThreadID)
	}
	s.unlock()
	res, err := h.Start(body, "")
	s.lock()
	if err != nil {
		out.err = err.Error()
		return
	}
	out.paneID = res.PaneID
	for _, b := range boards {
		// A board's own chat that is still open stays known as one, so it
		// never becomes a card.
		if s.hasBoard(b) && (b.Gather == nil || b.Gather.PaneID == res.PaneID || !isOpen(all, b.Gather.PaneID)) {
			b.Gather = &Gather{PaneID: res.PaneID, At: s.nowIso()}
			s.changed(b.ID)
		}
	}
	s.save()
}

// fillerPlace is where the chat that words the boards' cards opens: a place
// on this computer if any of them has one, as the `alma board` it runs asks
// the Alma of the computer it is on; else the first one's.
func (s *Service) fillerPlace(boards []*Board) (target, error) {
	spaces := s.workspaces()
	var first *place
	for _, b := range boards {
		at := boardPlace(b)
		if at.empty() {
			continue
		}
		if first == nil {
			first = &at
		}
		if ws, _ := at.find(spaces); ws == nil || ws.Machine == "" {
			if to, err := at.target(spaces); err == nil {
				return to, nil
			}
		}
	}
	if first == nil {
		return target{}, bad("Say where it runs: set the board’s workspace or folder.")
	}
	return first.target(spaces)
}

// findBoardByID is the board with this id, still here (nil once deleted).
func (s *Service) findBoardByID(id string) *Board {
	for _, b := range s.boards {
		if b.ID == id {
			return b
		}
	}
	return nil
}
