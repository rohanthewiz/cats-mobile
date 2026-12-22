package catsapp

import (
	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// agentsScreen is the roster: every agent across every workspace, grouped by
// what needs attention and, within a group, longest-waiting first. This is
// the product; the other tabs exist so this one has somewhere to go.
//
// Below the agents go the plugin panes, split the way the desktop sidebar
// splits them (Session.SplitPlugins):
//
//	NEEDS YOU / WORKING / IDLE   the roster, by state
//	AGENT PLUGINS                plugins whose manifest says type "agent"
//	PLUGINS                      every other plugin pane (editors, backlogs…)
//
// Agent plugins get a heading of their own rather than trailing the last
// state group, as they do on the desktop: here every run of rows sits under a
// state heading, so a headless block after IDLE would read as idle agents,
// and a plugin has no state to claim. The PLUGINS section is drawn only when
// there is something in it, as on the desktop: most sessions run no plugin,
// and an always-empty heading is clutter.
//
// The ordering is Session.Roster's (a product decision recorded there); this
// screen only draws the section breaks where the state changes. It reads
// the session on every pass rather than subscribing: every message triggers
// a render through the connection's notify, so the roster is never more than
// one pass behind the wire.
func agentsScreen(ctx *core.Context) core.View {
	services := Get()
	conn := services.Conn

	var (
		roster                []wire.AgentItem
		agentPlugs, toolPlugs []wire.PluginPane
		title                 string
		// wsLabels maps each workspace id on screen to its display name.
		// It is resolved here, under the session lock, because the rows are
		// built after the lock is released and must not read the session.
		wsLabels = map[string]string{}
	)
	conn.Read(func(s *catsclient.Session) {
		roster = s.Roster()
		agentPlugs, toolPlugs = s.SplitPlugins()
		title = s.AppTitle
		for _, item := range roster {
			wsLabels[item.Workspace] = s.WorkspaceLabel(item.Workspace)
		}
		for _, plugs := range [][]wire.PluginPane{agentPlugs, toolPlugs} {
			for _, p := range plugs {
				wsLabels[p.Workspace] = s.WorkspaceLabel(p.Workspace)
			}
		}
	})
	if title == "" {
		title = "Agents"
	}
	// The pane on screen beside the roster, when unfolded, so its row can
	// say so. Folded, an open pane covers the roster and this is unseen.
	open, _ := services.OpenedPane()

	// Drawn only when it leads somewhere: an older desk has no grid to give a
	// phone, and one with no agents has nothing to put on it.
	var gridButton core.View
	if len(roster) > 0 && conn.HasCap(wire.CapViewerGrid) {
		gridButton = gridAction(ctx, services.OpenGrid)
	}
	header := screenHeader(ctx, title, gridButton)
	if len(roster) == 0 && len(agentPlugs) == 0 && len(toolPlugs) == 0 {
		return scrollColumn(ctx, header, emptyNote(ctx, rosterEmptyText(conn.Info().Status)))
	}

	items := make([]core.PropsAndChildren, 0, (len(roster)+len(agentPlugs)+len(toolPlugs))*2)
	// The agents half says "none" only when neither detected agents nor
	// agent plugins are running, the same test the desktop's AGENTS section
	// uses. Tool plugins alone still leave it empty: a backlog open in a pane
	// is not an agent, and the note is what tells the user so.
	if len(roster) == 0 && len(agentPlugs) == 0 {
		items = append(items, emptyNote(ctx, rosterEmptyText(conn.Info().Status)))
	}
	lastState := ""
	for _, item := range roster {
		if item.State != lastState {
			items = append(items, sectionHeader(ctx, stateGroupTitle(item.State)))
			lastState = item.State
		}
		items = append(items, agentRow(ctx, conn, item, wsLabels[item.Workspace], open.Pub))
	}
	if len(agentPlugs) > 0 {
		items = append(items, sectionHeader(ctx, "AGENT PLUGINS"))
		items = appendPluginBlocks(ctx, items, agentPlugs, wsLabels, open.Pub)
	}
	if len(toolPlugs) > 0 {
		items = append(items, sectionHeader(ctx, "PLUGINS"))
		items = appendPluginBlocks(ctx, items, toolPlugs, wsLabels, open.Pub)
	}
	items = append(items, core.Spacer(24))
	return scrollColumn(ctx, header, items...)
}

// appendPluginBlocks appends one row per plugin pane, with a hairline wherever
// the plugin id changes, so two panes of the same plugin read as one block and
// a different plugin starts a new one. The rollup arrives grouped by plugin
// id and SplitPlugins keeps that order, so the cut is a single walk comparing
// each row with the one before it — no sorting or map here.
//
// The rule goes only between blocks, not under the last one as on the
// desktop: there the rule closes a block against whatever sidebar section
// follows, while here the next thing is a section heading or the end of the
// scroll, both of which already end the block.
func appendPluginBlocks(ctx *core.Context, items []core.PropsAndChildren, plugs []wire.PluginPane, wsLabels map[string]string, openPub string) []core.PropsAndChildren {
	for i, p := range plugs {
		if i > 0 && p.Plugin != plugs[i-1].Plugin {
			items = append(items, comps.Separator{})
		}
		items = append(items, pluginRow(ctx, p, wsLabels[p.Workspace], openPub))
	}
	return items
}

// pluginRow is one plugin-pane line: the plugin's short name, then the
// pane's live terminal title and workspace name, with the plugin's type
// where an agent row has its state badge. Tap opens the pane, as on an agent
// row: "take me to it" is the same job.
//
// The terminal title leads the subtitle because it is the plugin's one
// channel to the user (cats-todo puts its open count there, an editor the
// file it has open); the workspace name is how to find it.
//
// The pane handle (e.g. "w17:pJ") is not shown: it already embeds the
// workspace id, so printing it beside the workspace repeated the same code
// twice and told the user nothing a name doesn't tell them better.
//
// openPub is the pane on screen beside the roster (unfolded), which tints its
// row; "" for none.
//
// There is no state badge and no age. A plugin is a program, not something
// taking turns, so it is never idle, working or blocked, and the server sends
// no instant for it. Drawing "Unknown" there would make every plugin row look
// like a broken agent; the type badge says what the row actually knows.
func pluginRow(ctx *core.Context, p wire.PluginPane, wsLabel, openPub string) core.View {
	pane, pub := p.Pane, p.Pub
	subtitle := joinNonEmpty(bullet, p.Title, wsLabel, flagText(p.FlagInfo))
	var trailing core.View
	if label := pluginTypeLabel(p.Type); label != "" {
		trailing = comps.Badge{Text: label}
	}
	// The key is prefixed because the same pane can, in principle, be in both
	// lists (an agent plugin whose agent cats also detects), and keys must be
	// unique among siblings for the reconciler to keep row state straight.
	return core.Keyed("plugin:"+pub, selectableRow(ctx, "", pluginShort(p.Plugin), subtitle,
		func() { Get().OpenPane(pane, pub) },
		trailing,
		pub == openPub,
	))
}

// rosterEmptyText says why there is nothing, which differs by connection
// state: "no agents" is only true once we are connected and the rollup has
// arrived.
func rosterEmptyText(status Status) string {
	switch status {
	case StatusConnected:
		return "No agents running. Panes with an agent show up here as soon as one starts."
	case StatusConnecting, StatusReconnecting:
		return "Waiting for the desk…"
	default:
		return "Not connected."
	}
}

// agentRow is one roster line: the model or agent, the workspace name, the
// state badge, and how long it has been in that state. Tap opens the pane.
//
// wsLabel is the workspace's display name (or its id before a layout names
// it), resolved by the caller under the session lock. The pane handle is left
// out for the same reason as on pluginRow: it repeats the workspace id.
//
// openPub tints the row whose pane is on screen beside the roster, as on
// pluginRow.
func agentRow(ctx *core.Context, conn *Connection, item wire.AgentItem, wsLabel, openPub string) core.View {
	pane := item.Pane
	subtitle := joinNonEmpty(bullet, wsLabel, flagText(item.FlagInfo))
	if age := ago(conn.AgentAge(item)); age != "" {
		subtitle = joinNonEmpty(bullet, subtitle, age)
	}
	pub := item.Pub
	return core.Keyed(pub, selectableRow(ctx, "", agentTitle(item), subtitle,
		func() { Get().OpenPane(pane, pub) },
		stateBadge(ctx, item.State, item.Seen),
		pub == openPub,
	))
}

// flagText renders a pane flag as the roster shows it: the glyph or kind,
// with its note when there is one.
func flagText(f wire.FlagInfo) string {
	if f.Flag == "" {
		return ""
	}
	return joinNonEmpty(" ", f.Flag, f.FlagNote)
}
