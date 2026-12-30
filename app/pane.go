package catsapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// paneView is the pane screen's local state: the composer text and which
// confirmation is open. One slot, one struct (see pairForm).
type paneView struct {
	Draft string
	Busy  bool
	// ConfirmReveal is the "move the desktop's focus to this pane" dialog.
	// It is the one action on this screen that changes something at the
	// desk, and it never happens without this.
	ConfirmReveal bool
	// Picture is the one opened from the strip (paneimages.go), nil for none. The
	// picture itself and not its key, so that it stays when the program clears its
	// screen under it.
	Picture *picture
}

// paneScreen is the pane viewer: chrome (title, cwd, branch, agent state,
// exit code), the terminal grid, and the reply composer.
//
// # Read-only by default
//
// The grid is a rendering of frames the server streams. Nothing on this screen
// sends a keystroke as a side effect of looking: no focus report (Conn.Send
// refuses it), no resize (the four layers), no mouse. The composer is the only
// way text leaves the phone, and it is pane-addressed.
//
// # Why the composer uses pane.send_input
//
// The plan's draft had the composer send Paste and Enter send Key. Both
// need CapKeyPane to be addressed to THIS pane; without it they ride the
// desktop's shared focus and land wherever the person at the desk last
// clicked. pane.send_input is the same thing done as a command: addressed by
// construction, paste-encoded server-side against the pane's live modes,
// with Submit as the Enter. One round trip, one ok, and no way to type into
// the wrong pane.
//
// # Panes the desk is not showing
//
// Most of them, most of the time. The shell asks the server for the open pane's
// frames wherever the pane is (catsclient.OnePane), and nothing at the desk
// changes for it. That takes wire.CapViewerPane. A desk without it streams a
// pane only while one of its windows has it on screen, and then the way to see
// one is to follow its window (Windows tab). The two read differently here
// (Connection.PaneFeed):
//
//	                        no frame yet                 a frame, no longer fed
//	asked for               waiting for its screen       (nothing: a moment's wait)
//	asked for, not sent     closed or asleep             closed or asleep, the last it showed
//	an older desk           not on screen, how to see it not on screen, the last it showed
//
// The line over a last screen matters. Without it the screen reads as an agent
// that has stopped.
//
// # Where it sits
//
// Not a route: the shell draws it from Services.OpenedPane, full screen on a
// phone and beside the roster unfolded (see layout.go). The caller says what
// the header's leading control does in that arrangement (lead) and what
// Android's system back does (back, nil to leave back unclaimed), because
// both differ by layout and the screen has no business knowing which one it
// is in. ctx must be the pane's own scope (openPaneView), which is where the
// draft lives.
//
// # Tabletop
//
// fold.Hinge, when it splits, puts the header, chrome and terminal above a
// horizontal hinge and the composer below it (layout.go, "Tabletop"). The
// shell has already folded in the banner and the composer's focus, so the
// screen draws what it is given. It is always built as the same three keyed
// parts, in every layout:
//
//	root column (KeyboardAware)
//	  ├─ "above"  header, chrome, terminal   grows;  or Height = hinge.Above
//	  ├─ "seam"   empty                      Display none; or the seam's height
//	  ├─ "below"  composer                   its own height; or grows into the deck
//	  └─ the reveal dialog
//
// and a posture change is a style change on those three. Rebuilding the
// tree instead (a TwoPane in tabletop, the plain column otherwise) would move
// the terminal and the text area to new places, and every host would remake
// them natively: the terminal's scroll offset would be lost on every bend of
// the hinge, and the keyboard dismissed by the very focus change that makes
// the split step aside. That keeps the reply being typed on screen.
func paneScreen(ctx *core.Context, pane uint32, pub string, lead paneLead, back func(), fold paneFold) core.View {
	services := Get()
	conn := services.Conn
	theme := ctx.Theme()

	slot := core.NewState(ctx, &paneView{})
	view := slot.Get()
	// update is copy-on-write: a send completes on its own goroutine
	// while a render pass may be reading the current struct, so it
	// copies the latest value, mutates the copy, and stores that.
	update := func(mutate func(*paneView)) {
		next := *slot.Get()
		mutate(&next)
		slot.Set(&next)
	}

	// Everything the pass needs from the session, read once under the
	// lock, then rendered outside it.
	var (
		title, cwd, branch string
		agent              wire.PaneAgent
		hasAgent           bool
		exit               int
		exited             bool
		modes              wire.PaneModes
		rows               []core.GridRow
		hasFrame           bool
		streamed           bool
		defFg, defBg       string
		dropped            int
		images             []wire.PaneImage
	)
	conn.Read(func(s *catsclient.Session) {
		title = s.Titles[pane]
		cwd = s.Cwds[pane]
		branch = s.Branches[pane]
		agent, hasAgent = s.PaneAgents[pane]
		if !hasAgent {
			// pane_agent is sent on a change; on connect the rollup is
			// what names every agent. Fall back to it so a pane opened
			// from the roster shows the state the roster showed.
			for _, item := range s.Agents {
				if item.Pane == pane {
					agent = wire.PaneAgent{Pane: pane, Agent: item.Agent, State: item.State,
						Model: item.Model, Seen: item.Seen}
					hasAgent = true
					break
				}
			}
		}
		exit, exited = s.ExitCodes[pane]
		modes = s.Modes[pane]
		streamed = s.Streams(pane)
		if g, ok := s.Grids[pane]; ok && g.HasFullFrame() {
			hasFrame = true
			rows = gridRows(g)
			defFg, defBg = cssColor(g.DefFg()), cssColor(g.DefBg())
			dropped = g.DroppedCells
			images = g.Images
		}
	})
	if title == "" {
		title = pub
	}
	feed := conn.PaneFeed(pane, streamed)

	send := func(submit bool) {
		text := view.Draft
		if view.Busy || (text == "" && !submit) {
			return
		}
		update(func(v *paneView) { v.Busy = true })
		go func() {
			err := func() error {
				live := conn.Live()
				if live == nil {
					return fmt.Errorf("not connected")
				}
				return live.PaneSendInput(context.Background(), wire.SendInputParams{
					Pane: pane, Text: text, Submit: submit,
				})
			}()
			if err != nil {
				update(func(v *paneView) { v.Busy = false })
				toast("Could not send: " + err.Error())
				return
			}
			update(func(v *paneView) { v.Busy = false; v.Draft = "" })
		}()
	}

	reveal := func() {
		update(func(v *paneView) { v.ConfirmReveal = false })
		go runCommand("reveal the pane at the desk", func(c *catsclient.Conn) error {
			_, err := catsclient.Call[struct{}](context.Background(), c, wire.CmdPaneFocus, wire.PaneParams{Pane: pane})
			return err
		})
	}

	var body core.View
	switch {
	case hasFrame:
		body = core.Scroll(
			core.FlexGrow(1),
			// 4 rather than the 8 a text block would get: the grid's own cells
			// are the margin a terminal has, and at 11pt each 8dp is more
			// than a column.
			core.Padding(4),
			core.TextGrid(rows,
				core.FontSize(fontGrid),
				core.TextColor(defFg),
				core.Background(defBg),
				core.AccessibilityLabel("Terminal output for "+title),
			),
		)
	default:
		body = core.Box(core.FlexGrow(1), emptyNote(ctx, noFrameText(feed, streamed)))
	}

	var stale core.View
	if note := staleText(feed, streamed); hasFrame && note != "" {
		stale = noticeStrip(ctx, note, "", nil)
	}

	info := conn.Info()
	pictures := pictureStrip(ctx, services.Images.show(info.Endpoint.ID, pane, images, info.Status == StatusConnected),
		func(pic *picture) { update(func(v *paneView) { v.Picture = pic }) })
	_, winHeight := gridWindow(core.CurrentWindow()) // the shell subscribes to it, on every layout

	above, seam, below := paneParts(ctx, fold.Hinge)

	items := []core.PropsAndChildren{
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		core.FlexGrow(1),
		// The composer is docked below the scrolling grid, outside it, so it
		// is exactly the thing a software keyboard would cover. Lifting the
		// whole column keeps the reply bar in view while typing; the grid
		// above it shrinks, which is what a chat-shaped screen wants.
		core.KeyboardAware(),
		core.BackgroundColor(theme.Colors.Background),
	}
	if back != nil {
		// On the screen's root, so the claim lasts exactly as long as the
		// pane is on screen; the open confirmation dialog, being a Modal,
		// takes back for itself while it is up (core.OnBack).
		items = append(items, core.OnBack(back))
	}
	items = append(items,
		core.Keyed("above", core.Column(append(above,
			headerBar(ctx, leadButton(lead.Glyph, lead.Label, lead.OnTap, lead.FocusRef), title,
				headerAction("👁", "Reveal this pane at the desk", func() {
					update(func(v *paneView) { v.ConfirmReveal = true })
				}),
			),
			paneChrome(ctx, pub, cwd, branch, agent, hasAgent, exit, exited, modes, dropped),
			stale,
			pictures,
			body,
		)...)),
		core.Keyed("seam", core.Box(seam...)),
		core.Keyed("below", core.Column(append(below,
			composer(ctx, view, func(v string) { update(func(p *paneView) { p.Draft = v }) }, send,
				// Appended rather than replacing the draft: a reply is often a
				// sentence plus a pasted path or error. The answer arrives on
				// the host-event goroutine, which update's copy-on-write is
				// safe on. A refusal says so; an empty clipboard says so too,
				// rather than a Paste that silently does nothing.
				func() {
					core.ReadClipboard(func(text string, ok bool) {
						switch {
						case !ok:
							toast("Could not read the clipboard.")
						case text == "":
							toast("The clipboard has no text.")
						default:
							update(func(p *paneView) { p.Draft += text })
						}
					})
				},
				// Focus in and out of the text area, which is what
				// switches the tabletop split off and on. The shell keeps
				// the record (Services.composer), not this screen: see
				// composerAt for why a flag in the pane's state went stale.
				func(focused bool) {
					if fold.OnComposerFocus != nil {
						fold.OnComposerFocus(focused)
					}
				},
			),
		)...)),
		confirmDialog(ctx, view.ConfirmReveal,
			"Reveal at the desk?",
			"This moves the desktop's focus to "+pub+". Whoever is at the desk will see it switch.",
			"Reveal",
			reveal,
			func() { update(func(v *paneView) { v.ConfirmReveal = false }) },
		),
		// Most of the screen's height: the picture is fitted inside, and what is left
		// is the close button's row.
		pictureViewer(view.Picture, pictures != nil, winHeight*0.75,
			func() { update(func(v *paneView) { v.Picture = nil }) }),
	)
	return core.Column(items...)
}

