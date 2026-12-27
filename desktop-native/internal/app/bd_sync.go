package app

import (
	"context"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Sync from agents: a window where every computer's chats that no card holds
// wait in a bucket for the board suggested for them. Nothing is made before
// the person says so. bd_sync_plan.go decides what goes where.

const (
	bdSyncW       = 760
	bdSyncBucketW = 160
	bdSyncGap     = 9.75
	bdSyncHeldMax = 3
)

// bdSyncLookFor is how long a computer has to say which boards and chats it
// has: a tunnel being dialled answers within it, one that is off never. Tests
// shorten it.
var bdSyncLookFor = 12 * time.Second

type bdSyncStep int

const (
	bdSyncLooking bdSyncStep = iota
	bdSyncSorting
	bdSyncReady
	bdSyncMaking
)

// bdSyncState is the window.
type bdSyncState struct {
	open bool
	pres presence
	// run counts the openings: an answer to an earlier one is dropped.
	run  int
	step bdSyncStep
	// host and board: the board it was asked on.
	host, board string

	computers []syncComputer
	looked    map[string]bool // computers that answered, or ran out of time
	held      []syncHeld
	unchecked []string
	chats     []syncChat
	judged    bool

	moving  string // the key of the chat clicked to be moved
	heldAll bool
}

type bdSyncDrag struct{ key string }

// bdSyncOpen opens the window on st's shown board and looks through every
// computer the app knows.
func (a *App) bdSyncOpen(st *bdState) {
	hosts := a.hdsSelected().Hosts.Hosts
	s := &a.bd.sync
	*s = bdSyncState{open: true, pres: s.pres, run: s.run + 1, host: st.host, board: st.boardID, looked: map[string]bool{}, judged: true}
	run := s.run
	for i := range hosts {
		s.computers = append(s.computers, syncComputer{id: hosts[i].ID, name: hdsHostName(&hosts[i])})
	}
	for i := range hosts {
		id := hosts[i].ID
		on := a.bdOf(id)
		a.bdBackend(on)
		store, _ := a.hdsWatch(id)
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, bdSyncLookFor)
			defer cancel()
			c := syncComputer{}
			c.checked = a.bdSyncLook(ctx, on, store, &c)
			a.update(func() {
				if s.run != run {
					return
				}
				if i := slices.IndexFunc(s.computers, func(o syncComputer) bool { return o.id == id }); i >= 0 {
					c.id, c.name = id, s.computers[i].name
					s.computers[i] = c
				}
				s.looked[id] = true
				if len(s.looked) == len(s.computers) {
					a.bdSyncSort(run)
				}
			})
		}()
	}
}

// bdSyncLook reads a computer's boards, their cards and its chats into c, and
// reports whether it got them all.
func (a *App) bdSyncLook(ctx context.Context, st *bdState, store *herdr.Store, c *syncComputer) bool {
	var out struct {
		Boards  *[]bdBoard `json:"boards"`
		Suggest bool       `json:"suggest"`
	}
	if a.bdCallIn(ctx, st, http.MethodGet, bdPath(), nil, &out) != nil || out.Boards == nil {
		return false
	}
	state := store.State()
	for !state.Live || !state.HerdrOnline {
		if state.Live {
			return false // its herdr is off, so which chats its cards are is unknown
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
			state = store.State()
		}
	}
	snap := state.Snapshot
	spaces := map[string]herdr.Workspace{}
	for _, w := range snap.Workspaces {
		for _, id := range append([]string{w.ID}, w.Also...) {
			spaces[id] = w
		}
	}
	c.suggest = out.Suggest
	for _, p := range snap.Panes {
		c.panes = append(c.panes, syncPaneOf(p, spaces[p.WorkspaceID], herdr.ConversationTitle(snap, p)))
	}
	for _, bd := range *out.Boards {
		var one struct {
			Cards []bdCard `json:"cards"`
		}
		if a.bdCallIn(ctx, st, http.MethodGet, bdPath(bd.ID), nil, &one) != nil {
			return false
		}
		b := syncBoard{id: bd.ID, name: bd.Name, folder: bd.Cwd}
		if b.folder == "" {
			b.folder = bd.SpaceDir
		}
		for _, w := range snap.Workspaces {
			if b.folder == "" && w.Machine == "" && w.Label == bd.Workspace {
				b.folder = w.Folder
			}
		}
		if bd.Gather != nil {
			b.filler = bd.Gather.PaneID
		}
		for _, cd := range one.Cards {
			card := syncCard{title: cd.Title}
			if cd.Chat != nil {
				card.paneID = cd.Chat.PaneID
			}
			b.cards = append(b.cards, card)
		}
		c.boards = append(c.boards, b)
	}
	return true
}

