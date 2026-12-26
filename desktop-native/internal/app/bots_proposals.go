package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

const botProposalCardMaxH = 240

func botProposalAvatar(c *ui.Context, p *theme.Palette, prop *api.BotProposal, size float32) {
	var av *string
	if strings.TrimSpace(prop.Input.Avatar) != "" {
		av = &prop.Input.Avatar
	}
	botAvatar(c.Key("av"), p, av, "", prop.Input.Name, size, false)
}

// botProposalRows lists proposed bots, each with its reason, Approve and
// Dismiss.
func (a *App) botProposalRows(c *ui.Context, p *theme.Palette, list []api.BotProposal) {
	T := i18n.T
	d6Divided(c, p, len(list), func(i int, first bool) {
		prop := &list[i]
		row := ui.Row(c.Key("prop-"+prop.ID)).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Padding(8, 0)
		if !first {
			row.BorderWidth(1, 0, 0, 0).BorderColor(p.Border)
		}
		row.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Grow(1).MinWidth(0).Children(func() {
				botProposalAvatar(c, p, prop, 26)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					d6Sm(c, p, prop.Input.Name)
					d6Xs(c, p, prop.Reason)
				})
			})
			ui.Row(c).Gap(6).Shrink(0).Children(func() {
				if d6SmButton(c.Key("prop-ok-"+prop.ID), p, btnPrimary, T("settings.bots.approve", "Approve"), a.bots.deciding).Clicked() {
					a.botsDecideProposal(prop.ID, "approve")
				}
				if d6SmButton(c.Key("prop-no-"+prop.ID), p, btnOutline, T("settings.bots.dismiss", "Dismiss"), a.bots.deciding).Clicked() {
					a.botsDecideProposal(prop.ID, "deny")
				}
			})
		})
	})
}

// botProposalCard is the bots proposed in this chat, above its composer.
func (a *App) botProposalCard(c *ui.Context, p *theme.Palette, ts *threadState) {
	var list []api.BotProposal
	for _, prop := range a.bots.proposals {
		if prop.SourceThreadID == ts.id {
			list = append(list, prop)
		}
	}
	if len(list) == 0 {
		return
	}
	ui.Column(c.Key("bot-proposals")).Padding(0, 0, 10, 0).Children(func() {
		ui.Column(c).Radius(mgCardRadius).Border(1, p.Border).Background(p.Card).Padding(12, 14, 6, 14).Children(func() {
			d6H3(c, p, i18n.T("settings.bots.proposals", "Pending bot proposals"))
			ui.Scroll(c).MaxHeight(botProposalCardMaxH).Children(func() { a.botProposalRows(c, p, list) })
		})
	})
}

// sbBotProposals lists the proposed bots over the sidebar's bots; a click
// opens where one is answered.
func (a *App) sbBotProposals(c *ui.Context, p *theme.Palette) {
	for i := range a.bots.proposals {
		prop := &a.bots.proposals[i]
		row := a.sbBotsRow(c, p, "sb-prop-"+prop.ID, prop.Input.Name, false)
		if row.Clicked() {
			a.botsOpenProposal(prop)
		}
		row.Children(func() {
			botProposalAvatar(c, p, prop, 16)
			sbBotsRowText(c, p, prop.Input.Name, false)
			ui.Text(c, i18n.T("chat.permission.awaitingApproval", "Awaiting approval")).FontSize(mgTextSub).LineHeight(1.4).TextColor(d6Amber(p)).Shrink(0)
		})
	}
}

// botsOpenProposal opens the chat a proposal was made in, or Settings →
// Bots when that chat is gone.
func (a *App) botsOpenProposal(prop *api.BotProposal) {
	if prop.SourceThreadID == "" {
		a.showSettings("bots", "")
		return
	}
	a.td.on = false // Today stands in place of Alma's own chat and its composer
	a.navigate(prop.SourceThreadID)
}

func (a *App) botsDecideProposal(proposalID, decision string) {
	client := a.client
	if client == nil || a.bots.deciding {
		return
	}
	a.bots.deciding = true
	go func() {
		err := client.DecideBotProposal(a.ctx, proposalID, decision)
		a.update(func() {
			a.bots.deciding = false
			a.botsChanged()
			if err != nil {
				a.showError(err.Error())
				return
			}
			a.bots.proposals = slices.DeleteFunc(slices.Clone(a.bots.proposals), func(prop api.BotProposal) bool { return prop.ID == proposalID })
			a.sbTouch()
			if decision == "approve" {
				a.showSuccess(i18n.T("settings.bots.msgProposalApproved", "Proposal approved"), "")
			} else {
				a.showSuccess(i18n.T("settings.bots.msgProposalDismissed", "Proposal dismissed"), "")
			}
		})
	}()
}
