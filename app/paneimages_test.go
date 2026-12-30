package catsapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rohanthewiz/cats/wire"
)

// pngOf is a w by h picture in one colour, as a file.
func pngOf(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// fakeImages is a desk's pictures, and a record of what was asked for. A key with no
// file answers an error.
type fakeImages struct {
	mu    sync.Mutex
	files map[string][]byte
	asked []string
	hold  chan struct{} // when set, a fetch waits for a value from it
}

func (f *fakeImages) fetch(_ context.Context, _ uint32, key string) ([]byte, error) {
	f.mu.Lock()
	f.asked = append(f.asked, key)
	data, hold := f.files[key], f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if data == nil {
		return nil, errors.New("404")
	}
	return data, nil
}

func (f *fakeImages) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, k := range f.asked {
		if k == key {
			n++
		}
	}
	return n
}

// eventually polls, since the fetching is on a goroutine of its own.
func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if is() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

func placed(id uint32, keys ...string) []wire.PaneImage {
	var out []wire.PaneImage
	for i, key := range keys {
		out = append(out, wire.PaneImage{ID: id + uint32(i), Key: key, W: 4, H: 2})
	}
	return out
}

func testImages(files map[string][]byte) (*paneImages, *fakeImages) {
	desk := &fakeImages{files: files}
	p := newPaneImages(desk.fetch, func() {})
	p.pause = time.Millisecond
	return p, desk
}

func TestAPictureIsFetchedOnceAndKept(t *testing.T) {
	p, desk := testImages(map[string][]byte{"aa": pngOf(t, 40, 20, color.White), "bb": pngOf(t, 10, 10, color.White)})
	// One picture in two pieces, and another.
	list := append(placed(1, "aa", "bb"), wire.PaneImage{ID: 1, Key: "aa", Y: 2})
	if got := p.show("d", 5, list, true); len(got) != 2 || got[0].pic != nil {
		t.Fatalf("before anything has come: %+v", got)
	}
	eventually(t, "both pictures", func() bool {
		got := p.show("d", 5, list, true)
		return got[0].pic != nil && got[1].pic != nil
	})
	got := p.show("d", 5, list, true)
	if a := got[0].pic; a.w != 40 || a.h != 20 || a.thumbWidth != 112 {
		t.Errorf("the first is %d by %d, %v wide in the strip; want 40 by 20 and 112", a.w, a.h, a.thumbWidth)
	}
	p.show("d", 5, nil, true)
	if got := p.show("d", 6, placed(9, "aa"), true); got[0].pic == nil {
		t.Error("the same picture in another pane had to be fetched again")
	}
	if n := desk.count("aa"); n != 1 {
		t.Errorf("fetched %d times", n)
	}
}

// An animation sends each frame under one number with a new key.
func TestTheLastFrameStaysUntilTheNextIsHere(t *testing.T) {
	p, desk := testImages(map[string][]byte{"01": pngOf(t, 1, 1, color.White), "02": pngOf(t, 2, 2, color.White), "04": pngOf(t, 4, 4, color.White)})
	eventually(t, "the first frame", func() bool { return p.show("d", 5, placed(1, "01"), true)[0].pic != nil })

	hold := make(chan struct{})
	desk.mu.Lock()
	desk.hold = hold
	desk.mu.Unlock()
	if got := p.show("d", 5, placed(1, "02"), true); got[0].pic == nil || got[0].pic.w != 1 {
		t.Fatalf("while the second loads: %+v, want the first", got[0].pic)
	}
	eventually(t, "the second asked for", func() bool { return desk.count("02") == 1 })
	// Two more come and go while the second is on its way. The third is never seen.
	p.show("d", 5, placed(1, "03"), true)
	p.show("d", 5, placed(1, "04"), true)
	close(hold)
	eventually(t, "the last frame", func() bool { return p.show("d", 5, placed(1, "04"), true)[0].pic.w == 4 })
	if n := desk.count("03"); n != 0 {
		t.Errorf("a frame that had gone was fetched %d times", n)
	}

	// The number means nothing in another pane.
	if got := p.show("d", 6, placed(1, "09"), false); got[0].pic != nil {
		t.Error("another pane's picture 1 was drawn as this one's")
	}
}

func TestAPictureThatFailsIsLeftAlone(t *testing.T) {
	p, desk := testImages(map[string][]byte{"aa": pngOf(t, 3, 3, color.White), "bad": []byte("<html>")})
	list := placed(1, "404", "bad", "aa")
	eventually(t, "only the good one", func() bool {
		got := p.show("d", 5, list, true)
		return len(got) == 1 && got[0].pic != nil
	})
	if a, b := desk.count("404"), desk.count("bad"); a != imageTries || b != imageTries {
		t.Errorf("tried %d and %d times, want %d each", a, b, imageTries)
	}
	desk.mu.Lock()
	order := strings.Join(desk.asked[:3], " ")
	desk.mu.Unlock()
	if order != "404 bad aa" {
		t.Errorf("asked for %s: a retry went before a picture not tried yet", order)
	}
	// Gone from the screen and back: worth asking again.
	p.show("d", 5, nil, true)
	p.show("d", 5, placed(1, "404"), true)
	eventually(t, "asked again", func() bool { return desk.count("404") > imageTries })
}

