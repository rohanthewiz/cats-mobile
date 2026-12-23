package store

import (
	"testing"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/mobile"
)

// The store is exercised through its file-backed path: a temp data directory,
// a write, a simulated relaunch (Close, then Open), and a read. The in-memory
// path is the same code minus the file, so a pass here covers both.

func openTemp(t *testing.T) *Store {
	t.Helper()
	mobile.SetDataDir(t.TempDir())
	t.Cleanup(func() {
		Close()
		mobile.SetDataDir("")
	})
	return Open()
}

func TestTokensAndPinsSurviveARelaunch(t *testing.T) {
	s := openTemp(t)
	if err := s.WriteToken("ep1", "sess.abc"); err != nil {
		t.Fatal(err)
	}
	if err := s.WritePin("ep1", "deadbeef"); err != nil {
		t.Fatal(err)
	}

	Close()
	s = Open()

	if tok, ok, _ := s.ReadToken("ep1"); !ok || tok != "sess.abc" {
		t.Errorf("token after relaunch: %q, %v", tok, ok)
	}
	if pin, ok, _ := s.ReadPin("ep1"); !ok || pin != "deadbeef" {
		t.Errorf("pin after relaunch: %q, %v", pin, ok)
	}
	if _, ok, _ := s.ReadToken("never"); ok {
		t.Error("an unknown endpoint reported a token")
	}
}

func TestEndpointsReplaceBySameIDAndTrackActive(t *testing.T) {
	s := openTemp(t)
	a := catsclient.Endpoint{ID: "a", Host: "10.0.0.1", Port: 8443, TLS: true, PinnedSHA256: "aa"}
	b := catsclient.Endpoint{ID: "b", Host: "10.0.0.2", Port: 8443, TLS: true}

	if err := s.AddEndpoint(a); err != nil {
		t.Fatal(err)
	}
	if err := s.AddEndpoint(b); err != nil {
		t.Fatal(err)
	}
	if active, ok := s.Active(); !ok || active.ID != "b" {
		t.Errorf("the most recent pairing should be active, got %+v %v", active, ok)
	}

	// Re-pairing with a: same id, new pin, and it becomes active again.
	a2 := a.WithPin("bb")
	if err := s.AddEndpoint(a2); err != nil {
		t.Fatal(err)
	}
	list := s.Endpoints()
	if len(list) != 2 {
		t.Fatalf("re-pairing must replace, not duplicate: %+v", list)
	}
	if list[0].PinnedSHA256 != "bb" {
		t.Errorf("re-pairing did not replace the pin: %+v", list[0])
	}
	if active, _ := s.Active(); active.ID != "a" {
		t.Errorf("re-pairing did not make a active: %+v", active)
	}
}