// syncPaneOf is p, in workspace w, as a chat that is known on every computer.
func syncPaneOf(p herdr.Pane, w herdr.Workspace, title string) syncPane {
	out := syncPane{id: p.ID, machine: p.Machine, peer: w.Machine, title: title, folder: p.Cwd, agent: p.Agent}
	if out.folder == "" {
		out.folder = w.Folder
	}
	if p.Machine != "" && p.Terminal != "" {
		out.terminal = p.Machine + "/" + path.Base(p.Terminal)
	}
	return out
}

// bdSyncSort asks which board each chat without a card goes to.
func (a *App) bdSyncSort(run int) {
	s := &a.bd.sync
	held, unchecked, asks := syncPlan(s.computers, s.host)
	s.held, s.unchecked, s.step = held, unchecked, bdSyncSorting
	left := len(asks)
	if left == 0 {
		s.step = bdSyncReady
	}
	answers := make([][]syncChat, len(asks))
	for i, ask := range asks {
		st := a.bdOf(ask.computer)
		go func() {
			var out struct {
				Chats  []syncSuggestion `json:"chats"`
				Judged bool             `json:"judged"`
			}
			err := a.bdCall(st, http.MethodPost, bdPath("gather", "suggest"), ask.body, &out)
			a.update(func() {
				if s.run != run {
					return
				}
				if err != nil {
					out.Chats, out.Judged = syncUnsorted(s.computers, ask), false
				}
				answers[i] = syncChats(s.computers, ask, out.Chats)
				s.judged = s.judged && out.Judged
				if left--; left == 0 {
					s.chats, s.step = syncJoin(s.computers, slices.Concat(answers...)), bdSyncReady
				}
			})
		}()
	}
}

func (s *bdSyncState) chat(key string) *syncChat {
	for i := range s.chats {
		if s.chats[i].key == key {
			return &s.chats[i]
		}
	}
	return nil
}

// put moves the chat to dest, or leaves it out.
func (s *bdSyncState) put(key string, dest syncDest, skip bool) {
	if ch := s.chat(key); ch != nil {
		ch.dest, ch.skip, ch.sure = dest, skip, true
	}
	s.moving = ""
}

// bdSyncMake makes the cards, each on its board's computer. The chats of a
// computer that failed stay in the window.
func (a *App) bdSyncMake() {
	s := &a.bd.sync
	to, bodies := syncPicks(s.computers, s.host, s.board, s.chats)
	if s.step != bdSyncReady || len(to) == 0 {
		return
	}
	s.step, s.moving = bdSyncMaking, ""
	run, left, made, failed := s.run, len(to), 0, map[string]bool{}
	for i, id := range to {
		st := a.bdOf(id)
		go func() {
			var out struct {
				Added int    `json:"added"`
				Error string `json:"error"`
			}
			err := a.bdCall(st, http.MethodPost, bdPath("gather"), bodies[i], &out)
			a.update(func() {
				made += out.Added
				msg := out.Error
				if err != nil {
					failed[id] = true
					msg = err.Error()
				}
				if msg != "" {
					a.pushToast(toastError, i18n.T("board.toast.gatherFailed", "Couldn't sync from agents: {{error}}", "error", msg), "")
				}
				a.bdRefreshListOf(st)
				a.bdFetchBoardOf(st)
				if left--; left > 0 {
					return
				}
				if made > 0 {
					a.pushToast(toastSuccess, bdSyncN("board.sync.made", "{{count}} cards made", made), "")
				}
				if s.run != run {
					return
				}
				s.step = bdSyncReady
				s.chats = slices.DeleteFunc(s.chats, func(ch syncChat) bool {
					return !ch.skip && ch.dest != (syncDest{}) && !failed[ch.dest.computer]
				})
				s.open = s.open && len(failed) > 0
			})
		}()
	}
}

