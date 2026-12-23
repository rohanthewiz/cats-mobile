package catsapp

import (
	"errors"
	"testing"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
)

// waitForDial returns the n-th dial's target and options, 0-based.
func (d *fakeDesk) waitForDial(t *testing.T, n int) (catsclient.Endpoint, catsclient.DialOptions) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for d.dials() <= n {
		if time.Now().After(deadline) {
			t.Fatalf("dial %d never happened", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.endpoints[n], d.opts[n]
}

// The case the screen exists for (cats N-094): the desk's IP changed while the
// phone was paired, so nothing answers. Editing the address dials the new one
// with the credential and pin the phone already holds, and no pairing.
func TestEditingAddressKeepsThePairing(t *testing.T) {
	h := newHarness(t, true)
	h.connect()
	h.waitFor("claude-opus-5")

	h.tap("More")
	h.waitFor("Edit address")
	h.tap("Edit address")
	h.waitFor("Where to reach the desk paired at desk.test:8443")
	// Only the IP: the port stays the desk's own.
	h.typeInto("192.168.1.20:8443", "192.168.2.24")
	h.tap("Save and connect")

	endpoint, opts := h.desk.waitForDial(t, 1)
	if endpoint.Host != "192.168.2.24" || endpoint.Port != testEndpoint.Port || !endpoint.TLS {
		t.Errorf("dialled %+v, want 192.168.2.24:%d over TLS", endpoint, testEndpoint.Port)
	}
	if opts.Token != "1700000000.abcd" {
		t.Errorf("the credential did not follow the desk: bearer %q", opts.Token)
	}
	if opts.StoredPin != testEndpoint.PinnedSHA256 {
		t.Errorf("the pin did not follow the desk: %q", opts.StoredPin)
	}
	// Back on More, which names the desk by its new address and lists it once.
	h.waitFor("192.168.2.24:8443")
	if shows(h.html(), "desk.test") {
		t.Errorf("the old address is still on screen:\n%s", h.html())
	}
	if list := Get().Store.Endpoints(); len(list) != 1 {
		t.Errorf("the move left %d desks: %+v", len(list), list)
	}
}

// An address that cannot be read, or that another desk holds, says so on the
// screen and changes nothing.
func TestEditingAddressRefusesABadOne(t *testing.T) {
	h := newHarness(t, true)
	other := catsclient.Endpoint{Kind: catsclient.KindDirect, TLS: true}.WithAddress("10.0.0.9", 8443)
	st := Get().Store
	if err := st.AddEndpoint(other); err != nil {
		t.Fatal(err)
	}
	if err := st.SetActive(testEndpoint.ID); err != nil {
		t.Fatal(err)
	}
	h.connect()
	h.waitFor("claude-opus-5")
	h.tap("More")
	h.waitFor("Edit address")
	h.tap("Edit address")

	for typed, want := range map[string]string{
		"https://192.168.2.24:8443": "Enter an address like",
		"":                          "Enter an address like",
		"10.0.0.9:8443":             "another paired desk is already at 10.0.0.9:8443",
	} {
		h.typeInto("192.168.1.20:8443", typed)
		h.tap("Save and connect")
		h.waitFor(want)
	}
	if n := h.desk.dials(); n != 1 {
		t.Errorf("a refused address was dialled: %d dials", n)
	}
	if active, _ := st.Active(); active != testEndpoint {
		t.Errorf("a refused address changed the desk: %+v", active)
	}
}

// A desk that cannot be reached at all is when this is needed, so the way in
// must not depend on a connection. The changed-certificate banner points at it
// too: the usual cause is another machine having taken the old address.
func TestEditAddressIsOfferedWhileTheDeskIsLost(t *testing.T) {
	h := newHarness(t, true)
	h.desk.mu.Lock()
	h.desk.fail = errors.Join(catsclient.ErrCertMismatch, errors.New("tls: handshake failure"))
	h.desk.mu.Unlock()
	Get().Conn.Connect(testEndpoint)
	h.waitFor("edit it under More")
	h.tap("More")
	h.waitFor("Edit address")
}

// A browser's credential is a cookie, which stays with the address that set it,
// so there is no pairing to carry anywhere.
func TestEditAddressIsNotOfferedOnACookie(t *testing.T) {
	h := newHarness(t, true)
	if err := Get().Store.WriteToken(testEndpoint.ID, cookieToken); err != nil {
		t.Fatal(err)
	}
	h.tap("More")
	h.waitFor("Pair another desk")
	if shows(h.html(), "Edit address") {
		t.Error("Edit address is offered for a cookie credential")
	}
}
