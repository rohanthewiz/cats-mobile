package catsapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"sync"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// The pictures on a pane (Kitty graphics): what `kitten icat`, chafa or yazi drew.
//
// # A strip of them, and not in place
//
// The desk draws a picture over the cells it covers. Here it is a strip of
// thumbnails over the terminal, each opening the picture at the screen's width, and
// the cells it covers stay blank:
//
//	┌ header, chrome ───────────────┐
//	├ ▣ ▣ ▣  →                      ┤  the strip, only while there are pictures
//	├ $ kitten icat chart.png       ┤
//	│ ░░░░░░░░░░░                   │  where it is at the desk
//	│ $                             │
//	└───────────────────────────────┘
//
// In place needs a layer inside grmob's TextGrid. The grid scrolls sideways within
// itself, and a cell's size is the platform's to decide (its monospace face, the
// system's text size), so something laid over it from outside is neither on the
// right cells nor stays on them. The strip needs nothing from the grid, and on a
// phone it shows more: at the size the terminal is drawn, a chart meant for a desk
// is mostly off the side of the screen.
//
// # Fetching
//
//	pass ─▶ show(pane, list) ─▶ what to draw now
//	             │ something in list isn't here
//	             ▼
//	         one worker ── GET by key ─▶ decode, shrink ─▶ keep ─▶ notify ─▶ pass
//
// One worker, taking whatever the last pass wanted: a program that animates sends
// a new key several times a second, and a queue of them would only ever show
// pictures that have gone. Between keys the last one drawn under the same number
// stays, so the strip doesn't blink.

const (
	// thumbHeight is the strip's pictures', in layout units.
	thumbHeight = 56
	// thumbScale is how many pixels a unit is given: 3 is most phones' density.
	thumbScale = 3
	// thumbMaxWidth keeps a banner from being all the strip shows.
	thumbMaxWidth = 168
	// fullSide is the longest side of the opened picture, in pixels. More than a
	// phone's width at its density, and small enough to hand to the host as text.
	fullSide = 2048
	// maxPixels is the largest picture decoded, at 4 bytes each. It is the desk's own
	// bound on a screen's pictures (64 MB); a file can claim any size at all.
	maxPixels = 16 << 20
	// keptPictures is how many are kept once they are off the screen, so that
	// scrolling back to one, or opening the pane again, doesn't fetch it again.
	keptPictures = 12
	// imageTries is how often a picture is asked for before it is left alone.
	imageTries = 3
)

// picture is one fetched picture, ready to draw. It never changes once made, so the
// opened one is simply held on to while the terminal goes on without it.
type picture struct {
	thumb, full string  // data: URIs
	w, h        int     // the picture's own size, in pixels
	thumbWidth  float64 // the thumbnail's, in layout units; its height is thumbHeight
}

// shownPicture is one place in the strip: the picture, or nil while it is on its way.
type shownPicture struct {
	key string
	pic *picture
}

// paneImages fetches and keeps the pictures of the pane that is open. Only of that
// one: an agent grid tile shows the end of a terminal, and has no room for a strip.
type paneImages struct {
	// fetch gets a picture's file. A field so that tests need no server.
	fetch  func(ctx context.Context, pane uint32, key string) ([]byte, error)
	notify func()
	// pause is the wait before a second try, doubled for the next.
	pause time.Duration

	mu   sync.Mutex
	desk string // which desk and pane last holds pictures for
	pane uint32
	want []string // the keys the last pass drew, or would have
	busy bool     // the worker is running
	have map[string]*picture
	used []string          // have's keys, the one drawn longest ago first
	last map[uint32]string // the last key drawn under each of the pane's numbers
	fail map[string]int    // failed tries, for keys in want
	// wake cuts the worker's wait before a retry short, when a pass wants a picture
	// that hasn't been tried. Room for one: it is a nudge, not a count.
	wake chan struct{}
}

func newPaneImages(fetch func(context.Context, uint32, string) ([]byte, error), notify func()) *paneImages {
	return &paneImages{fetch: fetch, notify: notify, pause: time.Second,
		have: map[string]*picture{}, last: map[uint32]string{}, fail: map[string]int{}, wake: make(chan struct{}, 1)}
}

