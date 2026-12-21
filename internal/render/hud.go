package render

import (
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

var helpLines = [...]string{
	"WASD move  SPACE jump/up  C down  Arrows look",
	"F/Enter break  R place  Q/E or 1-9 select",
	"G walk/fly  L lighting  H help  ESC quit",
}

// HUD colours. They are the RGB values tcell gives its named colours Yellow,
// Gray and White, on black, the default background of kitty, the test
// terminal. Before spec 003 FR-8 the HUD used the terminal's own palette
// and default background; now every cell carries explicit RGB, so both
// presenters draw it the same way.
var (
	hudYellow = geom.RGB{R: 255, G: 255, B: 0}
	hudGray   = geom.RGB{R: 128, G: 128, B: 128}
	hudWhite  = geom.RGB{R: 255, G: 255, B: 255}
	hudBack   = geom.RGB{}
)

// HUDState is the per-frame overlay state.
type HUDState struct {
	Selected world.Block
	Targeted bool      // a block is in reach (cursor "can interact" state)
	Flying   bool      // movement mode
	Lit      bool      // lighting on/off
	Pos      geom.Vec3 // player position
	ShowHelp bool
}

// RenderHUD writes the flat overlay into b's overlay layer (Pass D). The
// presenter puts it on top of the scene; cells the HUD stops drawing go back
// to the scene by themselves on the next frame. It allocates nothing: no
// strings are built, numbers are written digit by digit.
func RenderHUD(b *Buffer, st HUDState) {
	w, h := b.Cols(), b.Rows()
	cx, cy := w/2, h/2

	// Two-state aiming cursor: bright brackets when a block is targeted,
	// a dim dot when nothing is in reach.
	if st.Targeted {
		b.SetOverlay(cx-1, cy, '[', hudYellow, hudBack, true)
		b.SetOverlay(cx, cy, '+', hudYellow, hudBack, true)
		b.SetOverlay(cx+1, cy, ']', hudYellow, hudBack, true)
	} else {
		b.SetOverlay(cx, cy, '·', hudGray, hudBack, false)
	}

	// Selected-block swatch + status line (mode, lighting, position).
	col := BlockColor(st.Selected)
	b.SetOverlay(1, h-1, ' ', hudWhite, col, false)
	b.SetOverlay(2, h-1, ' ', hudWhite, col, false)

	x := drawString(b, 4, h-1, st.Selected.Name(), hudWhite)
	x = drawString(b, x, h-1, "  [", hudWhite)
	if st.Flying {
		x = drawString(b, x, h-1, "FLY", hudWhite)
	} else {
		x = drawString(b, x, h-1, "WALK", hudWhite)
	}
	x = drawString(b, x, h-1, "]  light:", hudWhite)
	if st.Lit {
		x = drawString(b, x, h-1, "on", hudWhite)
	} else {
		x = drawString(b, x, h-1, "off", hudWhite)
	}
	x = drawString(b, x, h-1, "  ", hudWhite)
	x = drawInt(b, x, h-1, int(st.Pos.X), hudWhite)
	x = drawString(b, x, h-1, ",", hudWhite)
	x = drawInt(b, x, h-1, int(st.Pos.Y), hudWhite)
	x = drawString(b, x, h-1, ",", hudWhite)
	drawInt(b, x, h-1, int(st.Pos.Z), hudWhite)

	if st.ShowHelp {
		for i, line := range helpLines {
			drawString(b, 1, i, line, hudYellow)
		}
	} else {
		drawString(b, 1, 0, "H: help", hudGray)
	}
}

// drawString writes s from (x, y), one cell per rune, and returns the column
// after it.
func drawString(b *Buffer, x, y int, s string, fg geom.RGB) int {
	for _, r := range s {
		b.SetOverlay(x, y, r, fg, hudBack, false)
		x++
	}
	return x
}

// drawInt writes v in decimal from (x, y) and returns the column after it.
// int(f) truncates toward zero, as strconv.Itoa(int(f)) did before.
func drawInt(b *Buffer, x, y, v int, fg geom.RGB) int {
	if v < 0 {
		b.SetOverlay(x, y, '-', fg, hudBack, false)
		x++
		v = -v
	}
	div := 1
	for v/div >= 10 {
		div *= 10
	}
	for ; div > 0; div /= 10 {
		b.SetOverlay(x, y, rune('0'+v/div%10), fg, hudBack, false)
		x++
	}
	return x
}
