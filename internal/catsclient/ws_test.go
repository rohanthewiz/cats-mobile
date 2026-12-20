//go:build !js

package catsclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// These run the real WSSocket against a real coder/websocket server, because
// what they pin down is the library's close handshake: how long a close takes
// when the peer is gone without having said so (N-020).
//
// A silent desk is the server half of that: it completes the upgrade and then
// never reads again. coder/websocket answers pings and close frames from its
// read loop, so a server that never reads answers neither, which is exactly
// what a socket the OS severed in the background looks like from the phone.

// silentDesk serves one WebSocket upgrade per connection and then goes quiet.
// The connections stay open (no FIN, no RST) until the test ends.
func silentDesk(t *testing.T) Endpoint {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		<-release
		_ = c.CloseNow()
	}))
	// One cleanup, so the order is explicit: the handlers must return before
	// server.Close, which waits for them.
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return endpointOf(t, server, false)
}

// dialSilent dials a silent desk and wraps the socket in a Conn, the way
// app/connection.go does. The Conn's handshake Init goes into the kernel's
// send buffer and is never read, which is fine: nothing here waits on a
// welcome.
func dialSilent(t *testing.T, opts DialOptions) *Conn {
	t.Helper()
	ep := silentDesk(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := Dial(ctx, ep, opts)
	if err != nil {
		t.Fatalf("dial the silent desk: %v", err)
	}
	c := New(s, Options{Endpoint: ep})
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// closeHandshakeWait is how long coder/websocket v1.8.14 waits for the peer's
// close frame (close.go, waitCloseHandshake). A dead-socket path that still
// did the handshake would take at least this long, so every bound below sits
// well under it.
const closeHandshakeWait = 5 * time.Second

func TestAFailedProbeDropsTheSocketWithoutTheCloseHandshake(t *testing.T) {
	// An hour between keep-alive pings keeps the ticker out of this test:
	// the probe is the only thing that can notice the silence.
	c := dialSilent(t, DialOptions{PingInterval: time.Hour})

	const probeLimit = 200 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	start := time.Now()
	err := c.Probe(ctx)

	var disc *DisconnectedError
	if !errors.As(err, &disc) || disc.Command != "<probe>" {
		t.Fatalf("probe of a silent desk returned %v, want a <probe> DisconnectedError", err)
	}
	select {
	case <-c.Done():
	case <-time.After(closeHandshakeWait + time.Second):
		t.Fatal("Done never fired after a failed probe")
	}
	// The probe's own limit plus scheduling slack. Measured at ~0.2s; the old
	// Close path took ~5.2s, its limit plus the close handshake's wait.
	if elapsed := time.Since(start); elapsed > probeLimit+time.Second {
		t.Fatalf("a failed probe took %v to fire Done; the close handshake (%v) is still in the path",
			elapsed.Round(time.Millisecond), closeHandshakeWait)
	}
	// Err says what happened: the probe, with the ping's own error inside,
	// not the "<close>" of a deliberate disconnect.
	if !errors.As(c.Err(), &disc) || disc.Command != "<probe>" || disc.Cause == nil {
		t.Errorf("Err after a failed probe = %v, want the probe's DisconnectedError with its cause", c.Err())
	}
}

func TestAFailedKeepAlivePingDropsTheSocketWithoutTheCloseHandshake(t *testing.T) {
	// keepAlive bounds each ping by the interval, so with nothing answering,
	// the first ping fails one interval after it was sent, two after the dial.
	const interval = 150 * time.Millisecond
	start := time.Now()
	c := dialSilent(t, DialOptions{PingInterval: interval})

	select {
	case <-c.Done():
	case <-time.After(2*interval + closeHandshakeWait + time.Second):
		t.Fatal("Done never fired after the keep-alive ping failed")
	}
	if elapsed := time.Since(start); elapsed > 2*interval+time.Second {
		t.Fatalf("a failed keep-alive took %v to fire Done; the close handshake (%v) is still in the path",
			elapsed.Round(time.Millisecond), closeHandshakeWait)
	}
}

// A deliberate disconnect still says goodbye: a live desk reads a normal
// closure, not a dropped connection. This is the half of N-020's fix that
// must not change.
func TestCloseStillSendsANormalClosureToALiveDesk(t *testing.T) {
	got := make(chan websocket.StatusCode, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		// Read until the client goes. Reading is what makes this desk live:
		// the read loop answers the client's close frame.
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				got <- websocket.CloseStatus(err)
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	ep := endpointOf(t, server, false)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := Dial(ctx, ep, DialOptions{PingInterval: time.Hour})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c := New(s, Options{Endpoint: ep})
	_ = c.Close()

	select {
	case code := <-got:
		if code != websocket.StatusNormalClosure {
			t.Errorf("the desk read close status %v, want %v", code, websocket.StatusNormalClosure)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the desk never saw the connection close")
	}
}

// abandoning is a pinging fake that also offers CloseNow, and records which
// of the two closes the Conn reached for.
type abandoning struct {
	*pinging
	mu  sync.Mutex
	how []string
}

func (a *abandoning) Close() error    { a.record("Close"); return a.pinging.Close() }
func (a *abandoning) CloseNow() error { a.record("CloseNow"); return a.pinging.Close() }

func (a *abandoning) record(how string) {
	a.mu.Lock()
	a.how = append(a.how, how)
	a.mu.Unlock()
}

func (a *abandoning) calls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.how...)
}

// The transport-independent half: Conn reaches for CloseNow on a failed
// probe when the socket offers one, and for Close on a deliberate disconnect.
func TestConnAbandonsADeadSocketAndClosesALiveOne(t *testing.T) {
	dead := &abandoning{pinging: &pinging{fakeSocket: newFakeSocket(), err: context.DeadlineExceeded}}
	c := New(dead, Options{Endpoint: testEndpoint})
	_ = c.Probe(context.Background())
	if got := dead.calls(); !equalStrings(got, []string{"CloseNow"}) {
		t.Errorf("a failed probe closed the socket with %v, want only CloseNow", got)
	}

	live := &abandoning{pinging: &pinging{fakeSocket: newFakeSocket()}}
	c = New(live, Options{Endpoint: testEndpoint})
	_ = c.Close()
	if got := live.calls(); !equalStrings(got, []string{"Close"}) {
		t.Errorf("a deliberate Close closed the socket with %v, want only Close", got)
	}
}
