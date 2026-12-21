package render

import (
	"strconv"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

var helpLines = []string{
	"WASD move  SPACE jump/up  C down  Arrows look",
	"F/Enter break  R place  Q/E or 1-9 select",
	"G walk/fly  L lighting  H help  ESC quit",
}

// HUDState is the per-frame overlay state.
type HUDState struct {
	Selected world.Block
	Targeted bool      // a block is in reach (cursor "can interact" state)
	Flying   bool      // movement mode
	Lit      bool      // lighting on/off
	Pos      geom.Vec3 // player position
	ShowHelp bool
}

// pen draws HUD cells and marks each one in the buffer, so the next Present
// repaints it from the scene before the HUD draws again.
type pen struct {
	scr tcell.Screen
	b   *Buffer
}

func (p pen) set(x, y int, r rune, st tcell.Style) {
	p.scr.SetContent(x, y, r, nil, st)
	p.b.Touch(x, y)
}

// RenderHUD draws the flat overlay directly to terminal cells after the 3D scene
// has been presented, so it always sits on top (Pass D). Every cell it draws is
// marked in b, so text that moves or disappears is cleared on the next frame.
func RenderHUD(scr tcell.Screen, b *Buffer, st HUDState) {
	p := pen{scr: scr, b: b}
	w, h := scr.Size()
	if w == 0 || h == 0 {
		return
	}
	cx, cy := w/2, h/2

	// Two-state aiming cursor: bright brackets when a block is targeted,
	// a dim dot when nothing is in reach.
	if st.Targeted {
		bright := tcell.StyleDefault.Foreground(tcell.ColorYellow).Bold(true)
		p.set(cx-1, cy, '[', bright)
		p.set(cx, cy, '+', bright)
		p.set(cx+1, cy, ']', bright)
	} else {
		dim := tcell.StyleDefault.Foreground(tcell.ColorGray)
		p.set(cx, cy, '·', dim)
	}

	// Selected-block swatch + status line (mode, lighting, position).
	col := BlockColor(st.Selected)
	swatch := tcell.StyleDefault.Background(tcell.NewRGBColor(int32(col.R), int32(col.G), int32(col.B)))
	label := tcell.StyleDefault.Foreground(tcell.ColorWhite)
	p.set(1, h-1, ' ', swatch)
	p.set(2, h-1, ' ', swatch)

	mode := "WALK"
	if st.Flying {
		mode = "FLY"
	}
	lit := "off"
	if st.Lit {
		lit = "on"
	}
	status := st.Selected.Name() + "  [" + mode + "]  light:" + lit + "  " +
		itoa(st.Pos.X) + "," + itoa(st.Pos.Y) + "," + itoa(st.Pos.Z)
	drawString(p, 4, h-1, status, label)

	if st.ShowHelp {
		hint := tcell.StyleDefault.Foreground(tcell.ColorYellow)
		for i, line := range helpLines {
			drawString(p, 1, i, line, hint)
		}
	} else {
		drawString(p, 1, 0, "H: help", tcell.StyleDefault.Foreground(tcell.ColorGray))
	}
}

func itoa(f float64) string { return strconv.Itoa(int(f)) }

func drawString(p pen, x, y int, s string, st tcell.Style) {
	for i, r := range s {
		p.set(x+i, y, r, st)
	}
}