// bdSyncN is a line that counts n.
func bdSyncN(key, fallback string, n int, args ...any) string {
	form := "_other"
	if n == 1 {
		form = "_one"
	}
	return i18n.T(key+form, fallback, append([]any{"count", strconv.Itoa(n)}, args...)...)
}

// ---- the window ----

func (a *App) bdSyncDialog(c *ui.Context, p *theme.Palette) {
	s := &a.bd.sync
	closeIt := func() {
		if s.step != bdSyncMaking {
			s.open, s.run = false, s.run+1
		}
	}
	bdDialog(c, p, "bd-sync-dlg", &s.pres, s.open, closeIt, bdSyncW, func() {
		g4DlgHeader(c, p, i18n.T("board.gather", "Sync from agents"), "")
		ui.Column(c.Key("bd-sync-status")).FillWidth().Gap(4.875).Padding(0, sgStep16, sgStep10, sgStep16).Children(func() {
			bdSyncStatus(c, p, s)
		})
		ww, wh := c.Size()
		if s.step >= bdSyncReady {
			// The header, the status lines and the footer stay in view.
			ui.Scroll(c.Key("bd-sync-list")).FillWidth().MaxHeight(max(140, wh*.9-190)).Children(func() {
				a.bdSyncBuckets(c, p, s, min(bdSyncW, ww-26)-2*sgStep16)
			})
		}
		bdSyncFooter(c, p, s, closeIt, a.bdSyncMake)
	})
}

// bdSyncStatus is a line per computer, then what the person should know of
// the suggestions.
func bdSyncStatus(c *ui.Context, p *theme.Palette, s *bdSyncState) {
	line := func(key string, dot, fg ui.Color, spin bool, text string) {
		ui.Row(c.Key(key)).MaxWidthPercent(100).Gap(6.5).AlignItems(ui.Center).Children(func() {
			if spin {
				hdsSpin(ui.Icon(c, hdsILoader2).Size(11, 11).Shrink(0).TextColor(p.MutedForeground))
			} else {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(dot)
			}
			ui.Text(c, text).FontSize(textXs).LineHeight(lhXs).TextColor(fg).MinWidth(0).Shrink(1)
		})
	}
	off := func(name string) {
		line("off:"+name, hdsOrange500, p.Foreground, false, i18n.T("board.sync.unchecked", "{{name}} isn't connected and couldn't be checked", "name", name))
	}
	ui.Row(c.Key("computers")).FillWidth().Wrap().Gap(13).GapY(4.875).Children(func() {
		for _, o := range s.computers {
			switch {
			case !s.looked[o.id]:
				line("on:"+o.id, p.MutedForeground, p.MutedForeground, true, i18n.T("board.sync.checking", "Checking {{name}}…", "name", o.name))
			case !o.checked:
				off(o.name)
			case !o.suggest:
				line("on:"+o.id, p.MutedForeground, p.MutedForeground, false, i18n.T("board.sync.old", "{{name}} checked, but its Alma is too old to take cards", "name", o.name))
			default:
				line("on:"+o.id, p.MutedForeground, p.MutedForeground, false, bdSyncN("board.sync.checked", "{{name}} checked, {{count}} boards", len(o.boards), "name", o.name))
			}
		}
		for _, name := range s.unchecked {
			if !slices.ContainsFunc(s.computers, func(o syncComputer) bool { return o.name == name }) {
				off(name)
			}
		}
	})
	if len(s.unchecked) > 0 {
		g4Xs(c.Key("off-note"), i18n.T("board.sync.uncheckedNote", "A chat may already have a card on a computer that wasn't checked."), p.MutedForeground)
	}
	switch {
	case s.step == bdSyncSorting:
		line("sorting", p.MutedForeground, p.MutedForeground, true, i18n.T("board.sync.sorting", "Finding a board for each chat…"))
	case s.step < bdSyncReady:
	case len(syncOrder(s.computers, s.host)) == 0:
		line("none", hdsOrange500, p.Foreground, false, i18n.T("board.sync.noTarget", "None of these computers can take cards. Update Alma on them."))
	case len(s.chats) == 0:
		line("none", p.MutedForeground, p.Foreground, false, i18n.T("board.sync.nothing", "No new chats to add"))
	case !s.judged:
		line("unjudged", hdsOrange500, p.Foreground, false, i18n.T("board.sync.unjudged", "The tool model didn't answer, so only chats whose folder is a board's were sorted."))
	}
}