// show says what the strip draws for the pictures now on a pane, and starts
// fetching what isn't here. Called on every pass that draws the pane, with online
// false while there is no connection to fetch over.
//
// A picture appears once however often it is placed: a program may draw one in
// pieces, a strip per row, and those are the same picture here.
func (p *paneImages) show(desk string, pane uint32, list []wire.PaneImage, online bool) []shownPicture {
	p.mu.Lock()
	defer p.mu.Unlock()
	if desk != p.desk || pane != p.pane {
		// The numbers are each program's own, so another pane's say nothing here.
		// The pictures are kept: a key means the same pixels anywhere.
		p.desk, p.pane, p.last, p.fail = desk, pane, map[uint32]string{}, map[string]int{}
	}
	p.want = p.want[:0]
	var out []shownPicture
	seen, numbers := map[string]bool{}, map[uint32]bool{}
	for _, im := range list {
		numbers[im.ID] = true
		if seen[im.Key] {
			continue
		}
		seen[im.Key] = true
		p.want = append(p.want, im.Key)
		pic := p.have[im.Key]
		switch {
		case pic != nil:
			p.last[im.ID] = im.Key
			p.touch(im.Key)
		case p.fail[im.Key] >= imageTries:
			continue // nothing to draw and nothing to wait for
		default:
			pic = p.have[p.last[im.ID]]
		}
		out = append(out, shownPicture{key: im.Key, pic: pic})
	}
	for id := range p.last {
		if !numbers[id] {
			delete(p.last, id) // or a program that numbers each picture anew would keep them all
		}
	}
	for key := range p.fail {
		if !seen[key] {
			delete(p.fail, key) // off the screen; if it comes back, it is asked for again
		}
	}
	if next := p.nextLocked(); online && next != "" {
		if !p.busy {
			p.busy = true
			go p.work(pane)
		} else if p.fail[next] == 0 {
			select {
			case p.wake <- struct{}{}:
			default:
			}
		}
	}
	return out
}

// nextLocked is the next key to fetch, "" when there is none. One that has failed
// comes after every one that hasn't: most failures are of a picture that has left the
// desk's screen, and what replaced it shouldn't wait for that to be tried again.
func (p *paneImages) nextLocked() string {
	next := ""
	for _, key := range p.want {
		if p.have[key] == nil && p.fail[key] < imageTries && (next == "" || p.fail[key] < p.fail[next]) {
			next = key
		}
	}
	return next
}

// touch moves a key to the recent end of used.
func (p *paneImages) touch(key string) {
	for i, k := range p.used {
		if k == key {
			p.used = append(p.used[:i], p.used[i+1:]...)
			break
		}
	}
	p.used = append(p.used, key)
}

// work fetches what is wanted until nothing is. pane is the one that was open when
// it started; when another has been opened since, it leaves the rest to that pane's
// own worker, which the next pass starts.
func (p *paneImages) work(pane uint32) {
	rested := false // the wait before a retry has been taken
	for {
		p.mu.Lock()
		key := ""
		if p.pane == pane {
			key = p.nextLocked()
		}
		if key == "" {
			p.busy = false
			p.mu.Unlock()
			// The pane may have changed while this one was fetching, and the pass that
			// drew the new one found a worker already running.
			p.notify()
			return
		}
		tries := p.fail[key]
		p.mu.Unlock()
		if tries > 0 && !rested {
			select {
			case <-time.After(p.pause << (tries - 1)):
			case <-p.wake:
			}
			rested = true
			continue // what is wanted may have changed meanwhile
		}
		rested = false

		data, err := p.fetch(context.Background(), pane, key)
		var pic *picture
		if err == nil {
			pic, err = newPicture(data)
		}

		p.mu.Lock()
		switch {
		case errors.Is(err, errOffline):
			// Not the picture's fault. The pass that follows reconnecting starts again.
			p.busy = false
			p.mu.Unlock()
			return
		case err != nil:
			p.fail[key]++
		default:
			p.have[key] = pic
			p.touch(key)
			p.dropOldLocked()
		}
		p.mu.Unlock()
		p.notify()
	}
}

// dropOldLocked forgets the pictures drawn longest ago, never one the strip is using.
func (p *paneImages) dropOldLocked() {
	inUse := map[string]bool{}
	for _, key := range p.want {
		inUse[key] = true
	}
	for _, key := range p.last {
		inUse[key] = true
	}
	kept, over := p.used[:0], len(p.used)-keptPictures
	for _, key := range p.used {
		if over > 0 && !inUse[key] {
			delete(p.have, key)
			over--
			continue
		}
		kept = append(kept, key)
	}
	p.used = kept
}

