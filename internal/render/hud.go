package render

import (
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

var helpLines = [...]string{
	"WASD move  SPACE jump/up  C down  Arrows look",
	"F/Enter break  R place  Q/E or 1-9 select",
	"G walk/fly  L lighting  ",
}

// GlyphHelp and QuitHelp finish the last help line: the O key, and what Esc
// does. The browser build changes both: it has no octants (at the scale a
// single thread can render, they show no more than half-blocks), and Esc
// releases the keyboard instead of quitting.
var (
	GlyphHelp = "O octants  "
	QuitHelp  = "ESC quit"
)

// HUD text uses the terminal's palette on its default background, as it did
// when the HUD drew on the tcell screen (tcell.ColorYellow, ColorGray and
// ColorWhite are palette colours 11, 8 and 15), so it follows the user's theme.
// In a Cell, FgPal is the palette index plus one.
const (
	palYellow = 11 + 1
	palGray   = 8 + 1
	palWhite  = 15 + 1
)

// text is a HUD text cell: rune r in palette colour pal on the default
// background.
func text(r rune, pal uint8, bold bool) Cell {
	return Cell{Rune: r, FgPal: pal, BgDefault: true, Bold: bold}
}

// HUDState is the per-frame overlay state.
type HUDState struct {
	Selected world.Block
	Targeted bool      // a block is in reach (cursor "can interact" state)
	Flying   bool      // movement mode
	Lit      bool      // lighting on/off
	Pos      geom.Vec3 // player position
	ShowHelp bool

	// The info line (spec 003 FR-23), off by default: cells, glyph mode,
	// pixels, render scale and the last frame's time.
	ShowInfo bool
	Scale    float64 // render scale, 1, 0.75 or 0.5
	FrameMs  float64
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
		b.SetOverlay(cx-1, cy, text('[', palYellow, true))
		b.SetOverlay(cx, cy, text('+', palYellow, true))
		b.SetOverlay(cx+1, cy, text(']', palYellow, true))
	} else {
		b.SetOverlay(cx, cy, text('·', palGray, false))
	}

	// Selected-block swatch + status line (mode, lighting, position).
	col := BlockColor(st.Selected)
	b.SetOverlay(1, h-1, Cell{Rune: ' ', Bg: col})
	b.SetOverlay(2, h-1, Cell{Rune: ' ', Bg: col})

	x := drawString(b, 4, h-1, st.Selected.Name(), palWhite)
	x = drawString(b, x, h-1, "  [", palWhite)
	if st.Flying {
		x = drawString(b, x, h-1, "FLY", palWhite)
	} else {
		x = drawString(b, x, h-1, "WALK", palWhite)
	}
	x = drawString(b, x, h-1, "]  light:", palWhite)
	if st.Lit {
		x = drawString(b, x, h-1, "on", palWhite)
	} else {
		x = drawString(b, x, h-1, "off", palWhite)
	}
	x = drawString(b, x, h-1, "  ", palWhite)
	x = drawInt(b, x, h-1, int(st.Pos.X), palWhite)
	x = drawString(b, x, h-1, ",", palWhite)
	x = drawInt(b, x, h-1, int(st.Pos.Y), palWhite)
	x = drawString(b, x, h-1, ",", palWhite)
	drawInt(b, x, h-1, int(st.Pos.Z), palWhite)

	if st.ShowInfo {
		drawInfo(b, 1, h-2, st)
	}

	if st.ShowHelp {
		for i, line := range helpLines {
			x := drawString(b, 1, i, line, palYellow)
			if i == len(helpLines)-1 {
				x = drawString(b, x, i, GlyphHelp, palYellow)
				x = drawString(b, x, i, "I info  H help  ", palYellow)
				drawString(b, x, i, QuitHelp, palYellow)
			}
		}
	} else {
		drawString(b, 1, 0, "H: help", palGray)
	}
}

// drawInfo writes "430x90 cells  octant 860x360 px  scale 75%  12.3 ms".
func drawInfo(b *Buffer, x, y int, st HUDState) {
	x = drawInt(b, x, y, b.Cols(), palWhite)
	x = drawString(b, x, y, "x", palWhite)
	x = drawInt(b, x, y, b.Rows(), palWhite)
	x = drawString(b, x, y, " cells  ", palWhite)
	x = drawString(b, x, y, b.Glyph().String(), palWhite)
	x = drawString(b, x, y, " ", palWhite)
	x = drawInt(b, x, y, b.W, palWhite)
	x = drawString(b, x, y, "x", palWhite)
	x = drawInt(b, x, y, b.H, palWhite)
	x = drawString(b, x, y, " px  scale ", palWhite)
	x = drawInt(b, x, y, int(st.Scale*100+0.5), palWhite)
	x = drawString(b, x, y, "%  ", palWhite)
	tenths := int(st.FrameMs*10 + 0.5)
	x = drawInt(b, x, y, tenths/10, palWhite)
	x = drawString(b, x, y, ".", palWhite)
	x = drawInt(b, x, y, tenths%10, palWhite)
	drawString(b, x, y, " ms", palWhite)
}

// drawString writes s from (x, y), one cell per rune, and returns the column
// after it.
func drawString(b *Buffer, x, y int, s string, pal uint8) int {
	for _, r := range s {
		b.SetOverlay(x, y, text(r, pal, false))
		x++
	}
	return x
}

// drawInt writes v in decimal from (x, y) and returns the column after it.
// int(f) truncates toward zero, as strconv.Itoa(int(f)) did before.
func drawInt(b *Buffer, x, y, v int, pal uint8) int {
	if v < 0 {
		b.SetOverlay(x, y, text('-', pal, false))
		x++
		v = -v
	}
	div := 1
	for v/div >= 10 {
		div *= 10
	}
	for ; div > 0; div /= 10 {
		b.SetOverlay(x, y, text(rune('0'+v/div%10), pal, false))
		x++
	}
	return x
}