// noFrameText stands in for a terminal nothing has been received of.
func noFrameText(feed paneFeed, streamed bool) string {
	switch {
	case feed == feedNone:
		return "This pane has closed, or its workspace is asleep."
	case feed == feedAtDesk && !streamed:
		return "This pane is not on screen at the desk, so no output is streaming. " +
			"Follow its window from the Windows tab to watch it."
	}
	return "Waiting for its screen…"
}

// staleText is the line over a last screen that nothing is updating, "" when
// something is or is about to be. The gap between opening a pane and its first
// frame gets no line: it is a round trip, and one that came and went on every
// pane opened would be worse than none.
func staleText(feed paneFeed, streamed bool) string {
	switch {
	case feed == feedNone:
		return "This pane has closed, or its workspace is asleep. This is the last it showed."
	case feed == feedAtDesk && !streamed:
		return "Not on screen at the desk now. This is the last it showed."
	}
	return ""
}

// paneLead is the pane header's leading control, which the shell chooses per
// layout: "‹ Back" on a phone (close the pane), "«" / "»" unfolded (hide the
// sidebar, or peek at the hidden one). Glyph is what is drawn, Label what a
// screen reader says.
type paneLead struct {
	Glyph string
	Label string
	OnTap func()
	// FocusRef names the control for core.Focus. The » carries one so the
	// peek can hand focus back to it when it slides away; nil elsewhere.
	FocusRef *core.FocusRef
}

