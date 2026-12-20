package catsclient

import (
	"os"
	"reflect"
	"regexp"
	"testing"
)

// Tests for LinkScheme and IsLinkScheme (endpoint.go): the build's own URL
// scheme, as scripts/lib.sh stamps it onto the shells and hands it to the
// linker.

// withLinkScheme stands in for a build linked with
// -X …catsclient.LinkScheme=<scheme>, and puts the default back afterwards.
func withLinkScheme(t *testing.T, scheme string) {
	t.Helper()
	old := LinkScheme
	LinkScheme = scheme
	t.Cleanup(func() { LinkScheme = old })
}

// A build stamped with its own scheme receives its pairing links under that
// scheme from the OS. It still reads cats://, because that is the text catctl
// pair prints and a pasted or scanned link never passes through the OS. A
// third scheme is still refused.
func TestParsePairURIAcceptsTheBuildsOwnScheme(t *testing.T) {
	withLinkScheme(t, "catsdev")
	const grant = "://pair?u=https%3A%2F%2Fhost%3A9000&t=t"
	for raw, want := range map[string]bool{
		"catsdev" + grant:  true,
		"CatsDev" + grant:  true, // scheme case still does not matter
		"cats" + grant:     true,
		"grmob" + grant:    false,
		"catsdevx" + grant: false,
	} {
		if _, ok := ParsePairURI(raw); ok != want {
			t.Errorf("ParsePairURI(%q) ok = %v, want %v", raw, ok, want)
		}
	}
}

// With no -X, the default is the one scheme, so an unflagged go test or wasm
// build behaves exactly as before LinkScheme existed.
func TestIsLinkSchemeByDefaultIsCatsAlone(t *testing.T) {
	for scheme, want := range map[string]bool{
		"cats": true, "CATS": true, "catsdev": false, "grmob": false, "": false,
	} {
		if got := IsLinkScheme(scheme); got != want {
			t.Errorf("IsLinkScheme(%q) = %v, want %v", scheme, got, want)
		}
	}
}

// The Go linker ignores a -X whose target names no variable, without an error
// or a warning. So if LinkScheme were renamed or moved and lib.sh kept the old
// path, every stamped build would quietly fall back to "cats" and drop its
// own links. This pins lib.sh's -X target to the variable's real path.
func TestLibShLinksLinkScheme(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/lib.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`CATS_LINK_LDFLAGS="-X ([^=" ]+)=`).FindSubmatch(raw)
	if m == nil {
		t.Fatal(`scripts/lib.sh no longer sets CATS_LINK_LDFLAGS="-X <var>=…"`)
	}
	want := reflect.TypeOf(Endpoint{}).PkgPath() + ".LinkScheme"
	if got := string(m[1]); got != want {
		t.Errorf("lib.sh links %s; the variable is %s", got, want)
	}
}
