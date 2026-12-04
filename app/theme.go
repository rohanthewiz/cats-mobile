package catsapp

import (
	"regexp"
	"strings"

	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/core"
)

// The app is dark by default: it renders terminals, and a terminal on a
// white card is a terminal nobody at the desk is looking at. The palette
// below is the fallback; the server's own theme replaces it the moment the
// `theme` message lands, so the phone wears the same colours the browser
// does for the same session.
//
// cats sends its palette as CSS custom-property names without the "--"
// (internal/theme): bg, fg, muted, line, accent, ok, warn, err. Those map
// onto grmob's semantic roles one for one; anything the server did not send,
// or sent as something that is not a hex colour, keeps the fallback, so the
// app is never painted with a garbage value.
const (
	darkBackground = "#14161c"
	darkSurface    = "#1e2129"
	darkText       = "#e6e6e6"
	darkMuted      = "#8b93a5"
	darkBorder     = "#2c3140"
	darkAccent     = "#7aa2f7"
	darkOK         = "#9ece6a"
	darkWarn       = "#e0af68"
	darkErr        = "#f7768e"
)

// The type scale: every font size the app sets, in one place.
//
// grmob's DefaultTheme is sized for iOS reading: 17pt body, 28pt titles,
// buttons padded 10/16. This app is a monitor — a roster to scan and a
// terminal to read — on a ~370dp cover screen, or on half of an unfolded
// one beside the sidebar, and every point of chrome is a roster row or a
// terminal line the screen does not show. So the chrome sits a step under
// Material's 16sp body, and the terminal a point under where a desktop
// terminal is read, because a grid row never wraps: a column that does not
// fit is a sideways pan, and the font size is what decides how many columns
// fit (~56 at 11 on a cover screen against ~51 at 12).
//
//	role              was   now
//	header title       20    17    headerBar
//	header lead glyph  26    20    ‹ « »  (thin glyphs, so a size up)
//	header action      18    16    👁 ↻
//	row title          17    15    Typography.Body (ListRow's title)
//	button, input      17    15    Components.Button / Input / TextArea
//	meta line          13    12    Typography.Caption: subtitles, badges, facts
//	small button       13    12    the ghost buttons inside rows and banners
//	section heading    13    11    NEEDS YOU / WORKING / IDLE
//	nav glyph / label  20/11 18/10 the bottom bar
//	terminal grid      12    11
//
// The sizes are layout units, and both natives apply the system's font scale
// on top (sp on Android, Dynamic Type on iOS), so a person who needs larger
// text still gets it from the device setting; these only stop the app from
// starting large.
const (
	fontHeader      = 17
	fontHeaderLead  = 20
	fontHeaderGlyph = 16
	fontDialogTitle = 16
	fontBody        = 15
	fontRowGlyph    = 16
	fontMeta        = 12
	fontSmallButton = 12
	fontSection     = 11
	fontNavGlyph    = 18
	fontNavLabel    = 10
	fontGrid        = 11
)