func bdSyncFooter(c *ui.Context, p *theme.Palette, s *bdSyncState, cancel, apply func()) {
	n := syncCount(s.chats)
	to, _ := syncPicks(s.computers, s.host, s.board, s.chats)
	g4DlgFooter(c, func() {
		hint := ""
		if _, dragging := ui.DraggedValue[bdSyncDrag](c); s.moving != "" || dragging {
			hint = i18n.T("board.sync.hintMove", "Choose where it goes")
		} else if len(s.chats) > 0 {
			hint = i18n.T("board.sync.hint", "Click or drag a chat to move it")
		}
		g4Xs(c, hint, p.MutedForeground).Grow(1).MinWidth(0).AlignSelf(ui.Center)
		if g4Btn(c.Key("bd-sync-cancel"), p, g4B{v: g4Outline, label: i18n.T("common.cancel", "Cancel"), disabled: s.step == bdSyncMaking}).Clicked() {
			cancel()
		}
		if s.step < bdSyncReady {
			return
		}
		label := bdSyncN("board.sync.make", "Make {{count}} cards", n)
		if n == 0 {
			label = i18n.T("board.sync.reword", "Reword the board's cards")
		}
		busy := s.step == bdSyncMaking
		if g4Btn(c.Key("bd-sync-make"), p, g4B{v: g4Primary, label: label, spin: busy, disabled: s.step != bdSyncReady || len(to) == 0 || n == 0 && !s.hasCards()}).Clicked() {
			apply()
		}
	}).FillWidth()
}

// hasCards reports whether the board it was asked on has a card to word again.
func (s *bdSyncState) hasCards() bool {
	c := syncByID(s.computers, s.host)
	return c != nil && slices.ContainsFunc(c.boards, func(b syncBoard) bool { return b.id == s.board && len(b.cards) > 0 })
}

// bdSyncBucket is a place chats are in. fits says which it takes, nil for one
// that takes none.
type bdSyncBucket struct {
	key, title, on string
	dest           syncDest
	skip           bool
	fits           func(key string) bool
	chats          []syncChat
	held           bool
}

// bdSyncBuckets lays the buckets out in rows of as many as width has room for.
func (a *App) bdSyncBuckets(c *ui.Context, p *theme.Palette, s *bdSyncState, width float32) {
	moving := s.moving
	if d, ok := ui.DraggedValue[bdSyncDrag](c); ok {
		moving = d.key
	}
	buckets := s.buckets(moving)
	cols := max(1, int((width+bdSyncGap)/(bdSyncBucketW+bdSyncGap)))
	w := (width - float32(cols-1)*bdSyncGap) / float32(cols)
	ui.Column(c.Key("bd-sync-grid")).FillWidth().Gap(bdSyncGap).Padding(1, sgStep16, 1, sgStep16).Children(func() {
		for i, row := range slices.Collect(slices.Chunk(buckets, cols)) {
			ui.Row(c.Key("row" + strconv.Itoa(i))).FillWidth().Gap(bdSyncGap).AlignItems(ui.Stretch).Children(func() {
				for j := range row {
					bdSyncBucketView(c, p, s, &row[j], moving, w)
				}
			})
		}
	})
}

