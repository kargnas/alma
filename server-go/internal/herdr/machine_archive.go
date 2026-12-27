package herdr

// Archiving a chat that lives on another of hc's machines: the Alma there
// archives it, on its own list, so it opens again on that computer. It is
// asked through machine.exec with one curl line that a POSIX shell and
// Windows' cmd read the same way.

import (
	"errors"
	"strconv"
	"strings"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/lazyre"
)

const (
	machineAlmaLookS    = 8
	machineAlmaArchiveS = 25
)

var hcTerminalID = lazyre.New(`^[A-Za-z0-9_-]+$`)

// MachineAlmaLine is the line that posts body to route of the Alma on the
// computer it runs on. body holds no character a shell reads in double
// quotes but the quotes themselves.
func MachineAlmaLine(route string, body *jsonx.Object, timeoutS int) string {
	return `curl -s --noproxy "*" -m ` + strconv.Itoa(timeoutS) + ` -H "Content-Type: application/json" -d "` +
		strings.ReplaceAll(jsonx.MarshalString(body), `"`, `\"`) + `" http://127.0.0.1:23001` + route
}

// askMachineAlma posts body to the Alma on machine: its answer (nil when it
// isn't JSON), or why there was none.
func (r *Runtime) askMachineAlma(machine, route string, body *jsonx.Object, timeoutS int) (*jsonx.Object, error) {
	exec := r.Router.machineExec()
	if exec == nil {
		return nil, errors.New("herdr-core is not running")
	}
	res, err := exec(machine, MachineAlmaLine(route, body, timeoutS), timeoutS+2)
	if err != nil {
		return nil, errors.New(machine + " can't be reached (" + err.Error() + ")")
	}
	if res.Code != 0 {
		return nil, errors.New("Alma on " + machine + " didn't answer. Open it there and try again")
	}
	v, _ := jsonx.Parse(res.Stdout)
	return objOf(v), nil
}

// machineAlmaRefusal is why answer isn't the wanted object at key ("" when
// it is there).
func machineAlmaRefusal(machine string, answer *jsonx.Object, key ...string) string {
	if msg, _ := routeField(answer, "error", "message").(string); msg != "" {
		return machine + " says: " + msg
	}
	if objOf(routeField(answer, key...)) == nil {
		return "Alma on " + machine + " can't archive chats for other computers. Update it there"
	}
	return ""
}

// archiveOnMachine archives the chat at address (box/t7) on the computer it
// lives on. The Alma there is first asked for the chat: one that shows
// another folder under that id runs on another herdr-core (another user's,
// say), and would close somebody else's chat.
func (r *Runtime) archiveOnMachine(paneID, address string) (*jsonx.Object, error) {
	machine := MachineOf(address)
	id := address[len(machine)+1:]
	staysOpen := func(why string) error {
		return &RPCError{Code: "other_computer", Message: "The chat stays open: " + why + "."}
	}
	if !hcTerminalID.MatchString(id) {
		return nil, staysOpen("its address on " + machine + " can't be read")
	}
	here, err := r.Calls.Call("pane.get", obj("pane_id", paneID), archiveCallTimeout)
	if err != nil {
		return nil, err
	}
	there, err := r.askMachineAlma(machine, "/api/herdr/rpc", obj("method", "pane.get", "params", obj("pane_id", coreID(id))), machineAlmaLookS)
	if err != nil {
		return nil, staysOpen(err.Error())
	}
	if why := machineAlmaRefusal(machine, there, "result", "pane"); why != "" {
		return nil, staysOpen(why)
	}
	if !jsSame(routeField(there, "result", "pane", "cwd"), routeField(here, "pane", "cwd")) {
		return nil, staysOpen("Alma on " + machine + " shows another chat in its place")
	}
	answer, err := r.askMachineAlma(machine, "/api/herdr/archive", obj("pane", coreID(id)), machineAlmaArchiveS)
	if err != nil {
		return nil, &RPCError{Code: "other_computer", Message: machine + " didn't confirm that the chat was archived. If it left the list, it is in the past chats there."}
	}
	if why := machineAlmaRefusal(machine, answer, "chat"); why != "" {
		return nil, staysOpen(why)
	}
	r.Use.ForgetUse(paneID)
	r.Hub.Kick()
	return objOf(answer.Val("chat")), nil
}
