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
package main

import (
	"flag"
	"log"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/game"
	"github.com/tyler-void/cellar/internal/render"
)

func main() {
	present := flag.String("present", render.PresentAuto, "auto, ansi or tcell")
	tol := flag.Int("tol", 0, "ansi presenter colour tolerance, 0 = lossless")
	flag.Parse()
	switch *present {
	case render.PresentAuto, render.PresentANSI, render.PresentTcell:
	default:
		log.Fatalf("-present must be auto, ansi or tcell, not %q", *present)
	}

	scr, guard, err := newScreen()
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
	g := game.New(scr, cols, rows, game.Options{Present: *present, Tol: *tol})
	g.Run()
}

// newScreen opens the terminal through a GuardedTty, so the ANSI presenter
// and tcell never write at the same time. If the tty cannot be opened that
// way, it falls back to tcell's default screen (and the tcell presenter).
func newScreen() (tcell.Screen, *render.GuardedTty, error) {
	if tty, err := tcell.NewDevTty(); err == nil {
		guard := render.NewGuardedTty(tty)
		if scr, err := tcell.NewTerminfoScreenFromTty(guard); err == nil {
			return scr, guard, nil
		}
	}
	scr, err := tcell.NewScreen()
	return scr, nil, err
}
