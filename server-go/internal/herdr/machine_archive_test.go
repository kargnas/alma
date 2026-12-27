package herdr

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/router"
	"github.com/yetone/alma/server-go/internal/routetest"
)

// farCore is herdr-core with a chat on the machine box, whose Alma answers
// as look and archive say.
type farCore struct {
	look, archive func() (MachineResult, error)
	asked         []string
}

func (f *farCore) HasAgent(string) bool { return false }

func (f *farCore) Call(method string, _ *jsonx.Object, _ time.Duration) (any, error) {
	if method != "pane.get" {
		return nil, errors.New("asked to " + method)
	}
	return obj("pane", obj("cwd", "/code/app")), nil
}

func (f *farCore) MachineExec() MachineExec {
	return func(machine, line string, _ int) (MachineResult, error) {
		f.asked = append(f.asked, machine+" "+line[strings.LastIndex(line, "/api/"):])
		if strings.HasSuffix(line, "/api/herdr/archive") {
			return f.archive()
		}
		return f.look()
	}
}

func farSays(code int, out string) func() (MachineResult, error) {
	return func() (MachineResult, error) { return MachineResult{Code: code, Stdout: []byte(out)}, nil }
}

func farGone() (MachineResult, error) {
	return MachineResult{}, errors.New("not connected")
}

func TestArchiveOnAnotherComputer(t *testing.T) {
	const (
		look     = "box /api/herdr/rpc"
		archive  = "box /api/herdr/archive"
		sameChat = `{"result":{"pane":{"pane_id":"hc:t7","cwd":"/code/app"}}}`
		tooOld   = `{"error":{"code":"other_computer","message":"The chat stays open: Alma on box can't archive chats for other computers. Update it there."}}`
	)
	never := func() (MachineResult, error) {
		t.Error("asked to archive")
		return MachineResult{}, nil
	}
	for _, c := range []struct {
		name, pane    string
		look, archive func() (MachineResult, error)
		want          string
		asked         []string
	}{
		{"archived there", "hc:box/t7", farSays(0, sameChat), farSays(0, `{"chat":{"id":"a-1","agent":"claude","session":"sess-1"}}`),
			`{"chat":{"id":"a-1","agent":"claude","session":"sess-1"}}`, []string{look, archive}},
		{"asleep there, a shell here", "hc:box/t8", farSays(0, sameChat), farSays(0, `{"chat":{"id":"a-2"}}`),
			`{"chat":{"id":"a-2"}}`, []string{look, archive}},
		{"not connected", "hc:box/t7", farGone, never,
			`{"error":{"code":"other_computer","message":"The chat stays open: box can't be reached (not connected)."}}`, []string{look}},
		{"Alma not running", "hc:box/t7", farSays(7, ""), never,
			`{"error":{"code":"other_computer","message":"The chat stays open: Alma on box didn't answer. Open it there and try again."}}`, []string{look}},
		{"another chat under that id", "hc:box/t7", farSays(0, `{"result":{"pane":{"cwd":"/home/someone"}}}`), never,
			`{"error":{"code":"other_computer","message":"The chat stays open: Alma on box shows another chat in its place."}}`, []string{look}},
		{"no such chat there", "hc:box/t7", farSays(0, `{"error":{"code":"pane_not_found","message":"pane hc:t7 has ended"}}`), never,
			`{"error":{"code":"other_computer","message":"The chat stays open: box says: pane hc:t7 has ended."}}`, []string{look}},
		{"an Alma without the archive", "hc:box/t7", farSays(0, sameChat), farSays(0, "<pre>Cannot POST /api/herdr/archive</pre>"), tooOld, []string{look, archive}},
		{"refused there", "hc:box/t7", farSays(0, sameChat), farSays(0, `{"error":{"code":"no_agent_session","message":"the agent has no session to open again"}}`),
			`{"error":{"code":"other_computer","message":"The chat stays open: box says: the agent has no session to open again."}}`, []string{look, archive}},
		{"cut off while archiving", "hc:box/t7", farSays(0, sameChat), farGone,
			`{"error":{"code":"other_computer","message":"box didn't confirm that the chat was archived. If it left the list, it is in the past chats there."}}`, []string{look, archive}},
		{"an address no shell should see", `hc:box/t7\";x`, never, never,
			`{"error":{"code":"other_computer","message":"The chat stays open: its address on box can't be read."}}`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			pane := func(id, agent string) string {
				return `{"pane_id":` + jsonx.MarshalString(id) + `,"tab_id":` + jsonx.MarshalString(id) + `,"workspace_id":"w1","agent":` + agent + `,"cwd":"/code/app"}`
			}
			snap := jobj(t, `{"workspaces":[{"workspace_id":"w1","label":"app"}],"tabs":[],"panes":[`+
				pane("hc:box/t7", `"claude"`)+`,`+pane("hc:box/t8", `null`)+`,`+pane(`hc:box/t7\";x`, `"claude"`)+`]}`)
			r, b := routeRuntime(t, dir, t.TempDir(), snap, func(int) {})
			far := &farCore{look: c.look, archive: c.archive}
			r.Router.Core = far
			reg := router.New("")
			(&Service{DataDir: dir, Hub: newHub().hub, Runtime: r}).Register(reg)

			wantJSON(t, routetest.Obj(t, reg, "POST", "/api/herdr/archive", `{"pane":`+jsonx.MarshalString(c.pane)+`}`, 200), c.want)
			if got, want := strings.Join(far.asked, "\n"), strings.Join(c.asked, "\n"); got != want {
				t.Errorf("asked %q, want %q", got, want)
			}
			if calls := b.calls(); strings.Contains(calls, "close") {
				t.Errorf("closed from here: %s", calls)
			}
			if n := r.Archive.Count(); n != 0 {
				t.Errorf("%d chats on this computer's list", n)
			}
		})
	}
}

func TestArchiveOnAnotherComputerNeedsHerdrCore(t *testing.T) {
	r := &Runtime{Router: &CallRouter{}}
	if _, err := r.askMachineAlma("box", "/x", obj(), 1); err == nil || err.Error() != "herdr-core is not running" {
		t.Fatal(err)
	}
}

// The line reaches curl whole through a real shell: the JSON as one argument.
func TestMachineAlmaLineInAShell(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", MachineAlmaLine("/api/herdr/archive", obj("pane", "hc:t7"), 25))
	cmd.Env = []string{"PATH=" + bin}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "-s\n--noproxy\n*\n-m\n25\n-H\nContent-Type: application/json\n-d\n{\"pane\":\"hc:t7\"}\nhttp://127.0.0.1:23001/api/herdr/archive\n"
	if string(out) != want {
		t.Fatalf("curl got\n%s", out)
	}
}

func TestMachineArchiveMirrorsNode(t *testing.T) {
	src := readNodeSource(t, "machine-archive.ts")
	for _, line := range []string{
		"`curl -s --noproxy \"*\" -m ${timeoutS} -H \"Content-Type: application/json\" -d \"${JSON.stringify(body).replace(/\"/g, '\\\\\"')}\" http://127.0.0.1:23001${route}`",
		"`The chat stays open: ${why}.`",
		"`${machine} says: ${answer.error.message}`",
		"`Alma on ${machine} can't archive chats for other computers. Update it there`",
		"`Alma on ${machine} didn't answer. Open it there and try again`",
		"`Alma on ${machine} shows another chat in its place`",
		"`${machine} didn't confirm that the chat was archived. If it left the list, it is in the past chats there.`",
	} {
		if !strings.Contains(src, line) {
			t.Errorf("machine-archive.ts no longer has %q", line)
		}
	}
}
