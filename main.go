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
//	-yaw R                    where the player first looks, in radians
//	                          (default 4.8, game.FirstViewYaw; 0 faces +Z)
package main

import (
	"flag"
	"log"

	"github.com/tyler-void/cellar/internal/game"
	"github.com/tyler-void/cellar/internal/render"
)

func main() {
	present := flag.String("present", render.PresentAuto, "auto, ansi or tcell")
	tol := flag.Int("tol", 0, "ansi presenter colour tolerance, 0 = lossless")
	glyphFlag := flag.String("glyph", "auto", "auto, half or octant")
	scaleFlag := flag.String("scale", "auto", "auto, 1, 0.75 or 0.5")
	yaw := flag.Float64("yaw", game.FirstViewYaw, "where the player first looks, in radians (0 faces +Z)")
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

	setupScreen(scr)
	scr.HideCursor()
	scr.Clear()

	cols, rows := scr.Size()
	g := game.New(scr, cols, rows, game.Options{Present: *present, Tol: *tol, Glyph: gl, Scale: sc, OnGlyph: onGlyph, FixedGlyph: fixedGlyph, StartYaw: *yaw})
	g.Run()
}