// buckets is what the window shows: the chats that need the person first,
// the boards, the new ones, the chats that have a card, and the ones left
// out. The new board that the chat being moved could have comes last, so no
// bucket shifts under the pointer.
func (s *bdSyncState) buckets(moving string) []bdSyncBucket {
	in := func(want func(*syncChat) bool) (out []syncChat) {
		for i := range s.chats {
			if want(&s.chats[i]) {
				out = append(out, s.chats[i])
			}
		}
		return out
	}
	at := func(d syncDest) bdSyncBucket {
		return bdSyncBucket{
			key: d.computer + "|" + d.board + "|" + strings.ToLower(d.fresh), dest: d,
			fits:  func(key string) bool { return syncFits(s.computers, key, d) },
			chats: in(func(ch *syncChat) bool { return !ch.skip && ch.dest.same(d) }),
		}
	}
	order := syncOrder(s.computers, s.host)
	on := func(d syncDest) string {
		if len(order) < 2 {
			return ""
		}
		return syncByID(s.computers, d.computer).name
	}
	fresh := func(d syncDest) bdSyncBucket {
		b := at(d)
		b.title, b.on = i18n.T("board.sync.newBoard", "New board “{{name}}”", "name", d.fresh), on(d)
		return b
	}
	var out []bdSyncBucket
	if open := in(func(ch *syncChat) bool { return !ch.skip && ch.dest == (syncDest{}) }); len(open) > 0 {
		out = append(out, bdSyncBucket{key: "open", title: i18n.T("board.sync.choose", "Needs a board"), chats: open})
	}
	for _, o := range order {
		for _, bd := range o.boards {
			b := at(syncDest{computer: o.id, board: bd.id})
			b.title, b.on = bd.name, on(b.dest)
			out = append(out, b)
		}
	}
	var made []syncDest
	for i := range s.chats {
		if ch := &s.chats[i]; !ch.skip && ch.dest.fresh != "" && !slices.ContainsFunc(made, ch.dest.same) {
			made = append(made, ch.dest)
			out = append(out, fresh(ch.dest))
		}
	}
	if len(s.held) > 0 {
		out = append(out, bdSyncBucket{key: "held", title: i18n.T("board.sync.held", "Already on a card"), held: true})
	}
	if len(s.chats) > 0 {
		out = append(out, bdSyncBucket{key: "skip", title: i18n.T("board.sync.skip", "Leave out"), skip: true,
			fits: func(string) bool { return true }, chats: in(func(ch *syncChat) bool { return ch.skip })})
	}
	if ch := s.chat(moving); ch != nil {
		if d := syncFresh(s.computers, s.host, ch); d.fresh != "" && !slices.ContainsFunc(made, d.same) {
			out = append(out, fresh(d))
		}
	}
	return out
}

func (b *bdSyncBucket) has(key string) bool {
	return slices.ContainsFunc(b.chats, func(ch syncChat) bool { return ch.key == key })
}

// bdSyncBucketView is one bucket. While a chat is being moved, each that can
// take it is a button outlined as one, its chats part of it.
func bdSyncBucketView(c *ui.Context, p *theme.Palette, s *bdSyncState, b *bdSyncBucket, moving string, w float32) {
	target := moving != "" && b.fits != nil && b.fits(moving) && !b.has(moving)
	kind := ui.Box
	if target {
		kind = ui.ButtonBase
	}
	el := kind(c.Key(b.key)).Column().Width(w).Shrink(0).AlignItems(ui.Stretch).Justify(ui.Start).Gap(6.5).Padding(8, 6.5, 6.5, 6.5).Radius(10)
	bg, edge := p.Foreground.Alpha(0.045), p.Foreground.Alpha(0)
	if p.Dark {
		bg = p.Foreground.Alpha(0.035)
	}
	if b.fits != nil {
		// Read on every frame: the drop comes once the drag is over.
		if d, ok := ui.Drop[bdSyncDrag](el); ok && b.fits(d.key) {
			s.put(d.key, b.dest, b.skip)
			c.Invalidate()
		}
	}
	if target {
		el.Label(i18n.T("board.sync.moveTo", "Move to {{name}}", "name", b.title))
		edge = p.Foreground.Alpha(.45)
		if _, over := ui.DragOver[bdSyncDrag](el); over || el.Hovered() {
			bg, edge = p.Foreground.Alpha(0.07), p.Foreground.Alpha(.8)
		}
		if el.Clicked() {
			s.put(moving, b.dest, b.skip)
			c.Invalidate()
		}
	}
	el.Background(bg).Border(1, edge).Transition(colorFade(120 * time.Millisecond))
	el.Children(func() {
		ui.Column(c).FillWidth().Padding(0, 4.875).Children(func() {
			ui.Text(c, b.title).FontSize(textSm).LineHeight(lhSm).FontWeight(600).TextColor(p.Foreground.Alpha(.85)).TextAlign(ui.Start).MaxLines(2)
			if b.on != "" {
				ui.Text(c, b.on).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground).TextAlign(ui.Start).SingleLine()
			}
		})
		for i := range b.chats {
			bdSyncChip(c, p, s, &b.chats[i], target)
		}
		if b.held {
			bdSyncHeldChips(c, p, s)
		}
	})
}

