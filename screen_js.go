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

// setupScreen fixes the browser build's terminal at 120x40 cells (FR-16):
// the page scales the canvas, not the grid. It also turns on focus events,
// which the page sends when the game gains or loses the keyboard, scrolls
// out of view or its tab is hidden; the game pauses while unfocused (D-014).
func setupScreen(scr tcell.Screen) {
	scr.SetSize(120, 40)
	scr.EnableFocus()
}

// onGlyph tells the page the glyph mode, so it can size cells for it.
func onGlyph(g render.Glyph) {
	if f := js.Global().Get("setGlyphMode"); f.Type() == js.TypeFunction {
		f.Invoke(g.String())
	}
}
