package herdr

import (
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// lookedMachine is a machine whose last look saw these Claude sessions.
type lookedMachine struct {
	SessionMachine
	claude *ordMap[float64, ClaudeRemoteSession]
}

func (m lookedMachine) ClaudeSession(pid float64) (ClaudeRemoteSession, bool) {
	return m.claude.Get(pid)
}

// A Claude whose terminal title is off tells hc nothing, and its transcript
// is on its own computer's disk: its chats all looked idle from the others,
// and Sync from agents put working ones in Review.
func TestRemoteClaudeStatus(t *testing.T) {
	now := 10_000_000.0
	look := func(file string) lookedMachine {
		text := "now 10060\nhome /Users/me\nC\t7\t/Users/me/.claude\t" + file + "\n" // a minute ahead of this clock
		return lookedMachine{claude: ParseLook(text, "box", now, nil).Claude}
	}
	session := func(status, at string) string {
		return `{"sessionId":"185a3614-4416-432d-b3cd-6afaf877e5ab","status":"` + status + `","statusUpdatedAt":` + at + `}`
	}
	screen := ""
	var machine lookedMachine
	var s *CoreStatus
	cc := NewCoreClaude(CoreClaudeDeps{Home: t.TempDir(), Now: func() float64 { return now }})
	s = NewCoreStatus(CoreStatusDeps{
		Claude: cc,
		Sessions: NewCoreSessions(CoreSessionsDeps{
			Claude:   cc,
			Machines: func() []NamedMachine { return []NamedMachine{{Name: "box", Machine: machine}} },
			Now:      func() float64 { return now },
		}),
		ReadScreen: func(string) { screen = "asked" },
		Now:        func() float64 { return now },
	})
	infer := func(m lookedMachine, reported string) (string, any) {
		machine = m
		term := jobj(t, `{"address":"box/t1","state":"live","pid":1,"foreground":{"pid":7,"argv":["claude"]},"status":`+reported+`}`)
		s.InferStatus([]*jsonx.Object{term})
		state, _ := strAt(objOf(term.Val("status")), "state")
		return state, term.Val("status_ms")
	}
	check := func(what string, m lookedMachine, reported, want string, since any) {
		t.Helper()
		if got, ms := infer(m, reported); got != want || ms != since {
			t.Errorf("%s: %q since %v, want %q since %v", what, got, ms, want, since)
		}
	}
	check("ended before Alma watched", look(session("idle", "10059000")), "null", "idle", now)
	now += 1_000
	check("at work", look(session("busy", "10061000")), "null", "working", now)
	if screen == "" {
		t.Error("a working one's screen wasn't read for a question")
	}
	since := now
	now += 1_000
	check("still at work", look(session("busy", "10061000")), "null", "working", since)
	s.ScreenRead("box/t1", " Do you want to proceed?\n ❯ 1. Yes\n   2. No\n")
	check("waits on the person", look(session("busy", "10061000")), "null", "blocked", now)
	now += 1_000
	check("ended while Alma watched", look(session("idle", "10062500")), "null", "done", now)
	check("one hc reports", look(session("busy", "10061000")), `{"state":"idle"}`, "idle", nil)
	check("one that says nothing", look(`{"sessionId":"185a3614-4416-432d-b3cd-6afaf877e5ab"}`), "null", "", nil)
}

// hc on Windows can name the shell while an agent works in it: seen from
// another computer, that chat was a shell without an agent.
func TestAgentAtWorkInARemoteWindowsShell(t *testing.T) {
	s := NewCoreStatus(CoreStatusDeps{Claude: NewCoreClaude(CoreClaudeDeps{Home: t.TempDir()})})
	for _, c := range []struct {
		address, shell, state string
		kept                  bool
	}{
		{"pc/t4", "powershell.exe", "working", true},
		{"pc/t4", "powershell.exe", "blocked", true},
		{"pc/t4", "powershell.exe", "done", false}, // it may have left
		{"mac/t4", "zsh", "working", false},        // hc names what runs there
		{"t4", "powershell.exe", "working", false}, // this computer's process list tells
	} {
		term := jobj(t, `{"address":"`+c.address+`","state":"live","pid":5,"foreground":{"pid":5,"name":"`+c.shell+`","argv":["`+c.shell+`"]},"status":{"app":"claude-code","state":"`+c.state+`"}}`)
		s.DropLeftStatus([]*jsonx.Object{term})
		if got := CoreAgentOf(term) == "claude"; got != c.kept {
			t.Errorf("%s in %s, %s: agent kept %v, want %v", c.address, c.shell, c.state, got, c.kept)
		}
	}
}