// paneParts is the style of each of the pane's three parts (see "Tabletop"
// on paneScreen): the split at the hinge when hinge splits, the plain column
// when it is zero. Only these props differ between the two; the parts and
// their children are the same.
//
//	part    plain column                    tabletop split
//	above   FlexGrow 1 from a zero basis    Height = hinge.Above, FlexShrink 0
//	seam    Display none                    hinge.Seam high (none when 0)
//	below   its content's height            FlexGrow 1: the rest of the deck
//
// In the plain column the composer is measured first and the terminal takes
// what is left, which is how the screen looked before it had parts. In the
// split the order turns over: above is fixed at the hinge, so it is the
// composer's half that takes the remainder. The Height and FlexShrink 0 are
// comps.TwoPane's: the hinge position is the one length here that must not
// give, or the terminal's bottom edge would drift off the crease.
//
// MinHeight 0, on above always and on below while it grows, is for the
// browser. A flex item's automatic
// minimum height is its content's, and the terminal's content is the whole
// grid, so without it a column could not shrink below the grid and the page
// would scroll instead of the terminal. The natives have no such floor, and
// a zero minimum changes nothing there.
func paneParts(ctx *core.Context, hinge paneHinge) (above, seam, below []core.PropsAndChildren) {
	theme := ctx.Theme()
	tabletop := hinge.split()
	// Every part is a layout box, not a surface: padding or a gap from the
	// theme's container defaults would move the terminal's edge off the
	// hinge by that much.
	above = []core.PropsAndChildren{
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		core.MinHeight("0"),
	}
	seam = []core.PropsAndChildren{
		core.Padding(0),
		core.Height(layoutLength(hinge.Seam)),
		core.FlexShrink(0),
		core.AccessibilityHidden(),
		core.MaybeProp(!tabletop || hinge.Seam == 0, core.Display(core.DisplayNone)),
	}
	below = []core.PropsAndChildren{
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		// The composer's own surface, carried down to the bottom edge in the
		// split, so the half on the table reads as one deck rather than a bar
		// floating over the page's background.
		core.BackgroundColor(theme.Colors.Surface),
	}
	if tabletop {
		above = append(above, core.Height(layoutLength(hinge.Above)), core.FlexShrink(0))
		below = append(below, core.FlexGrow(1), core.FlexBasis("0"), core.MinHeight("0"))
	} else {
		above = append(above, core.FlexGrow(1), core.FlexBasis("0"))
	}
	return above, seam, below
}