// themeFor builds the grmob theme from the server's palette (nil before it
// arrives). A fresh Theme value every call: it is a handful of struct copies,
// and caching would need invalidating exactly when the theme has to change.
func themeFor(server *wire.Theme) *core.Theme {
	theme := *core.DefaultTheme
	theme.Colors = core.ColorPalette{
		Primary:       darkAccent,
		Secondary:     darkOK,
		Background:    darkBackground,
		Surface:       darkSurface,
		TextPrimary:   darkText,
		TextSecondary: darkMuted,
		Error:         darkErr,
		Border:        darkBorder,
		Success:       darkOK,
		Warning:       darkWarn,
	}
	if server != nil {
		pick := func(key string, into *string) {
			if hex := normalizedHex(server.Colors[key]); hex != "" {
				*into = hex
			}
		}
		pick("bg", &theme.Colors.Background)
		pick("fg", &theme.Colors.TextPrimary)
		pick("muted", &theme.Colors.TextSecondary)
		pick("line", &theme.Colors.Border)
		pick("accent", &theme.Colors.Primary)
		pick("ok", &theme.Colors.Success)
		pick("warn", &theme.Colors.Warning)
		pick("err", &theme.Colors.Error)
		// A surface a shade above the background, since the server has no
		// such role: cards and dialogs sit on it.
		theme.Colors.Surface = lighten(theme.Colors.Background)
	}
	// The button base and the typography styles are separate from the
	// palette and do not re-derive from it (grmob's components.Button
	// documents exactly this, and ListRow draws its title in
	// Typography.Body), so the ink has to be pushed into each. Without this
	// every list title stays DefaultTheme's black on the dark ground.
	theme.Components.Button.Background = theme.Colors.Primary
	theme.Components.Button.TextColor = darkBackground
	theme.Typography.Title.TextColor = theme.Colors.TextPrimary
	theme.Typography.Subtitle.TextColor = theme.Colors.TextPrimary
	theme.Typography.Body.TextColor = theme.Colors.TextPrimary
	theme.Typography.Caption.TextColor = theme.Colors.TextSecondary
	theme.Components.Input.TextColor = theme.Colors.TextPrimary
	theme.Components.Input.Background = theme.Colors.Surface
	theme.Components.TextArea.TextColor = theme.Colors.TextPrimary
	theme.Components.TextArea.Background = theme.Colors.Surface
	theme.Components.Card.Background = theme.Colors.Surface
	applyTypeScale(&theme)
	return &theme
}

// applyTypeScale pulls the theme's inherited sizes and paddings down to the
// scale above. Through the theme rather than at each call site because the
// library widgets read it: ListRow draws its title in Typography.Body and its
// subtitle in Caption, Badge sizes itself from Caption, and every
// comps.Button, Input and TextArea starts from Components. A FontSize at the
// call site would reach only the widgets this app happened to wrap.
//
// Title and Subtitle are not used by this app's own screens; they are scaled
// so a library widget that reaches for them (a Dialog title, an EmptyState)
// stays in proportion rather than shouting at 28pt.
//
// Paddings shrink with the type, or a smaller label would just float in the
// same tall box: a button goes from 10/16 to 7/12 (~32dp tall with its
// line, ~38dp before), a text area from 12 all round to 8.
func applyTypeScale(theme *core.Theme) {
	theme.Typography.Title.FontSize = 20
	theme.Typography.Subtitle.FontSize = 17
	theme.Typography.Body.FontSize = fontBody
	theme.Typography.Caption.FontSize = fontMeta
	theme.Components.Button.FontSize = fontBody
	theme.Components.Button.Padding = core.EdgeInsets{Top: 7, Bottom: 7, Left: 12, Right: 12}
	theme.Components.Input.FontSize = fontBody
	theme.Components.Input.Padding = core.EdgeInsets{Top: 6, Bottom: 6, Left: 10, Right: 10}
	theme.Components.TextArea.FontSize = fontBody
	theme.Components.TextArea.Padding = core.EdgeInsets{Top: 8, Bottom: 8, Left: 10, Right: 10}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// normalizedHex accepts "#rrggbb" in any case and returns it lowercased;
// anything else (a name, an rgb() function, a 3-digit short form) is "".
func normalizedHex(s string) string {
	s = strings.TrimSpace(s)
	if !hexColor.MatchString(s) {
		return ""
	}
	return strings.ToLower(s)
}

// lighten nudges a hex colour towards white by a fixed step, for deriving
// a surface from a background. Rough on purpose: the goal is "visibly a
// panel", not colour science.
func lighten(hex string) string {
	if !hexColor.MatchString(hex) {
		return darkSurface
	}
	var out strings.Builder
	out.WriteByte('#')
	for i := 1; i < 7; i += 2 {
		v := hexByte(hex[i])<<4 | hexByte(hex[i+1])
		v += 12
		if v > 255 {
			v = 255
		}
		out.WriteString(strings.ToLower(string(hexDigits[v>>4])) + strings.ToLower(string(hexDigits[v&0xF])))
	}
	return out.String()
}

const hexDigits = "0123456789abcdef"

func hexByte(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 0
}
