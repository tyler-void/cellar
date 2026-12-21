//go:build !js

package main

import (
	"bytes"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/render"
)

// slowTty is a tcell.Tty standing in for a terminal that answers the
// XTVERSION + DA1 query after a delay. Read blocks until reply bytes arrive
// or Drain is called, as /dev/tty does.
type slowTty struct {
	delay time.Duration
	reply []byte

	mu       sync.Mutex
	pending  []byte
	arrived  chan struct{}
	drained  chan struct{}
	drainOne sync.Once
}

func newSlowTty(delay time.Duration, reply string) *slowTty {
	return &slowTty{delay: delay, reply: []byte(reply), arrived: make(chan struct{}, 1), drained: make(chan struct{})}
}

func (t *slowTty) Start() error        { return nil }
func (t *slowTty) Stop() error         { return nil }
func (t *slowTty) Close() error        { return nil }
func (t *slowTty) NotifyResize(func()) {}
func (t *slowTty) WindowSize() (tcell.WindowSize, error) {
	return tcell.WindowSize{Width: 80, Height: 24}, nil
}
func (t *slowTty) Drain() error { t.drainOne.Do(func() { close(t.drained) }); return nil }

func (t *slowTty) Write(p []byte) (int, error) {
	if bytes.Equal(p, []byte(render.TermQuery)) && len(t.reply) > 0 {
		go func() {
			time.Sleep(t.delay)
			t.mu.Lock()
			t.pending = append(t.pending, t.reply...)
			t.mu.Unlock()
			select {
			case t.arrived <- struct{}{}:
			default:
			}
		}()
	}
	return len(p), nil
}

func (t *slowTty) Read(p []byte) (int, error) {
	for {
		t.mu.Lock()
		if len(t.pending) > 0 {
			n := copy(p, t.pending)
			t.pending = t.pending[n:]
			t.mu.Unlock()
			return n, nil
		}
		t.mu.Unlock()
		select {
		case <-t.arrived:
		case <-t.drained:
			return 0, os.ErrDeadlineExceeded
		}
	}
}

// left reports reply bytes nobody read: they would reach tcell as keys.
func (t *slowTty) left() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.pending)
}

// TestDetectGlyphSlowReply is spec 003 D-013: a terminal that answers 300 ms
// or 900 ms late is still read in full before tcell starts, so its reply
// picks the glyph and none of it is left over to be taken as key presses.
// A terminal that never answers costs one second and gets half-blocks.
func TestDetectGlyphSlowReply(t *testing.T) {
	const kitty = "\x1bP>|kitty(0.51.1)\x1b\\\x1b[?62;c"
	const ghostty = "\x1bP>|ghostty 1.2.0\x1b\\\x1b[?62;22c"
	for _, c := range []struct {
		name  string
		delay time.Duration
		reply string
		want  render.Glyph
	}{
		{"kitty 300 ms late", 300 * time.Millisecond, kitty, render.Octants},
		{"ghostty 300 ms late", 300 * time.Millisecond, ghostty, render.Half},
		{"kitty 900 ms late", 900 * time.Millisecond, kitty, render.Octants},
		{"no answer", 0, "", render.Half},
	} {
		t.Run(c.name, func(t *testing.T) {
			tty := newSlowTty(c.delay, c.reply)
			start := time.Now()
			got := detectGlyph(tty)
			took := time.Since(start)
			if got != c.want {
				t.Errorf("glyph %v, want %v", got, c.want)
			}
			if n := tty.left(); n != 0 {
				t.Errorf("%d reply bytes left unread; tcell would read them as keys", n)
			}
			if c.reply == "" && (took < termQueryLimit || took > termQueryLimit+500*time.Millisecond) {
				t.Errorf("no answer took %v; want about %v", took, termQueryLimit)
			}
			if c.reply != "" && took > c.delay+300*time.Millisecond {
				t.Errorf("a reply %v late took %v to read", c.delay, took)
			}
		})
	}
}