// paneChrome is the facts strip under the header: handle, cwd, branch, the
// agent's state and model, the exit code, and the mode hints a reader of a
// terminal wants (alt screen, mouse).
func paneChrome(ctx *core.Context, pub, cwd, branch string, agent wire.PaneAgent, hasAgent bool,
	exit int, exited bool, modes wire.PaneModes, dropped int) core.View {
	theme := ctx.Theme()
	items := []core.PropsAndChildren{
		core.Gap(2),
		core.PaddingHorizontal(12),
		core.PaddingVertical(4),
		core.BackgroundColor(theme.Colors.Surface),
	}
	line1 := []core.PropsAndChildren{
		core.Gap(8),
		core.AlignItemsProp(core.AlignItemsCenter),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		monoText(ctx, pub),
	}
	if hasAgent && agent.Agent != "" {
		line1 = append(line1, stateBadge(ctx, agent.State, agent.Seen),
			mutedText(ctx, joinNonEmpty(bullet, agent.Agent, agent.Model)))
	}
	if exited {
		line1 = append(line1, comps.Badge{
			Text:    fmt.Sprintf("exited %d", exit),
			Variant: exitVariant(exit),
		})
	}
	items = append(items, core.Row(line1...))
	if facts := joinNonEmpty(bullet, cwd, branchText(branch), modeText(modes)); facts != "" {
		items = append(items, mutedText(ctx, facts))
	}
	if dropped > 0 {
		// Cells the grid refused: a diff before the first full frame, or an
		// index off the grid. Shown because a debug view is where this
		// number is useful and this is the closest thing to one.
		items = append(items, mutedText(ctx, fmt.Sprintf("%d cells dropped awaiting a full frame", dropped)))
	}
	return core.Column(items...)
}