// newPicture decodes a fetched file and makes the two sizes that are drawn.
//
// They are made here, and not left to the host's image view, because a source is a
// property of a node: it goes over the bridge as text when it is first drawn. A
// thumbnail is a few kilobytes of it where the picture may be megabytes, and the
// large one goes over only when it is opened.
func newPicture(data []byte) (*picture, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return nil, fmt.Errorf("a picture of %d by %d pixels is too large", cfg.Width, cfg.Height)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	src, ok := decoded.(*image.RGBA)
	if !ok {
		src = image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
		draw.Draw(src, src.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	}
	pic := &picture{w: cfg.Width, h: cfg.Height}
	pic.thumbWidth = min(thumbMaxWidth, max(8, thumbHeight*float64(cfg.Width)/float64(cfg.Height)))
	if pic.thumb, err = pngURI(shrink(src, thumbMaxWidth*thumbScale, thumbHeight*thumbScale)); err != nil {
		return nil, err
	}
	if full := shrink(src, fullSide, fullSide); full != src {
		pic.full, err = pngURI(full)
	} else {
		pic.full = dataURI(data) // small enough as it came
	}
	return pic, err
}

// shrink scales src down to fit in maxW by maxH, each pixel the average of the ones
// it replaces, and returns src itself when it fits already. Averaging and not
// sampling, because these are mostly charts and screenshots, whose one-pixel lines
// a sample misses. The colours are premultiplied (image.RGBA), so a see-through
// edge averages without a dark fringe.
func shrink(src *image.RGBA, maxW, maxH int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	k := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	if k >= 1 {
		return src
	}
	dw, dh := max(1, int(float64(w)*k)), max(1, int(float64(h)*k))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		y0, y1 := y*h/dh, max(y*h/dh+1, (y+1)*h/dh)
		for x := range dw {
			x0, x1 := x*w/dw, max(x*w/dw+1, (x+1)*w/dw)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i, v := range row {
					sum[i&3] += int(v)
				}
			}
			n := (y1 - y0) * (x1 - x0)
			for i, v := range sum {
				dst.Pix[y*dst.Stride+x*4+i] = uint8(v / n)
			}
		}
	}
	return dst
}

func pngURI(img image.Image) (string, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return "", err
	}
	return dataURI(b.Bytes()), nil
}

func dataURI(file []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(file)
}

// errOffline is a fetch with no connection to make it over.
var errOffline = errors.New("not connected")

// PaneImage fetches one picture from the desk this connection is on, with the
// credential and the pin the socket was dialled with.
func (c *Connection) PaneImage(ctx context.Context, pane uint32, key string) ([]byte, error) {
	if c.Live() == nil {
		return nil, errOffline
	}
	endpoint := c.Info().Endpoint
	token, _, _ := c.store.ReadToken(endpoint.ID)
	pin, _, _ := c.store.ReadPin(endpoint.ID)
	return catsclient.FetchPaneImage(ctx, endpoint, pane, key,
		catsclient.DialOptions{Token: catsclient.BearerFor(token), StoredPin: pin})
}

// pictureStrip is the row of thumbnails over the terminal, nil when there are none.
func pictureStrip(ctx *core.Context, pics []shownPicture, open func(*picture)) core.View {
	if len(pics) == 0 {
		return nil
	}
	items := []core.PropsAndChildren{
		core.Gap(8),
		core.PaddingHorizontal(12),
		core.PaddingVertical(6),
		core.AlignItemsProp(core.AlignItemsCenter),
	}
	for i, s := range pics {
		name := "Picture"
		if len(pics) > 1 {
			name = fmt.Sprintf("Picture %d of %d", i+1, len(pics))
		}
		if s.pic == nil {
			// The room it will take, near enough, so the strip doesn't jump when it comes.
			items = append(items, core.Box(
				core.Width(layoutLength(thumbHeight)), core.Height(layoutLength(thumbHeight)),
				core.FlexShrink(0), core.Padding(0), core.BorderRadius(4),
				core.BackgroundColor(ctx.Theme().Colors.BorderColor()),
				core.AccessibilityRole(core.RoleImg),
				core.AccessibilityLabel(name+", loading"),
			))
			continue
		}
		pic := s.pic
		items = append(items, core.Box(
			core.OnClick(func() { open(pic) }),
			core.AccessibilityRole(core.RoleButton),
			core.AccessibilityLabel(fmt.Sprintf("%s, %d by %d pixels", name, pic.w, pic.h)),
			core.AccessibilityHint("Opens it at full size"),
			core.FlexShrink(0), core.Padding(0),
			core.ImageWithMode(pic.thumb, core.ContentModeFit,
				core.Width(layoutLength(pic.thumbWidth)), core.Height(layoutLength(thumbHeight)),
				core.BorderRadius(4),
				core.AccessibilityHidden(), // the button around it says it
			),
		))
	}
	// Sideways, for a pane with more of them than the screen is wide.
	return core.Scroll(
		core.Horizontal(),
		core.FlexShrink(0),
		core.Padding(0),
		core.BackgroundColor(ctx.Theme().Colors.Surface),
		core.Row(items...),
	)
}

// pictureViewer is the opened picture over the screen, nil when none is open and none
// could be. It is in the tree, hidden, from the moment there is a strip, because a
// Modal is shown by a change to one the host already has. The large version goes over
// the bridge only while it is open.
func pictureViewer(pic *picture, strip bool, height float64, onClose func()) core.View {
	if pic == nil && !strip {
		return nil
	}
	box := comps.Lightbox{OnDismiss: onClose, Height: height}
	if pic != nil {
		box.Open, box.Src = true, pic.full
		box.Alt = fmt.Sprintf("Picture, %d by %d pixels", pic.w, pic.h)
	}
	return box
}
