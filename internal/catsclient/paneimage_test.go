package catsclient

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The fetch goes to the picture's address with the socket's credential, and only a
// 200 is a picture: a desk that wants a login redirects to its page, which is 200
// itself if followed.
func TestFetchPaneImage(t *testing.T) {
	png := []byte("\x89PNG and the rest")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/login":
			_, _ = w.Write([]byte("<html>"))
		case r.Header.Get("Authorization") != "Bearer grant":
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		case r.URL.Path == "/pane-image/5/00ff":
			_, _ = w.Write(png)
		case r.URL.Path == "/pane-image/5/b16b":
			_, _ = w.Write(make([]byte, maxPaneImage+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	at := endpointOf(t, server, false)
	get := func(key, token string) ([]byte, error) {
		return FetchPaneImage(context.Background(), at, 5, key, DialOptions{Token: token})
	}

	if got, err := get("00ff", "grant"); err != nil || !bytes.Equal(got, png) {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := get("dead", "grant"); err == nil {
		t.Errorf("a picture that has gone: got %q and no error", got)
	}
	if got, err := get("00ff", "stale"); err == nil {
		t.Errorf("a refused credential: got %q and no error", got)
	}
	if _, err := get("b16b", "grant"); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("a file over the limit: %v", err)
	}
}

// The pin is checked here as it is for the socket: the request carries the same
// credential, so it must not go to a server with another certificate.
func TestFetchPaneImageChecksThePin(t *testing.T) {
	asked := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		_, _ = w.Write([]byte("png"))
	}))
	defer server.Close()
	at := endpointOf(t, server, true)
	_, err := FetchPaneImage(context.Background(), at, 1, "00", DialOptions{Token: "grant", StoredPin: "00ff"})
	if !errors.Is(err, ErrCertMismatch) || asked {
		t.Errorf("err %v, request sent: %v; want a mismatch and no request", err, asked)
	}
}
