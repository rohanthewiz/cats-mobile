package catsapp

import (
	"context"
	"fmt"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// windowsScreen is the census of desktop windows: which workspace each one
// shows, which is primary, which is focused, and which this phone is
// currently looking through. Tapping a window follows it; a button releases
// the pin back to the primary view.
//
// # What "following" means
//
// A viewer sees the workspace of one desktop window. With wire.CapWindow the
// server treats workspace.focus from this connection as a change to THIS
// connection's view only, so following is viewer-safe and needs no
// confirmation (catsclient.Conn.FollowWorkspace holds the capability check
// and refuses on an older server). The "Followed" mark comes from the
// server's own layout flag, not from the pin we asked for: a pin naming a
// workspace that has since closed falls back server-side, and the honest
// answer is what the server shows, not what we requested.
//
// Other viewers are left out of the list on purpose: another phone is not
// something this one can look through.
func windowsScreen(ctx *core.Context) core.View {
	services := Get()
	conn := services.Conn

	var windows []catsclient.DesktopWindow
	var followed *catsclient.DesktopWindow
	var orphan string // the view's workspace, when no window shows it
	var census *wire.Clients
	var viewers int
	gitByWS := map[string]wire.WorkspaceGitInfo{}
	conn.Read(func(s *catsclient.Session) {
		windows = s.DesktopWindows()
		followed = s.FollowedWindow()
		if label, ok := s.ViewWithoutWindow(); ok {
			orphan = label
		}
		census = s.Clients
		viewers = s.ViewerCount()
		// Copied out row by row rather than carried as a map reference. The
		// session's map happens to be replaced wholesale on every sweep rather
		// than mutated, so the reference would in fact stay safe — but only by
		// an invariant that is written in the fold, not visible here, and a
		// later patch-in-place there would silently make this a data race. A
		// handful of copies under the lock costs nothing and keeps the screen's
		// data its own.
		for _, w := range windows {
			if g, ok := s.GitSync(w.WorkspaceID); ok {
				gitByWS[w.WorkspaceID] = g
			}
		}
	})

	header := screenHeader(ctx, "Windows")
	if census == nil {
		return scrollColumn(ctx, header,
			emptyNote(ctx, "The desk has not sent its window list yet."))
	}
	if len(windows) == 0 {
		return scrollColumn(ctx, header,
			emptyNote(ctx, "No desktop window is open. The session is running with nobody at the desk."))
	}

	live := conn.Live()
	canFollow := live != nil && live.HasCap(wire.CapWindow)
	following := live != nil && !live.FollowsPrimaryView()
	// The "not supported" notice is a statement about the server, so it needs
	// a server to have said so. While the socket is down there is no live
	// connection to ask, and the answer is "not right now", which the
	// reconnect banner already says; blaming the desk's version for it would
	// be wrong and alarming.
	unsupported := live != nil && !canFollow

	items := []core.PropsAndChildren{
		core.Row(
			core.PaddingHorizontal(16),
			core.PaddingVertical(8),
			mutedText(ctx, censusLine(census, viewers, followed, orphan)),
		),
	}
	// The followed window closed and the phone is still on its workspace
	// (see Session.ViewWithoutWindow). There is no row to put the Showing
	// badge on: the rows are windows, and inventing one for a workspace no
	// window shows would put a desktop window on screen that does not exist.
	// So the census line names it, and this strip says why nothing below is
	// marked and what to do. The way out is the release button at the
	// bottom of the list or a tap on a row. The strip carries no button of
	// its own, so the screen never shows two buttons for the same command.
	if orphan != "" {
		items = append(items, noticeStrip(ctx,
			"No desktop window is showing "+orphan+" now. The phone stays on it until you pick a window or follow the primary view.", "", nil))
	}
	if unsupported {
		items = append(items, noticeStrip(ctx,
			"This desk's server does not support per-window following; the phone shows the primary view.", "", nil))
	}
	for _, w := range windows {
		git, known := gitByWS[w.WorkspaceID]
		items = append(items, windowRow(ctx, conn, w, canFollow, git, known))
	}
	if following && canFollow {
		items = append(items, core.Row(
			core.Padding(16),
			comps.Button{
				Label:     "Follow the primary view",
				Emphasis:  comps.EmphasisOutlined,
				FullWidth: true,
				OnTap: func() {
					go runCommand("follow the primary view", func(c *catsclient.Conn) error {
						return c.FollowPrimaryView(context.Background())
					})
				},
			},
		))
	}
	items = append(items, core.Spacer(24))
	return scrollColumn(ctx, header, items...)
}

// censusLine is the one-line summary above the list: how many connections,
// how many of them are phones, and which window this one is looking through.
// orphan is the workspace being shown when no window shows it (""
// otherwise). It still gets a "showing" clause, marked as windowless, because
// dropping the clause would leave the line silent about what is on the phone
// at exactly the moment that has stopped being obvious.
func censusLine(c *wire.Clients, viewers int, followed *catsclient.DesktopWindow, orphan string) string {
	line := fmt.Sprintf("%d connected", c.Total)
	if viewers > 0 {
		line += fmt.Sprintf(", %d viewing", viewers)
	}
	if c.Sizers == 0 {
		line += bullet + "no desktop is driving the layout"
	}
	if followed != nil {
		line += bullet + "showing " + followed.Label()
	} else if orphan != "" {
		line += bullet + "showing " + orphan + " (no window)"
	}
	return line
}

// windowRow is one desktop window. The trailing badges say what the server
// says about it; the tap follows it when the server allows that.
//
// The badges divide into two kinds, and the git dot leads them because it is
// the odd one out: Showing, Primary and Focused are all facts about who is
// looking at this window, while the dot is a fact about the work inside it.
func windowRow(ctx *core.Context, conn *Connection, w catsclient.DesktopWindow, canFollow bool,
	git wire.WorkspaceGitInfo, known bool) core.View {
	var badges []core.PropsAndChildren
	badges = append(badges, core.Gap(4), core.PaddingHorizontal(0), core.PaddingVertical(0),
		gitSyncDot(ctx, git, known))
	if w.Followed {
		badges = append(badges, comps.Badge{Text: "Showing", Variant: comps.VariantSuccess})
	}
	if w.Primary {
		badges = append(badges, comps.Badge{Text: "Primary"})
	}
	if w.Focused {
		badges = append(badges, comps.Badge{Text: "Focused", Variant: comps.VariantWarning})
	}
	subtitle := joinNonEmpty(bullet, w.WorkspaceID, fmt.Sprintf("%d×%d", w.Cols, w.Rows),
		gitSyncPhrase(git, known), gitHeadPhrase(git.Head))

	var onTap func()
	if canFollow && !w.Followed {
		id := w.WorkspaceID
		onTap = func() {
			go runCommand("follow "+id, func(c *catsclient.Conn) error {
				return c.FollowWorkspace(context.Background(), id)
			})
		}
	}
	return core.Keyed("win:"+w.WorkspaceID, contentRow(ctx, "🖥", w.Label(), subtitle, onTap, core.Row(badges...)))
}

// gitSyncDot is the mark at the head of a window row's badges: is this
// workspace's trunk level with its remote?
//
// # Colour is reinforcement, never the message
//
// The dot carries four states in three colours — level is green, not-level is
// amber whichever way it leans, and no answer is the muted ink of the subtitle
// beside it. Which way it leans is deliberately not in the colour at all.
// A phone has readers who cannot separate the tints and readers who hear the
// row rather than see it, and the words gitSyncPhrase puts in the subtitle are
// what serve both (grmob's comps.Badge states the same rule for the same
// reason: WCAG 1.4.1). So the dot is marked AccessibilityHidden — the subtitle
// has already said what it means, and a reader announcing both would say it
// twice.
//
// # Why "no answer" still draws a dot
//
// The server omits every workspace it has nothing to say about: not a
// checkout, no trunk, no remote, unreachable, or simply a sweep that has not
// run yet (the first is ten seconds behind the connect, then every two
// minutes). So "we do not know" and "we have not asked" arrive identically,
// and neither is a claim about the tree. Drawing the plain dot for them is
// what the desk draws, and it keeps the column from jumping sideways as rows
// gain and lose an answer between sweeps.
//
// # Why the checked-out branch does not touch it
//
// The same answer may carry a second one, about a feature branch checked out
// in the workspace (WorkspaceGitInfo.Head). The dot stays the trunk's, as it
// does at the desk: main being level says nothing about a branch cut from it,
// and one colour for two branches could not say which of them it was about.
// gitHeadPhrase speaks for the branch, in the subtitle.
func gitSyncDot(ctx *core.Context, g wire.WorkspaceGitInfo, known bool) core.View {
	colors := ctx.Theme().Colors
	// The muted ink is the fallback in three cases, not one: no answer at all;
	// an answer about the checked-out branch alone, which arrives with Sync
	// empty (a repository with no main or master); and a Sync value this build
	// has no case for. A newer server naming a fourth state should leave the
	// row uncoloured rather than have it guess.
	ink := colors.TextSecondary
	if known {
		switch g.Sync {
		case wire.GitSynced:
			ink = colors.Success
		case wire.GitAhead, wire.GitBehind:
			ink = colors.Warning
		}
	}
	return core.Text("●",
		core.FontSize(10),
		core.TextColor(ink),
		core.AccessibilityHidden(),
	)
}

// gitSyncPhrase is the same answer the dot colours, said in words in the
// row's subtitle. It is the only channel that separates ahead from
// behind, so it is not decoration.
//
// The branch and the remote are named rather than assumed. The server compares
// whichever trunk and remote the checkout actually has, so a tree still on
// master, or one whose main pushes to a fork instead of to origin, would
// otherwise report a state its owner cannot account for. Either field may be
// missing from the rollup, so each phrase degrades to the bare state instead
// of trailing a dangling preposition.
//
// Behind carries no count on purpose: the server's poll does not fetch, so the
// commits on the other side were never counted, and "behind by some" would be
// a number nobody published.
func gitSyncPhrase(g wire.WorkspaceGitInfo, known bool) string {
	if !known {
		return ""
	}
	switch g.Sync {
	case wire.GitSynced:
		if g.Remote == "" {
			return joinNonEmpty(" ", g.Branch, "in sync")
		}
		return joinNonEmpty(" ", g.Branch, "in sync with", g.Remote)
	case wire.GitAhead:
		// The count is omitted when the server sent none, rather than shown as
		// "0 ahead", which would contradict the state in the same breath.
		lead := "ahead"
		if g.Ahead > 0 {
			lead = fmt.Sprintf("%d ahead", g.Ahead)
		}
		if g.Remote == "" {
			return joinNonEmpty(" ", g.Branch, lead)
		}
		return joinNonEmpty(" ", g.Branch, lead, "of", g.Remote)
	case wire.GitBehind:
		return joinNonEmpty(" ", g.Branch, "behind", g.Remote)
	default:
		// A state this build does not know. The dot stays muted and the row
		// says nothing, rather than putting a newer server's word on screen as
		// though this one understood it.
		return ""
	}
}

// gitHeadPhrase speaks for the branch checked out in the workspace, when that
// is not the trunk: has this work been pushed? It closes the subtitle, after
// the trunk's own phrase, since both can be news at once and ask for
// different things.
//
//	main in sync with origin · topic not on origin, 2 commits only here
//	└─ gitSyncPhrase ──────┘   └─ gitHeadPhrase ─────────────────────┘
//
// # Why a branch in sync is said too
//
// The desk draws no mark for that state and leaves it to the dot's tooltip. A
// phone has no tooltip, so leaving it out here would make "pushed" look the
// same as "the remote could not be asked", and the second is no comfort to
// somebody wondering whether their work is safe.
//
// # What is left unsaid
//
// A zero Head is the ordinary case (the trunk is what is checked out, HEAD is
// detached, or the server predates the field) and says nothing. So does one
// with no branch name: the phrase stands beside the trunk's, and "2 ahead of
// origin" with no subject would be read as more about the trunk.
func gitHeadPhrase(h wire.GitHeadInfo) string {
	if h.Branch == "" {
		return ""
	}
	switch h.Sync {
	case wire.GitUnpublished:
		// The one state where the work may be on no other machine. The count is
		// what tells that from a branch that has only just been cut, which has
		// nothing to lose yet: the server sends 0 for it, and nothing is added.
		remote := h.Remote
		if remote == "" {
			remote = "the remote"
		}
		phrase := h.Branch + " not on " + remote
		switch {
		case h.Ahead == 1:
			phrase += ", 1 commit only here"
		case h.Ahead > 1:
			phrase += fmt.Sprintf(", %d commits only here", h.Ahead)
		}
		return phrase
	case wire.GitDiverged:
		// Kept apart from "behind", as the server keeps it: after a rebase or an
		// amend, "behind" would invite a pull that undoes the work.
		phrase := h.Branch + " diverged"
		if h.Remote != "" {
			phrase += " from " + h.Remote
		}
		if h.Ahead > 0 {
			phrase += fmt.Sprintf(", %d ahead", h.Ahead)
		}
		return phrase
	default:
		// The other three states mean for a branch what they mean for the trunk,
		// so they are said by the same code and the two halves of a subtitle
		// cannot drift into different words for one thing. A state neither
		// function knows comes back empty from there.
		return gitSyncPhrase(wire.WorkspaceGitInfo{
			Sync: h.Sync, Branch: h.Branch, Remote: h.Remote, Ahead: h.Ahead,
		}, true)
	}
}

// runCommand issues one command against the live connection and reports a
// failure as a toast. Run on a goroutine: commands block for their reply.
// The server's state message (a new layout, a new census) is what updates
// the screen; the command's own ok carries nothing a screen needs.
func runCommand(what string, fn func(*catsclient.Conn) error) {
	live := Get().Conn.Live()
	if live == nil {
		toast("Not connected; could not " + what + ".")
		return
	}
	if err := fn(live); err != nil {
		toast("Could not " + what + ": " + err.Error())
	}
}
