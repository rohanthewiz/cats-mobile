package catsclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rohanthewiz/cats/wire"
)

// maxPaneImage is the largest file FetchPaneImage takes. The desk's own bound on
// what a program may put on one screen is 64 MB of pixels, and a PNG of anything but
// noise is a small part of its pixels, so a real picture is far below this. It is
// here so that a desk cannot fill a phone's memory.
const maxPaneImage = 32 << 20

// ErrImageTooLarge is a picture over maxPaneImage.
var ErrImageTooLarge = errors.New("catsclient: the picture is too large for a phone")

// FetchPaneImage gets the pixels of a picture on a pane, as a PNG file: GET
// wire.PathPaneImage for a wire.PaneImage's Key.
//
// The frames say only which picture is where. The pixels come separately and over
// HTTP, so that a picture of a few megabytes on a cellular link does not stand
// between the user's reply and the terminal's answer to it. The key names these exact
// pixels: a caller keeps what it has fetched and never asks twice.
//
// It goes to the desk the socket is on, with the same credential and the same pin
// (opts, as for Dial): loginClient builds the client, which on native refuses
// redirects, so a desk that wants a login answers with an error here and not with
// the login page's HTML.
//
// Any error means not now. The ordinary one is a 404: the picture had left the
// screen by the time it was asked for, and the frame that says so is on its way.
func FetchPaneImage(ctx context.Context, endpoint Endpoint, pane uint32, key string, opts DialOptions) ([]byte, error) {
	// Longer than a login's 15 s: this one carries megabytes, sometimes over a relay,
	// and nobody is held up while it does.
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimSuffix(endpoint.HTTPURL(), "/")+wire.PathPaneImage+strconv.FormatUint(uint64(pane), 10)+"/"+key, nil)
	if err != nil {
		return nil, err
	}
	client := loginClient(endpoint, LoginOptions{StoredPin: opts.StoredPin, OnCertDecision: opts.OnCertDecision}, req)
	// Each call has its own transport, for the pin; without this it would leave a
	// connection open behind it.
	defer client.CloseIdleConnections()
	if opts.Token != "" && asksForGrant {
		// Native only, as in Dial: a browser has the cookie, and never sees a token.
		req.Header.Set("Authorization", "Bearer "+opts.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catsclient: the picture answered %s", resp.Status)
	}
	// One byte over the limit, to tell a file of exactly that size from a longer one.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPaneImage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPaneImage {
		return nil, ErrImageTooLarge
	}
	return data, nil
}
