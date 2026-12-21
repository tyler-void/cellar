// Command cellar is a first-person voxel world rendered in the terminal. The
// world is drawn by a per-pixel voxel raycaster and entities/overlays by a
// triangle rasterizer, both sharing one depth buffer.
//
// Controls: WASD move, SPACE/C up/down, arrows look, F/Enter break, R place,
// Q/E or 1-9 select block, G walk/fly, L lighting, H toggle help, ESC quit.
//
// Flags:
//
//	-present auto|ansi|tcell  how frames reach the terminal (default auto:
//	                          ansi on a true-colour tty, else tcell)
//	-tol N                    ansi only: skip a cell while every colour
//	                          channel is within N of what is on screen
//	                          (default 0, lossless)
//	-glyph auto|half|octant   pixels per cell: half-blocks (1×2) or octants
//	                          (2×4); auto asks the terminal and picks octants
//	                          for kitty 0.40.0 or newer. O switches live.
//	-scale auto|1|0.75|0.5    render scale; auto lowers it when frames run
//	                          long and raises it when they fit again
package main

import (
	"flag"
	"log"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/game"
	"github.com/tyler-void/cellar/internal/render"
)

func main() {
	present := flag.String("present", render.PresentAuto, "auto, ansi or tcell")
	tol := flag.Int("tol", 0, "ansi presenter colour tolerance, 0 = lossless")
	glyphFlag := flag.String("glyph", "auto", "auto, half or octant")
	scaleFlag := flag.String("scale", "auto", "auto, 1, 0.75 or 0.5")
	flag.Parse()
	switch *present {
	case render.PresentAuto, render.PresentANSI, render.PresentTcell:
	default:
		log.Fatalf("-present must be auto, ansi or tcell, not %q", *present)
	}
	scale := map[string]float64{"auto": 0, "1": 1, "0.75": 0.75, "0.5": 0.5}
	sc, ok := scale[*scaleFlag]
	if !ok {
		log.Fatalf("-scale must be auto, 1, 0.75 or 0.5, not %q", *scaleFlag)
	}
	var gl render.Glyph
	switch *glyphFlag {
	case "half":
		gl = render.Half
	case "octant":
		gl = render.Octants
	case "auto":
	default:
		log.Fatalf("-glyph must be auto, half or octant, not %q", *glyphFlag)
	}

	scr, guard, detected, err := newScreen(*glyphFlag == "auto")
	if *glyphFlag == "auto" {
		gl = detected
	}
	if err != nil {
		log.Fatalf("create screen: %v", err)
	}
	if err := scr.Init(); err != nil {
		log.Fatalf("init screen: %v", err)
	}
	// Always restore the terminal, even on panic. Deferred calls run last
	// first: tcell must be able to write again before Fini restores the
	// terminal, so unmuting is deferred after Fini.
	defer scr.Fini()
	if guard != nil {
		defer guard.SetMuted(false)
	}

	scr.HideCursor()
	scr.Clear()

	cols, rows := scr.Size()
	g := game.New(scr, cols, rows, game.Options{Present: *present, Tol: *tol, Glyph: gl, Scale: sc})
	g.Run()
}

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
