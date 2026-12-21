package render

import (
	"math"

	"github.com/tyler-void/cellar/internal/geom"
)

// upperHalfBlock renders the top half of a cell in the foreground color and the
// bottom half in the background color, giving two independently-colored pixels
// per terminal cell.
const upperHalfBlock = '▀'

var infDepth = float32(math.Inf(1))

// Cell is one terminal cell as it should finally look. A scene cell has Rune
// 0: it shows two pixels, Fg on top and Bg below, and the presenter picks the
// glyph (half-block, the swapped half-block, a space or a full block, which
// all look the same). An overlay cell (the HUD) shows Rune in Fg on Bg.
//
// Overlay cells may use the terminal's own theme instead of RGB: FgPal n > 0
// makes the foreground the terminal's palette colour n-1 (Fg is then zero),
// and BgDefault makes the background the terminal's default background (Bg
// is then zero). The HUD does, so it keeps the colours of the user's theme
// (scripts/demo-take.sh relies on that). Scene cells are always RGB.
type Cell struct {
	Rune      rune
	Fg, Bg    geom.RGB
	FgPal     uint8
	BgDefault bool
	Bold      bool
}

// Buffer is the shared render target. Color and Depth are flat slices indexed
// y*W+x, allocated once and reused every frame (only Resize reallocates). Depth
// holds perpendicular (camera-Z) distance; smaller is nearer.
//
// The overlay holds the HUD, one Cell per terminal cell (Rune 0 = nothing).
// Clear empties it, the HUD writes it, and a presenter resolves each cell once
// with Cell, so text that moves or disappears needs no special handling
// (spec 003 FR-8).
type Buffer struct {
	W, H  int // pixel dimensions; H == rows*2
	Color []geom.RGB
	Depth []float32

	overlay []Cell // cy*W+cx
}

// NewBuffer creates a buffer sized for a cols×rows terminal.
func NewBuffer(cols, rows int) *Buffer {
	b := &Buffer{}
	b.Resize(cols, rows)
	return b
}

// Cols and Rows give the size in terminal cells.
func (b *Buffer) Cols() int { return b.W }
func (b *Buffer) Rows() int { return b.H / 2 }

// Resize (re)sizes the buffer to cols×rows terminal cells. This is the only
// method that allocates; it reuses the existing backing array when it is large
// enough so resizing down never re-allocates.
func (b *Buffer) Resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	b.W = cols
	b.H = rows * 2
	n := b.W * b.H
	if cap(b.Color) < n {
		b.Color = make([]geom.RGB, n)
		b.Depth = make([]float32, n)
	} else {
		b.Color = b.Color[:n]
		b.Depth = b.Depth[:n]
	}
	if cells := cols * rows; cap(b.overlay) < cells {
		b.overlay = make([]Cell, cells)
	} else {
		b.overlay = b.overlay[:cells]
		clear(b.overlay)
	}
}

// Clear resets every pixel to sky, every depth to +Inf and empties the
// overlay. The loops lower to fast memsets and allocate nothing.
func (b *Buffer) Clear(sky geom.RGB) {
	for i := range b.Color {
		b.Color[i] = sky
	}
	for i := range b.Depth {
		b.Depth[i] = infDepth
	}
	clear(b.overlay)
}

// TestSet writes color c at pixel (x,y) iff depth z is nearer than what is
// already there. Out-of-range pixels are ignored (clipping).
func (b *Buffer) TestSet(x, y int, z float32, c geom.RGB) {
	if x < 0 || x >= b.W || y < 0 || y >= b.H {
		return
	}
	i := y*b.W + x
	if z < b.Depth[i] {
		b.Depth[i] = z
		b.Color[i] = c
	}
}

// SetOverlay puts c over terminal cell (cx, cy) for this frame. c.Rune must
// not be 0. Out-of-range cells are ignored.
func (b *Buffer) SetOverlay(cx, cy int, c Cell) {
	if cx < 0 || cx >= b.W || cy < 0 || cy >= b.H/2 || c.Rune == 0 {
		return
	}
	b.overlay[cy*b.W+cx] = c
}

// Cell resolves terminal cell (cx, cy): the overlay if one is set, otherwise
// the scene's two pixels. The cell must be in range.
func (b *Buffer) Cell(cx, cy int) Cell {
	if o := b.overlay[cy*b.W+cx]; o.Rune != 0 {
		return o
	}
	return Cell{Fg: b.Color[2*cy*b.W+cx], Bg: b.Color[(2*cy+1)*b.W+cx]}
}
