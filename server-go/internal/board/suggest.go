package board

// Which board each agent chat fits (docs/board.md, From the agents). Sync
// from agents used to put every chat on the board it was pressed on. Now the
// chats are read, the folder one works in decides where a board is surely
// its own, and the tool model says the rest; the person checks what was
// suggested, and only then are there cards (GatherPicked).

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

const (
	// askedWait and SortTimeout together stay under the 30 s a phone waits
	// for an answer.
	askedWait   = 5 * time.Second
	SortTimeout = 20 * time.Second

	askedAtOnce  = 4
	askedMax     = 300
	boardSamples = 8
)

// SortSystem is what the tool model is told to sort the chats with.
const SortSystem = `You sort a person's coding-agent chats onto their kanban boards.

You get the boards (name, the folder it works in, some of its cards) and the chats (title, the folder the chat works in, what the person asked). For each chat, say which board its work belongs to.

Answer with ONLY a JSON object, no prose, no code fence:
{"chats":[{"chat":1,"to":"B1","sure":true},{"chat":2,"to":"new","name":"Billing API","sure":true},{"chat":3,"to":"none","sure":true}]}

"to" is one of:
- a board's key (B1, B2, ...): the chat works on that board's project.
- "new": no board is about the project this chat works on. "name" is then a short name for a new board, named for the project, in the style and language of the boards there are. Chats on the same project get exactly the same name.
- "none": only for a chat whose title or messages say that it fills in, updates or tidies the cards of a board, like "Billing API agent status cards" (Alma opens such chats itself, in the project's own folder). Every other chat has work to follow, even when its title is all there is.

How to tell:
- The folder a chat works in is the strongest sign. The same project is in different places on different computers: compare the project folder's name, not the whole path.
- A chat whose folder is another project's does not belong to a board, however alike the subjects are. Two games, two 3D works or two websites are not one project.
- A board's cards show what it is about. Two boards on the same project: choose by what the chat was asked.
- "sure" is false when you are guessing: two boards fit about as well, or the chat says too little.

Give every chat exactly one entry.`

// chatReader is a Host that reads what a chat was asked, oldest first; known
// is false for one it can't read.
type chatReader interface {
	Asked(paneID string) (asked []string, known bool)
}

// fillerAsk is GatherPrompt's first line, in what a chat was asked: it is
// one Sync from agents opened, here or on another computer.
var fillerAsk = regexp.MustCompile(`Fill in the boards? "[^\n]*" \(b_[0-9a-z]+\)[^\n]* with what every coding agent`)

// IsFiller reports whether text has the message Sync from agents opens a
// chat with.
func IsFiller(text string) bool { return fillerAsk.MatchString(text) }

// suggestion is where a chat goes: a board, a new one by name, or nowhere
// (skip). None of them: only the person can tell.
type suggestion struct {
	pane     *Pane
	title    string
	asked    []string
	known    bool
	board    string
	newBoard string
	skip     bool
	sure     bool
	// empty: nothing was asked in it yet, so it is skipped.
	empty bool
}

// boardBrief is what a chat is compared with.
type boardBrief struct {
	id, name string
	home     boardHome
	cards    []string
}

// boardHome is the folder a board's chats work in and its repo's, "" for a
// board that has none.
type boardHome struct{ root, repo string }

// anyHome is a home folder, or a drive's or disk's root: every project is in it.
var anyHome = regexp.MustCompile(`(?i)^(?:[a-z]:)?(?:/(?:users|home)/[^/]+|/root)?$`)