// bdSyncTile is a chat in a bucket: its title over one more line.
func bdSyncTile(c *ui.Context, p *theme.Palette, el ui.Element, fg ui.Color, title, sub string) {
	bg, edge := ui.Hex("#ffffff"), p.Border.Alpha(.8)
	if p.Dark {
		bg, edge = p.Foreground.Alpha(.06), p.Foreground.Alpha(.07)
	}
	el.Column().FillWidth().Shrink(0).AlignItems(ui.Stretch).Padding(6.5, 8.125).Radius(7).Background(bg).Border(1, edge).Children(func() {
		ui.Text(c, title).FontSize(textSm).LineHeight(lhSm).TextColor(fg).TextAlign(ui.Start).MaxLines(5).Ellipsis("…")
		ui.Text(c, sub).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground).TextAlign(ui.Start).MaxLines(2).Ellipsis("…")
	})
}

func bdSyncChip(c *ui.Context, p *theme.Palette, s *bdSyncState, ch *syncChat, inTarget bool) {
	title, sub := ch.title, ch.computer
	if ch.empty {
		title = i18n.T("board.sync.empty", "Empty chat")
	}
	if !ch.sure && !ch.skip && ch.dest != (syncDest{}) {
		sub += " · " + i18n.T("board.sync.unsure", "not sure")
	}
	key := c.Key("chat:" + ch.key)
	if inTarget {
		bdSyncTile(c, p, ui.Box(key), p.Foreground, title, sub)
		return
	}
	el := ui.ButtonBase(key).Label(title)
	bdSyncTile(c, p, el, p.Foreground, title, sub)
	if s.step != bdSyncReady {
		return
	}
	el.Drag(bdSyncDrag{ch.key})
	switch {
	case el.Dragging():
		el.Opacity(.35)
	case s.moving == ch.key:
		el.Border(1.5, p.Foreground)
	case el.Hovered():
		el.Border(1, p.Foreground.Alpha(.3))
	}
	if el.Clicked() {
		if s.moving == ch.key {
			s.moving = ""
		} else {
			s.moving = ch.key
		}
		c.Invalidate()
	}
}

// bdSyncHeldChips is the chats that have a card and where, a few until asked
// for the rest: they are only there to be told apart from the new ones.
func bdSyncHeldChips(c *ui.Context, p *theme.Palette, s *bdSyncState) {
	shown := s.held
	if !s.heldAll && len(shown) > bdSyncHeldMax+1 {
		shown = shown[:bdSyncHeldMax]
	}
	for i, h := range shown {
		bdSyncTile(c, p, ui.Box(c.Key("held"+strconv.Itoa(i))), p.MutedForeground, h.title,
			i18n.T("board.sync.heldOn", "{{board}} on {{computer}}", "board", h.board, "computer", h.computer))
	}
	if n := len(s.held) - len(shown); n > 0 {
		if g4Btn(c.Key("held-more"), p, g4B{v: g4Ghost, sm: true, label: i18n.T("herdr.host.moreChats", "{{count}} more", "count", strconv.Itoa(n))}).Clicked() {
			s.heldAll = true
		}
	}
}
