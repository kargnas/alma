package app

import (
	"slices"

	"github.com/yetone/alma/desktop-native/internal/herdr"
)

// Boards under All computers (hds_allhosts.go): a board still lives on one
// computer, but the sidebar's entry counts every computer's and the
// switcher lists them all, a section each. Picking one selects its
// computer, as opening a chat's row does, so the page and its dialogs work
// on that computer's Alma.

// bdComputer is a computer whose boards are listed; its name is "" while
// the sidebar shows one computer.
type bdComputer struct {
	name string
	st   *bdState
}

// bdComputers is every computer under All computers, else the shown one.
func (a *App) bdComputers(sel hdsSel) []bdComputer {
	if !a.hdsAllHostsOn(sel) {
		return []bdComputer{{st: a.bdSt()}}
	}
	var out []bdComputer
	for i := range sel.Hosts.Hosts {
		h := &sel.Hosts.Hosts[i]
		st := a.bdOf(h.ID)
		if !st.probed {
			a.bdProbeOf(st)
		}
		out = append(out, bdComputer{hdsHostName(h), st})
	}
	return out
}

// bdListed reports whether host's boards are on screen: the shown
// computer's, or any computer's under All computers.
func (a *App) bdListed(host string) bool {
	if a.bdSt().host == host {
		return true
	}
	sel := a.hdsSelected()
	return a.hdsAllHostsOn(sel) && slices.ContainsFunc(sel.Hosts.Hosts, func(h herdr.Host) bool { return h.ID == host })
}

// bdGoHost shows host's boards, its computer selected.
func (a *App) bdGoHost(host string) {
	if a.bdSt().host == host {
		return
	}
	a.hds.reg.Select(host)
	a.rcFollow(host)
	a.bdFetchBoardOf(a.bdUse(host))
}