func TestNothingIsFetchedOffline(t *testing.T) {
	p, desk := testImages(map[string][]byte{"aa": pngOf(t, 3, 3, color.White)})
	p.show("d", 5, placed(1, "aa"), false)
	time.Sleep(20 * time.Millisecond)
	if n := desk.count("aa"); n != 0 {
		t.Fatalf("asked %d times with no connection", n)
	}
	eventually(t, "it after reconnecting", func() bool { return p.show("d", 5, placed(1, "aa"), true)[0].pic != nil })
}

func TestOldPicturesAreDropped(t *testing.T) {
	files := map[string][]byte{}
	keys := strings.Split("a b c d e f g h i j k l m n o p q r s t", " ")
	for _, key := range keys {
		files[key] = pngOf(t, 2, 2, color.White)
	}
	p, desk := testImages(files)
	// Each under a number of its own, as a file manager's previews are.
	for i, key := range keys {
		eventually(t, key, func() bool { return p.show("d", 5, placed(uint32(i+1), key), true)[0].pic != nil })
	}
	p.mu.Lock()
	n, used := len(p.have), len(p.used)
	p.mu.Unlock()
	if n != keptPictures || used != n {
		t.Errorf("%d kept and %d listed, want %d of each", n, used, keptPictures)
	}
	// More on the screen at once than are kept: none of them may go.
	eventually(t, "all of them", func() bool {
		for _, s := range p.show("d", 5, placed(1, keys...), true) {
			if s.pic == nil {
				return false
			}
		}
		return true
	})
	if n := desk.count("t"); n != 1 {
		t.Errorf("the newest was fetched %d times", n)
	}
}

// The two sizes: a large picture is averaged down for both, a small one goes as it is.
func TestPictureSizes(t *testing.T) {
	size := func(uri string) (int, int) {
		t.Helper()
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/png;base64,"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Width, cfg.Height
	}
	big, err := newPicture(pngOf(t, 4096, 1024, color.NRGBA{200, 100, 50, 255}))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(big.full); w != 2048 || h != 512 {
		t.Errorf("opened, it is %d by %d", w, h)
	}
	if w, h := size(big.thumb); w != 504 || h != 126 || big.thumbWidth != thumbMaxWidth {
		t.Errorf("its thumbnail is %d by %d, drawn %v wide", w, h, big.thumbWidth)
	}
	file := pngOf(t, 30, 20, color.White)
	small, err := newPicture(file)
	if err != nil {
		t.Fatal(err)
	}
	if small.full != dataURI(file) {
		t.Error("a small picture was encoded again")
	}

	// A file that claims a size no screen has is refused before it is decoded.
	claim := pngOf(t, 1, 1, color.White)
	copy(claim[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0}) // 65536 by 65536
	binary.BigEndian.PutUint32(claim[29:33], crc32.ChecksumIEEE(claim[12:29]))
	if _, err := newPicture(claim); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("a picture of 4 billion pixels: %v", err)
	}
}

func TestShrinkAverages(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for i := range 4 { // the left half red, and the right see-through
		src.SetRGBA(i%2, i/2, color.RGBA{255, 0, 0, 255})
	}
	src.SetRGBA(2, 0, color.RGBA{0, 0, 200, 200})
	got := shrink(src, 2, 1)
	if a, b := got.RGBAAt(0, 0), got.RGBAAt(1, 0); a != (color.RGBA{255, 0, 0, 255}) || b != (color.RGBA{0, 0, 50, 50}) {
		t.Errorf("got %v and %v", a, b)
	}
}

// On the screen: the strip comes with a picture, opens it, and goes with it.
func TestThePaneShowsItsPictures(t *testing.T) {
	h := newHarness(t, true)
	desk := &fakeImages{files: map[string][]byte{"aa": pngOf(t, 64, 32, color.NRGBA{10, 200, 30, 255})}}
	services.Images.fetch = desk.fetch
	s := h.connect()
	frame := frameFor(3, "$ icat")
	frame["images"] = []any{map[string]any{"id": 1, "key": "aa", "x": 0, "y": 1, "w": 6, "h": 1}}
	s.deliver(frame)
	h.waitFor("claude-opus-5")
	h.tap("claude-opus-5")
	h.waitFor("Picture, 64 by 32 pixels")
	if n := strings.Count(h.html(), "data:image/png"); n != 1 {
		t.Errorf("%d pictures in the tree, want the thumbnail only", n)
	}

	h.tap("Picture, 64 by 32 pixels")
	h.settle()
	if n := strings.Count(h.html(), "data:image/png"); n != 2 {
		t.Errorf("opened, %d pictures in the tree, want 2", n)
	}
	// The program clears its screen. What is open stays open; the strip goes.
	s.deliver(map[string]any{"t": "pane_diff", "pane": 3, "cells": []any{}, "images": []any{}})
	eventually(t, "the strip gone", func() bool { return strings.Count(h.html(), "data:image/png") == 1 })
	h.tap("Close")
	h.settle()
	if out := h.html(); strings.Contains(out, "data:image/png") || shows(out, "64 by 32") {
		t.Error("closed, and still in the tree")
	}
}
