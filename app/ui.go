package catsapp

import (
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// The shared UI vocabulary: the pieces every screen assembles from. grmob
// has no Material layer, so the app bar, the list tile and the dialog are
// built here out of core containers and the components library, once, rather
// than at forty call sites. church_mobile's ui.go is the model and most of
// these are its siblings.

// screenHeader is this app's AppBar: a title row with an optional back
// affordance and trailing actions. The back arrow is drawn only when there is
// something to pop (core.CanPop); on the tab shell there never is.
func screenHeader(ctx *core.Context, title string, actions ...core.View) core.View {
	var lead core.View
	if core.CanPop(ctx) {
		lead = leadButton("‹", "Back", func() { core.Pop(ctx) }, nil)
	}
	return headerBar(ctx, lead, title, actions...)
}

// headerBar is the header itself, for a screen that decides its own leading
// control instead of taking the Navigator's back arrow: the pane screen,
// whose leading slot is a back on a phone and the sidebar toggle unfolded
// (see layout.go). lead may be nil.
//
// The row's own vertical padding is small because the glyph buttons carry
// theirs: the header is as tall as its tallest button (~36dp with a lead,
// down from ~51dp), and on a cover screen every point above that is a roster
// row or a terminal line the screen does not show.
func headerBar(ctx *core.Context, lead core.View, title string, actions ...core.View) core.View {
	theme := ctx.Theme()
	items := []core.PropsAndChildren{
		core.BackgroundColor(theme.Colors.Background),
		core.AlignItemsProp(core.AlignItemsCenter),
		core.Gap(4),
		core.PaddingHorizontal(8),
		core.PaddingVertical(2),
	}
	if lead != nil {
		items = append(items, lead)
	}
	items = append(items,
		// FlexGrow on the title pins the actions to the trailing edge without
		// a justify rule, which behaves identically on all four renderers.
		core.Box(
			core.FlexGrow(1),
			// The 4dp the leading control would otherwise sit in: without
			// it a title with no lead touches the screen edge's padding only.
			core.PaddingHorizontal(4),
			// No MinWidth("0px") beside MaxLines below, though CSS needs a
			// zero floor here: a flex item's automatic minimum is its
			// content's min-content width, which for a nowrap line is the
			// whole line, and a long title would then widen this slot and
			// push the actions off the trailing edge. grmob already writes
			// min-width:0 on every FlexGrow slot (see the goldens), and the
			// natives give a grown slot exactly the room that is left.
			core.Text(title,
				core.FontSize(fontHeader),
				core.FontWeight(core.Bold),
				core.TextColor(theme.Colors.TextPrimary),
				// One line, cut with an ellipsis (N-024). The Agents header
				// is the followed view's title, which follows its focused
				// pane. That can be a whole terminal title, and wrapped it
				// was a three-line heading at 360dp. Unfolded, it took two
				// lines in the ~300dp sidebar, and the pane header beside it
				// did the same with the pane's title. The title is kept,
				// not swapped for the workspace name, because its start
				// usually says the most ("walkbot: reviewing …") and a
				// titleless pane already falls back to the workspace. The
				// cut is visual only: a screen reader still reads the whole
				// title.
				core.MaxLines(1),
			),
		),
	)
	for _, action := range actions {
		items = append(items, action)
	}
	return core.Column(
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		core.Row(items...),
		comps.Separator{},
	)
}

// leadButton is the glyph at the start of a header: the back arrow, or the
// pane's sidebar toggle. A size above the trailing actions because "‹", "«"
// and "»" are thin glyphs that read small at the same point size. ref, nil
// for none, names the button for core.Focus.
func leadButton(glyph, label string, onTap func(), ref *core.FocusRef) core.View {
	return comps.Button{
		Label:              glyph,
		Emphasis:           comps.EmphasisGhost,
		OnTap:              onTap,
		AccessibilityLabel: label,
		FocusRef:           ref,
		Style: []core.StyleProp{
			core.FontSize(fontHeaderLead),
			// The glyph is narrow, so the padding is most of the target:
			// 36dp tall and about as wide, which a thumb finds at the corner.
			core.PaddingHorizontal(10),
			core.PaddingVertical(6),
		},
	}
}

// headerAction is a compact glyph button for a header's trailing edge. Every
// one carries an AccessibilityLabel, because a screen reader announcing "↻"
// is announcing nothing.
func headerAction(glyph, label string, onTap func()) core.View {
	return comps.Button{
		Label:              glyph,
		Emphasis:           comps.EmphasisGhost,
		OnTap:              onTap,
		AccessibilityLabel: label,
		Style: []core.StyleProp{
			core.FontSize(fontHeaderGlyph),
			core.PaddingHorizontal(8),
			core.PaddingVertical(6),
		},
	}
}

// sectionHeader titles a run of rows: the roster's state groups, the More
// screen's blocks.
func sectionHeader(ctx *core.Context, title string) core.View {
	return core.Row(
		core.PaddingHorizontal(16),
		core.PaddingTop(12),
		core.PaddingVertical(4),
		core.Text(title,
			core.FontSize(fontSection),
			core.FontWeight(core.Bold),
			core.TextColor(ctx.Theme().Colors.TextSecondary),
		),
	)
}

// contentRow is the app's ListTile: a leading glyph, a title, a quiet
// subtitle, and an optional trailing view, all tappable.
func contentRow(ctx *core.Context, glyph, title, subtitle string, onTap func(), trailing core.View) core.View {
	return selectableRow(ctx, glyph, title, subtitle, onTap, trailing, false)
}

// selectableRow is contentRow for a row that can be the one on screen: the
// roster row whose pane fills the detail side of an unfolded screen. The
// tint is ListRow's own Selected look, and Current says the same thing to a
// screen reader ("current page"), which is the accurate word for a list
// beside the thing it opened; Selected alone would announce a choice in a
// picker.
func selectableRow(ctx *core.Context, glyph, title, subtitle string, onTap func(), trailing core.View, current bool) core.View {
	theme := ctx.Theme()
	var leading core.View
	if glyph != "" {
		leading = core.Text(glyph,
			core.FontSize(fontRowGlyph),
			// A fixed width keeps adjacent titles aligned when the glyphs
			// differ in advance width, which emoji do wildly.
			core.Width("26px"),
			core.FlexShrink(0),
			core.TextColor(theme.Colors.Primary),
		)
	}
	row := comps.ListRow{
		Leading:  leading,
		Title:    title,
		Subtitle: subtitle,
		Trailing: trailing,
		OnTap:    onTap,
		Selected: current,
	}
	if current {
		row.Current = core.CurrentPage
	}
	return row
}

// mutedText is the caption style: the subtitle under a row, the explanatory
// line under a heading.
func mutedText(ctx *core.Context, s string, extra ...core.StyleProp) core.View {
	props := append([]core.StyleProp{
		core.FontSize(fontMeta),
		core.TextColor(ctx.Theme().Colors.TextSecondary),
	}, extra...)
	return core.Text(s, props...)
}

// monoText is a line in the terminal's own idiom: a pane handle, a cwd, a
// fingerprint. grmob has no font family, so this is a size and a colour, not
// a fixed pitch; only TextGrid gets a monospace face.
func monoText(ctx *core.Context, s string) core.View {
	return core.Text(s, core.FontSize(fontMeta), core.TextColor(ctx.Theme().Colors.TextPrimary))
}

// emptyNote is the consistent "there is nothing here" placeholder.
func emptyNote(ctx *core.Context, text string) core.View {
	return core.Column(
		// Width 100% is what centres this on the natives: a Column there hugs
		// its widest child, so without it the column sits at the leading
		// edge. The web targets already fill the line.
		//
		// The padding is on a box inside and not here, because in a browser
		// the two do not mix: a width there is the content's, so 100% plus
		// padding is wider than the parent, and the text ran off its right
		// edge by that much.
		core.Width("100%"),
		core.AlignItemsProp(core.AlignItemsCenter),
		core.Padding(0),
		core.Box(
			core.Padding(24),
			core.Text(text,
				core.Align(core.AlignCenter),
				core.TextColor(ctx.Theme().Colors.TextSecondary),
			),
		),
	)
}

// noticeStrip is the inline banner: full width, quiet, with an optional
// action. The connection banner and the stale-data hint use it.
func noticeStrip(ctx *core.Context, text string, actionLabel string, action func()) core.View {
	theme := ctx.Theme()
	items := []core.PropsAndChildren{
		core.BackgroundColor(theme.Colors.Surface),
		core.AlignItemsProp(core.AlignItemsCenter),
		core.PaddingHorizontal(16),
		core.PaddingVertical(6),
		core.Gap(8),
		core.Box(core.FlexGrow(1), mutedText(ctx, text)),
	}
	if action != nil {
		items = append(items, comps.Button{
			Label:    actionLabel,
			Emphasis: comps.EmphasisGhost,
			OnTap:    action,
			Style:    []core.StyleProp{core.FontSize(fontSmallButton)},
		})
	}
	return core.Row(items...)
}

// confirmDialog is the app's AlertDialog: a modal with a message and a
// cancel/confirm pair.
//
// core.Modal hides rather than unmounts (its content renders every pass
// regardless of Visible), which is why visible is a plain bool the caller
// holds in state and why a dialog sits at a fixed position in its screen's
// tree rather than being appended conditionally.
func confirmDialog(ctx *core.Context, visible bool, title, body, confirmLabel string, onConfirm, onCancel func()) core.View {
	theme := ctx.Theme()
	return core.Modal(
		core.Visible(visible),
		core.OnDismiss(onCancel),
		core.ModalContent(core.Column(
			core.Gap(12),
			core.Padding(4),
			core.MaxWidth("420px"),
			core.BackgroundColor(theme.Colors.Surface),
			core.Text(title, core.FontSize(fontDialogTitle), core.FontWeight(core.Bold),
				core.TextColor(theme.Colors.TextPrimary)),
			core.If(body != "", core.Text(body, core.TextColor(theme.Colors.TextPrimary))),
			core.Row(
				core.Justify(core.JustifyEnd),
				core.Gap(8),
				core.PaddingHorizontal(0),
				comps.Button{Label: "Cancel", Emphasis: comps.EmphasisGhost, OnTap: onCancel},
				comps.Button{Label: confirmLabel, OnTap: onConfirm},
			),
		)),
	)
}

// toast reports a transient result through the platform's own overlay.
// Callable from any goroutine, which is what makes it usable from the
// completion of a command.
func toast(message string) { core.ShowToast(message) }

// stateBadge is the coloured pill that names an agent's state. The colours
// are the theme's status roles, so "blocked" is the same ink everywhere the
// app says it.
func stateBadge(ctx *core.Context, state string, seen bool) core.View {
	label, variant := stateLabel(state, seen)
	return comps.Badge{Text: label, Variant: variant}
}

// scrollColumn is a screen body: a header, then everything else in one
// scroll region that fills the leftover height.
func scrollColumn(ctx *core.Context, header core.View, items ...core.PropsAndChildren) core.View {
	body := append([]core.PropsAndChildren{
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
	}, items...)
	return core.Column(
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		core.FlexGrow(1),
		header,
		core.Scroll(core.FlexGrow(1), core.Column(body...)),
	)
}
