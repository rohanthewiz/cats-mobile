package catsapp

import (
	"strconv"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// Editing a paired desk's address.
//
// A desk paired over the LAN is stored by its IP, and a router hands out a new
// one whenever it likes. The pairing is still good when that happens: the
// device grant names this phone and not where it dials, and the certificate is
// the same one. Only the address is wrong. Without this the way out was Forget
// and pair again, and Forget could not reach the old address to revoke the
// grant, so every move left a dead credential on the desk (cats N-094).
//
// # Why typing an address is safe here
//
// The credential is about to be sent to a machine named by hand. What makes
// that acceptable is the pin, which moves with the desk: the TLS handshake
// refuses a certificate that is not the paired one, before any header is
// written. A typo, or another cats on the same network, gets the "this is not
// the server you paired with" banner and never sees the bearer. A plain-HTTP
// desk has no such check, but its credential was already crossing the network
// in the clear.
//
// # Not chosen: a stable name in the pairing link
//
// The desk could advertise a .local name instead of an IP, and then nothing
// would need editing. But Android resolves mDNS names only on recent versions
// and not on every network, and a desk that is already paired would still hold
// its IP. A person whose network has working names can type one here.

// addressForm is the screen's local state, in one hook slot for pairForm's
// reason.
type addressForm struct {
	Address string
	Err     string
}

// editAddressRow is the More screen's way in, for the active desk; tapping
// another desk makes it the active one first. Nil when there is nothing to
// carry over: a browser's credential is a cookie, which belongs to the address
// that set it, so at any other address the phone would only be refused.
func editAddressRow(ctx *core.Context, services *Services, active catsclient.Endpoint) core.View {
	if token, _, _ := services.Store.ReadToken(active.ID); token == cookieToken {
		return nil
	}
	return contentRow(ctx, "✏️", "Edit address",
		"If "+active.Label()+" moved. Keeps the pairing.",
		func() {
			// Bound to the desk the row named, not to whichever is active
			// when Save is tapped.
			core.Push(ctx, func(ctx *core.Context) core.View { return addressScreen(ctx, active) })
		}, nil)
}

// addressScreen edits where one desk is reached, then dials it there. A screen
// of its own rather than a dialog because it holds a text field: the keyboard
// covers half a phone, and comps.Screen already keeps a field above it.
func addressScreen(ctx *core.Context, desk catsclient.Endpoint) core.View {
	services := Get()
	theme := ctx.Theme()

	slot := core.NewState(ctx, addressForm{Address: desk.Label()})
	form := slot.Get()

	save := func() {
		host, port, ok := catsclient.ParseAddress(form.Address, desk.Port)
		if !ok {
			slot.Set(addressForm{Address: form.Address, Err: "Enter an address like 192.168.1.20:8443."})
			return
		}
		moved, err := services.Store.MoveEndpoint(desk.ID, host, port)
		if err != nil {
			slot.Set(addressForm{Address: form.Address, Err: "Could not change the address: " + err.Error() + "."})
			return
		}
		core.Pop(ctx)
		// Also when the address came back unchanged: saving says "try there
		// now", and the loop may be deep in its backoff.
		services.Conn.Connect(moved)
	}

	// What the user is relying on, said only where it is true.
	// The stored pin first, as the dial does: a desk trusted on first use has
	// its pin there and none from a QR.
	pin, _, _ := services.Store.ReadPin(desk.ID)
	if pin == "" {
		pin = desk.PinnedSHA256
	}
	kept := "The pairing is kept, so there is no code to scan."
	if desk.TLS && pin != "" {
		kept += " Its certificate " + shortFingerprint(pin) +
			" is checked at the new address too, so another machine there is refused."
	}

	return comps.Screen{
		Fill:          true,
		Scroll:        true,
		KeyboardAware: true,
		Style: []core.StyleProp{
			core.BackgroundColor(theme.Colors.Background),
		},
		Children: []core.View{
			screenHeader(ctx, "Edit address"),
			core.Column(
				core.Gap(12),
				core.Padding(20),
				core.MaxWidth("480px"),
				core.Text("Where to reach the desk paired at "+desk.Label()+".",
					core.TextColor(theme.Colors.TextPrimary)),
				comps.FormField{
					Label: "Address",
					Hint:  "Without a port, " + strconv.Itoa(desk.Port) + " is kept.",
					Error: form.Err,
					// Typed literally, for the reasons at the pair screen's
					// Host field.
					Input: core.Input(form.Address, "192.168.1.20:8443", func(v string) {
						slot.Set(addressForm{Address: v})
					},
						core.Keyboard(core.KeyboardURL),
						core.Autocapitalize(core.CapitalizeNone),
						core.Autocorrect(false)),
				},
				mutedText(ctx, kept),
				comps.Button{Label: "Save and connect", FullWidth: true, OnTap: save},
			),
		},
	}
}