// slashed is a folder in one form, whichever computer's it is: C:\src\App is
// c:/src/app, as Windows doesn't tell cases apart.
func slashed(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(trim(p), `\`, "/"), "/")
	if len(p) > 1 && p[1] == ':' {
		p = strings.ToLower(p)
	}
	return p
}

// under reports whether p is dir or in it. holdsFolder knows this computer's
// links; another computer's folder is compared as written.
func under(dir, p string) bool {
	if dir == "" || p == "" {
		return false
	}
	d, q := slashed(dir), slashed(p)
	return d == q || strings.HasPrefix(q, d+"/") || holdsFolder(dir, p)
}

func homeOf(b *Board, all []Workspace) boardHome {
	at := boardPlace(b)
	ws, _ := at.find(all)
	h := boardHome{root: at.cwd}
	if ws != nil {
		h.repo = ws.Repo
	}
	switch {
	case h.root != "":
	case ws != nil && ws.Folder != "":
		h.root = ws.Folder
	case at.folder != "":
		h.root = at.folder
	default:
		h.root = FolderPath(at.workspace)
	}
	if dir := FolderPath(h.root); dir != "" {
		h.root = dir
	}
	if h.repo == "" {
		h.repo = h.root
	}
	return h
}

// folderOfPane is the folder a chat works in. Its tab's workspace is only
// where it was opened: a chat on another project can sit in it.
func folderOfPane(p *Pane, all []Workspace) (dir string, ws *Workspace) {
	for i := range all {
		if all[i].ID == p.WorkspaceID {
			ws = &all[i]
		}
	}
	dir = p.Cwd
	if dir == "" && ws != nil {
		dir = ws.Folder
	}
	return dir, ws
}

// holds reports whether a chat surely works on the board's project: in its
// folder, or in another worktree of its repo.
func (h boardHome) holds(p *Pane, all []Workspace) bool {
	if h.root == "" || anyHome.MatchString(slashed(h.root)) {
		return false
	}
	dir, ws := folderOfPane(p, all)
	if under(h.root, dir) {
		return true
	}
	return ws != nil && ws.Repo != "" && under(ws.Folder, dir) && under(h.repo, ws.Repo) && under(ws.Repo, h.repo)
}

// chatTitle is a chat's title, or what it was first asked when the title is
// only the command that started it.
func chatTitle(p *Pane, asked []string) string {
	title := trim(collapse(p.TurnTitle))
	if title != "" {
		return title
	}
	title = trim(collapse(p.TerminalTitleStripped))
	first, _, _ := strings.Cut(strings.ToLower(title), " ")
	if title != "" && first != p.Agent && !strings.EqualFold(title, "Claude Code") {
		return title
	}
	if len(asked) > 0 {
		return clip(trim(collapse(asked[0])), 80)
	}
	where := p.Workspace
	if where == "" {
		where = p.WorkspaceID
	}
	if where == "" {
		where = "herdr"
	}
	return p.Agent + " in " + where
}

func columnFor(p *Pane) string {
	if p.AgentStatus == "working" || p.AgentStatus == "blocked" {
		return "doing"
	}
	return "review"
}

// loose is the agent chats that no card on any board holds and that are no
// board's own to fill it in, in pane-id order.
func (s *Service) loose(all map[string]*Pane) []*Pane {
	held := map[string]bool{}
	for _, c := range s.cards {
		if c.Chat != nil {
			held[c.Chat.PaneID] = true
		}
	}
	for _, b := range s.boards {
		if b.Gather != nil {
			held[b.Gather.PaneID] = true
		}
	}
	for _, id := range s.ap.Panes() {
		held[id] = true
	}
	var out []*Pane
	for id, p := range all {
		if p.Agent != "" && !held[id] {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return lessJS(out[i].PaneID, out[j].PaneID) })
	return out
}

// onlineHost is herdr, started when it wasn't running. Called with the lock,
// which it lets go while it waits.
func (s *Service) onlineHost() (Host, error) {
	h := s.host()
	if h == nil {
		return nil, &Error{502, "herdr_unavailable", "herdr is not set up on this computer"}
	}
	s.unlock()
	h.EnsureOnline()
	s.lock()
	if !h.Online() {
		return nil, &Error{502, "herdr_unavailable", "herdr is not running"}
	}
	return h, nil
}

// suggest says where each agent chat no card holds goes, or only those of
// the panes in only when it isn't nil. others are boards on other computers a
// chat can go to as well. judged is false when the tool model was needed and
// gave no answer: only what the folders make sure is suggested then.
func (s *Service) suggest(ctx context.Context, only map[string]bool, others []boardBrief) (out []*suggestion, judged bool, err error) {
	s.lock()
	defer s.unlock()
	s.syncProjects()
	h, err := s.onlineHost()
	if err != nil {
		return nil, false, err
	}
	spaces := s.workspaces()
	var boards []boardBrief
	for _, b := range s.boards {
		if s.absent[b.ID] {
			continue
		}
		brief := boardBrief{id: b.ID, name: b.Name, home: homeOf(b, spaces)}
		cards := s.cardsOf(b.ID, "")
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].UpdatedAt > cards[j].UpdatedAt })
		for _, c := range cards[:min(len(cards), boardSamples)] {
			brief.cards = append(brief.cards, c.Title)
		}
		boards = append(boards, brief)
	}
	boards = append(boards, others...)
	chats := s.loose(h.Panes())
	if only != nil {
		chats = slices.DeleteFunc(chats, func(p *Pane) bool { return !only[p.PaneID] })
	}
	s.unlock()
	defer s.lock()

	var unsettled []*suggestion
	for _, g := range readAsked(ctx, h, chats) {
		if IsFiller(strings.Join(g.asked, "\n")) {
			continue
		}
		out = append(out, g)
		if g.known && len(g.asked) == 0 && columnFor(g.pane) == "review" {
			g.skip, g.sure, g.empty = true, true, true
			continue
		}
		fits := 0
		for _, b := range boards {
			if b.home.holds(g.pane, spaces) {
				g.board = b.id
				fits++
			}
		}
		if g.sure = fits == 1; !g.sure {
			g.board = ""
		}
		if !g.sure || !g.known {
			unsettled = append(unsettled, g)
		}
	}
	return out, s.judge(ctx, unsettled, boards, spaces), nil
}

// readAsked reads what each chat was asked, a few at a time; one that takes
// longer than askedWait goes on without.
func readAsked(ctx context.Context, h Host, chats []*Pane) []*suggestion {
	out := make([]*suggestion, len(chats))
	for i, p := range chats {
		out[i] = &suggestion{pane: p, title: chatTitle(p, nil)}
	}
	reader, ok := h.(chatReader)
	if !ok {
		return out
	}
	type read struct {
		i     int
		asked []string
		known bool
	}
	ctx, cancel := context.WithTimeout(ctx, askedWait)
	defer cancel()
	next := make(chan int, len(chats))
	for i := range chats {
		next <- i
	}
	close(next)
	reads := make(chan read, len(chats))
	var wg sync.WaitGroup
	for range min(askedAtOnce, len(chats)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if ctx.Err() != nil {
					return
				}
				asked, known := reader.Asked(chats[i].PaneID)
				reads <- read{i, asked, known}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(reads)
	}()
	for {
		select {
		case r, open := <-reads:
			if !open {
				return out
			}
			g := out[r.i]
			g.asked, g.known, g.title = r.asked, r.known, chatTitle(g.pane, r.asked)
		case <-ctx.Done():
			return out
		}
	}
}

// judge asks the tool model about the chats the folders don't settle; false
// when it gave no answer.
func (s *Service) judge(ctx context.Context, chats []*suggestion, boards []boardBrief, spaces []Workspace) bool {
	if len(chats) == 0 {
		return true
	}
	if s.o.SortChats == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, SortTimeout)
	defer cancel()
	text, err := s.o.SortChats(ctx, sortPrompt(chats, boards, spaces))
	if err == nil {
		err = applySort(text, chats, boards)
	}
	if err != nil {
		log.Printf("[board] sorting the agent chats: %v", err)
	}
	return err == nil
}

func sortPrompt(chats []*suggestion, boards []boardBrief, spaces []Workspace) string {
	var b strings.Builder
	b.WriteString("# Boards\n")
	for i, x := range boards {
		fmt.Fprintf(&b, "B%d: %q\n", i+1, x.name)
		if x.home.root != "" {
			fmt.Fprintf(&b, "  folder: %s\n", x.home.root)
		}
		for _, c := range x.cards {
			fmt.Fprintf(&b, "  card: %s\n", clip(trim(collapse(c)), 100))
		}
	}
	b.WriteString("\n# Chats\n")
	for i, g := range chats {
		fmt.Fprintf(&b, "%d. title: %s\n", i+1, clip(g.title, 160))
		if dir, _ := folderOfPane(g.pane, spaces); dir != "" {
			fmt.Fprintf(&b, "  folder: %s\n", dir)
		}
		asked := g.asked
		if len(asked) > 3 {
			asked = append(asked[:1:1], asked[len(asked)-2:]...)
		}
		for _, a := range asked {
			fmt.Fprintf(&b, "  asked: %s\n", clip(trim(collapse(a)), askedMax))
		}
	}
	return b.String()
}

// applySort takes the tool model's answer. Where the folder is surely one
// board's and the model says otherwise, the folder's board stays, unsure.
func applySort(text string, chats []*suggestion, boards []boardBrief) error {
	from, to := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if from < 0 || to < from {
		return errors.New("no JSON in the tool model's answer")
	}
	v, err := jsonx.Parse([]byte(text[from : to+1]))
	if err != nil {
		return err
	}
	o, _ := jsonx.AsObject(v)
	if o == nil {
		return errors.New("the tool model's answer is no object")
	}
	list, _ := o.Val("chats").([]any)
	if len(list) == 0 {
		return errors.New("the tool model sorted no chats")
	}
	for _, x := range list {
		e, _ := jsonx.AsObject(x)
		if e == nil {
			continue
		}
		n := int(num(e, "chat"))
		if n < 1 || n > len(chats) {
			continue
		}
		g, sure, dest := chats[n-1], e.Val("sure") == true, trim(str(e, "to"))
		if g.board != "" {
			key := ""
			for i, b := range boards {
				if b.id == g.board {
					key = "B" + strconv.Itoa(i+1)
				}
			}
			if dest == "none" && sure {
				g.board, g.skip = "", true
			} else {
				g.sure = dest == key
			}
			continue
		}
		switch dest {
		case "none":
			g.skip, g.sure = true, sure
		case "new":
			if name := slice16(trim(collapse(str(e, "name"))), titleMax); name != "" {
				g.newBoard, g.sure = name, sure
				for _, b := range boards {
					if strings.EqualFold(b.name, name) {
						g.board, g.newBoard = b.id, ""
					}
				}
			}
		default:
			if i, err := strconv.Atoi(strings.TrimPrefix(dest, "B")); err == nil && i >= 1 && i <= len(boards) {
				g.board, g.sure = boards[i-1].id, sure
			}
		}
	}
	return nil
}

func (g *suggestion) json() *jsonx.Object {
	o := jsonx.NewRecord(6)
	o.Set("paneId", g.pane.PaneID)
	o.Set("title", g.title)
	if g.board != "" {
		o.Set("board", g.board)
	}
	if g.newBoard != "" {
		o.Set("newBoard", g.newBoard)
	}
	if g.skip {
		o.Set("skip", true)
	}
	if g.empty {
		o.Set("empty", true)
	}
	o.Set("sure", g.sure)
	return o
}

func statusOf(p *Pane) string {
	if p.AgentStatus == "" {
		return "unknown"
	}
	return p.AgentStatus
}

// SuggestGather is where the agent chats no card holds would go:
// { chats?: [paneId], boards?: [{ id, name, folder?, cards? }] }. An app that
// sees several computers asks one of them about each chat, and names the
// boards of the others, whose ids it gets back as they are. Nothing changes:
// what the person makes of it goes to GatherPicked.
func (s *Service) SuggestGather(ctx context.Context, in *jsonx.Object) (*jsonx.Object, error) {
	var only map[string]bool
	if in.Has("chats") {
		ids, err := strList(in, "chats")
		if err != nil {
			return nil, err
		}
		only = map[string]bool{}
		for _, id := range ids {
			only[id] = true
		}
	}
	var others []boardBrief
	list, _ := in.Val("boards").([]any)
	for _, x := range list {
		e, _ := jsonx.AsObject(x)
		if e == nil || str(e, "id") == "" || str(e, "name") == "" {
			return nil, bad("each of boards has an id and a name")
		}
		cards, err := strList(e, "cards")
		if err != nil {
			return nil, err
		}
		dir := str(e, "folder")
		others = append(others, boardBrief{id: str(e, "id"), name: str(e, "name"), home: boardHome{dir, dir}, cards: cards[:min(len(cards), boardSamples)]})
	}
	found, judged, err := s.suggest(ctx, only, others)
	if err != nil {
		return nil, err
	}
	chats := make([]any, len(found))
	for i, g := range found {
		chats[i] = g.json()
	}
	o := jsonx.NewRecord(2)
	o.Set("chats", chats)
	o.Set("judged", judged)
	return o, nil
}

func strList(in *jsonx.Object, field string) ([]string, error) {
	if !in.Has(field) {
		return nil, nil
	}
	list, ok := in.Val(field).([]any)
	if !ok {
		return nil, bad(field + " is a list of strings")
	}
	out := make([]string, len(list))
	for i, x := range list {
		if out[i], ok = x.(string); !ok {
			return nil, bad(field + " is a list of strings")
		}
	}
	return out, nil
}