func TestRemoveEndpointForgetsEverythingUnderIt(t *testing.T) {
	s := openTemp(t)
	a := catsclient.Endpoint{ID: "a", Host: "h", Port: 1}
	b := catsclient.Endpoint{ID: "b", Host: "h", Port: 2}
	_ = s.AddEndpoint(a)
	_ = s.AddEndpoint(b)
	_ = s.WriteToken("b", "t")
	_ = s.WritePin("b", "p")

	if err := s.RemoveEndpoint("b"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.ReadToken("b"); ok {
		t.Error("token survived RemoveEndpoint")
	}
	if _, ok, _ := s.ReadPin("b"); ok {
		t.Error("pin survived RemoveEndpoint")
	}
	// Active falls back to the remaining endpoint rather than dangling.
	if active, ok := s.Active(); !ok || active.ID != "a" {
		t.Errorf("active after removal: %+v %v", active, ok)
	}
	_ = s.RemoveEndpoint("a")
	if _, ok := s.Active(); ok {
		t.Error("active still set with no endpoints")
	}
}

func TestNoDataDirRunsInMemory(t *testing.T) {
	mobile.SetDataDir("")
	Close()
	t.Cleanup(Close)
	s := Open()
	if s == nil {
		t.Fatal("Open returned nil without a data directory")
	}
	if err := s.WriteToken("x", "y"); err != nil {
		t.Fatal(err)
	}
	if tok, ok, _ := s.ReadToken("x"); !ok || tok != "y" {
		t.Errorf("in-memory read: %q %v", tok, ok)
	}
}

// The unfolded layout's mode survives a relaunch, and showing the sidebar
// again removes the key rather than storing the default.
func TestSidebarHiddenSurvivesARelaunch(t *testing.T) {
	s := openTemp(t)
	if s.SidebarHidden() {
		t.Fatal("a fresh store reports the sidebar hidden")
	}
	if err := s.SetSidebarHidden(true); err != nil {
		t.Fatal(err)
	}

	Close()
	s = Open()
	if !s.SidebarHidden() {
		t.Fatal("hiding the sidebar did not survive a relaunch")
	}

	if err := s.SetSidebarHidden(false); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.get(keySidebarHidden); ok {
		t.Error("showing the sidebar stored the default instead of deleting the key")
	}
	Close()
	s = Open()
	if s.SidebarHidden() {
		t.Error("showing the sidebar did not survive a relaunch")
	}
}

// Moving a desk refiles everything stored under its old address, and the
// result is what a relaunch reads.
func TestMoveEndpointCarriesThePairing(t *testing.T) {
	s := openTemp(t)
	first := catsclient.Endpoint{TLS: true, PinnedSHA256: "aa"}.WithAddress("192.168.1.14", 8443)
	second := catsclient.Endpoint{TLS: true}.WithAddress("10.0.0.2", 8443)
	_ = s.AddEndpoint(first)
	_ = s.AddEndpoint(second)
	_ = s.SetActive(first.ID)
	_ = s.WriteToken(first.ID, "grant")
	_ = s.WritePin(first.ID, "aa")

	moved, err := s.MoveEndpoint(first.ID, "192.168.2.24", 8443)
	if err != nil {
		t.Fatal(err)
	}
	Close()
	s = Open()

	if active, ok := s.Active(); !ok || active != moved || active.Host != "192.168.2.24" || active.PinnedSHA256 != "aa" {
		t.Errorf("active after the move: %+v %v", active, ok)
	}
	if list := s.Endpoints(); len(list) != 2 || list[0] != moved || list[1] != second {
		t.Errorf("the desk lost its place in the list: %+v", list)
	}
	if token, _, _ := s.ReadToken(moved.ID); token != "grant" {
		t.Errorf("token under the new id: %q", token)
	}
	if pin, _, _ := s.ReadPin(moved.ID); pin != "aa" {
		t.Errorf("pin under the new id: %q", pin)
	}
	if _, ok, _ := s.ReadToken(first.ID); ok {
		t.Error("a copy of the credential is still filed under the old address")
	}
	if _, ok, _ := s.ReadPin(first.ID); ok {
		t.Error("the pin is still filed under the old address")
	}
}

func TestMoveEndpointLeavesTheActiveDeskAlone(t *testing.T) {
	s := openTemp(t)
	a := catsclient.Endpoint{}.WithAddress("10.0.0.1", 1)
	b := catsclient.Endpoint{}.WithAddress("10.0.0.2", 2)
	_ = s.AddEndpoint(a)
	_ = s.AddEndpoint(b) // the active one
	if _, err := s.MoveEndpoint(a.ID, "10.0.0.3", 1); err != nil {
		t.Fatal(err)
	}
	if active, _ := s.Active(); active != b {
		t.Errorf("moving another desk changed the active one to %+v", active)
	}
}

// Two desks cannot share an address: they would share an id, and one's
// credential would overwrite the other's.
func TestMoveEndpointRefusesATakenAddress(t *testing.T) {
	s := openTemp(t)
	a := catsclient.Endpoint{}.WithAddress("10.0.0.1", 1)
	b := catsclient.Endpoint{}.WithAddress("10.0.0.2", 2)
	_ = s.AddEndpoint(a)
	_ = s.AddEndpoint(b)
	_ = s.WriteToken(b.ID, "b's")
	if _, err := s.MoveEndpoint(a.ID, b.Host, b.Port); err == nil {
		t.Error("a desk was moved onto another's address")
	}
	if _, err := s.MoveEndpoint("gone", "10.0.0.9", 1); err == nil {
		t.Error("a desk that is not paired was moved")
	}
	if list := s.Endpoints(); len(list) != 2 || list[0] != a || list[1] != b {
		t.Errorf("a refused move changed the list: %+v", list)
	}
	if token, _, _ := s.ReadToken(b.ID); token != "b's" {
		t.Errorf("a refused move changed the other desk's credential: %q", token)
	}
	// Saving the address it already has is not a conflict with itself.
	if same, err := s.MoveEndpoint(a.ID, a.Host, a.Port); err != nil || same != a {
		t.Errorf("an unchanged address: %+v, %v", same, err)
	}
}
