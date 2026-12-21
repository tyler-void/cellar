//go:build !js

package main

import (
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/render"
)

// setupScreen: in a terminal the game follows the window and never pauses.
func setupScreen(tcell.Screen) {}

// onGlyph: a terminal needs no news of glyph switches.
var onGlyph func(render.Glyph)

// fixedGlyph: in a terminal, O switches between half-blocks and octants.
const fixedGlyph = false

// newScreen opens the terminal through a GuardedTty, so the ANSI presenter
// and tcell never write at the same time. With detect set it first asks the
// terminal which glyphs to use (detectGlyph). If the tty cannot be opened
// that way, it falls back to tcell's default screen (and the tcell
// presenter) with half-blocks.
func newScreen(detect bool) (tcell.Screen, *render.GuardedTty, render.Glyph, error) {
	if tty, err := tcell.NewDevTty(); err == nil {
		gl := render.Half
		if detect {
			gl = detectGlyph(tty)
		}
		guard := render.NewGuardedTty(tty)
		if scr, err := tcell.NewTerminfoScreenFromTty(guard); err == nil {
			return scr, guard, gl, nil
		}
	}
	scr, err := tcell.NewScreen()
	return scr, nil, render.Half, err
}

// termQueryLimit is how long detectGlyph waits for the terminal's reply
// (spec 003 D-013). A reply that comes later reaches tcell as key presses:
// with 200 ms, a reply 300 ms late opened the info line ("kitty(0.51.1)"
// holds an i) or started the game flying with octants on ("ghostty 1.2.0").
// Terminals answer DA1 at once, so the full second is spent only on one that
// is slow or does not answer at all.
const termQueryLimit = time.Second

// detectGlyph asks the terminal who it is before tcell starts reading input
// (spec 003 D-009): it sends XTVERSION and DA1 on the tty and reads until the
// DA1 reply is in, or termQueryLimit has passed. kitty 0.40.0 or newer gets
// octants, anything else half-blocks.
func detectGlyph(tty tcell.Tty) render.Glyph {
	if err := tty.Start(); err != nil {
		return render.Half
	}
	defer func() { _ = tty.Stop() }()
	if _, err := tty.Write([]byte(render.TermQuery)); err != nil {
		return render.Half
	}
	got := make(chan render.Glyph, 1)
	go func() {
		var reply []byte
		chunk := make([]byte, 256)
		for {
			n, err := tty.Read(chunk)
			reply = append(reply, chunk[:n]...)
			if gl, _, done := render.ParseTermReply(reply); done {
				got <- gl
				return
			}
			if err != nil {
				got <- render.Half
				return
			}
		}
	}()
	select {
	case gl := <-got:
		return gl
	case <-time.After(termQueryLimit):
		_ = tty.Drain() // wakes the blocked Read
		<-got
		return render.Half
	}
}
