//go:build js && wasm

package main

import (
	"syscall/js"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/glyph"
	"github.com/tyler-void/cellar/internal/render"
)

// init tells the page what Esc does here, and gives it the octant table
// (character -> pattern), so the canvas can draw octants as rectangles when
// the O key switches to them.
func init() {
	render.QuitHelp = "ESC releases keys"
	masks := make(map[string]any, 256)
	for p, r := range glyph.Octant {
		masks[string(r)] = p
	}
	js.Global().Set("octantMasks", js.ValueOf(masks))
}

// newScreen in the browser (spec 003 FR-15): tcell's web screen, which draws
// through the page's JavaScript. It has no tty, so the game uses the tcell
// presenter, and no terminal to ask, so half-blocks (FR-18).
func newScreen(bool) (tcell.Screen, *render.GuardedTty, render.Glyph, error) {
	scr, err := tcell.NewScreen()
	return scr, nil, render.Half, err
}

// fixedSize is the browser build's terminal size (FR-16): 120x40 cells,
// whatever the page's size; the page scales the canvas, not the grid.
func fixedSize() (cols, rows int, ok bool) { return 120, 40, true }