func exitVariant(code int) comps.Variant {
	if code == 0 {
		return comps.VariantSuccess
	}
	return comps.VariantError
}

func branchText(branch string) string {
	if branch == "" {
		return ""
	}
	return "⎇ " + branch
}

func modeText(m wire.PaneModes) string {
	var parts []string
	if m.AltScreen {
		parts = append(parts, "alt screen")
	}
	if m.Mouse {
		parts = append(parts, "mouse")
	}
	return strings.Join(parts, ", ")
}

// composer is the reply bar: a text area, "Paste" (append the clipboard's
// text to the draft), "Type" (stage the text without Enter, for a prompt the
// user wants to review at the desk or a program that filters as you type)
// and "Send" (text followed by Enter). An empty draft with Send is just an
// Enter, which is how you answer a "press enter to continue".
//
// Paste is a button rather than relying on the text area's own paste because
// the phone's long-press paste menu is fiddly over a two-line field, and the
// commonest reply to a blocked agent is a path or an error copied from
// somewhere else.
//
// focus hears the text area gain (true) and lose (false) input focus; the
// pane uses it to tell when the keyboard is up (paneView.Composing).
func composer(ctx *core.Context, view *paneView, onChange func(string), send func(submit bool), paste func(),
	focus func(focused bool)) core.View {
	theme := ctx.Theme()
	return core.Column(
		core.Gap(4),
		core.PaddingHorizontal(8),
		core.PaddingVertical(6),
		core.BackgroundColor(theme.Colors.Surface),
		core.TextArea(view.Draft, onChange, 2,
			core.AccessibilityLabel("Reply to the pane"),
			core.OnFocus(func() { focus(true) }),
			core.OnBlur(func() { focus(false) }),
		),
		core.Row(
			core.Justify(core.JustifyEnd),
			core.Gap(8),
			core.PaddingHorizontal(0),
			core.PaddingVertical(0),
			comps.Button{
				Label:              "Paste",
				Emphasis:           comps.EmphasisGhost,
				Disabled:           view.Busy,
				OnTap:              paste,
				AccessibilityHint:  "Adds the clipboard's text to the end of the reply",
				AccessibilityLabel: "Paste from the clipboard",
			},
			comps.Button{
				Label:              "Type",
				Emphasis:           comps.EmphasisOutlined,
				Disabled:           view.Busy || view.Draft == "",
				OnTap:              func() { send(false) },
				AccessibilityHint:  "Types the text into the pane without pressing Enter",
				AccessibilityLabel: "Type without Enter",
			},
			comps.Button{
				Label:             sendLabel(view),
				Disabled:          view.Busy,
				OnTap:             func() { send(true) },
				AccessibilityHint: "Types the text into the pane and presses Enter",
			},
		),
	)
}

func sendLabel(view *paneView) string {
	switch {
	case view.Busy:
		return "Sending…"
	case view.Draft == "":
		return "Enter"
	default:
		return "Send"
	}
}
