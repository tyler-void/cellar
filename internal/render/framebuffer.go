package render

import (
	"math"

	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/glyph"
)

// upperHalfBlock is what the tcell presenter draws for a uniform scene cell.
const upperHalfBlock = '▀'

var infDepth = float32(math.Inf(1))

// Glyph is how many pixels a terminal cell shows (spec 003 FR-18).
type Glyph uint8

const (
	Half    Glyph = iota // 1×2 pixels per cell: ▀ and ▄
	Octants              // 2×4 pixels per cell: Unicode 16 octants, two colours per cell
)

// Size is the cell's width and height in pixels.
func (g Glyph) Size() (gx, gy int) {
	if g == Octants {
		return 2, 4
	}
	return 1, 2
}

func (g Glyph) String() string {
	if g == Octants {
		return "octant"
	}
	return "half"
}

// Cell is one terminal cell as it should finally look.
//
// A scene cell has Rune 0. It shows the octant pattern Mask (bit n-1 = octant
// n, numbered 1 2 / 3 4 / 5 6 / 7 8 from the top) in Fg on Bg; half-block mode
// uses the patterns 1234 and 5678 only. Scene cells are canonical (sceneCell),
// so two cells that look the same compare equal: a uniform cell has Mask 0
// and Fg == Bg, and otherwise octant 1 is always in Fg.
//
// An overlay cell (the HUD) shows Rune in Fg on Bg. It may use the
// terminal's own theme instead of RGB: FgPal n > 0 makes the foreground the
// terminal's palette colour n-1 (Fg is then zero), and BgDefault makes the
// background the terminal's default background (Bg is then zero). The HUD
// does, so it keeps the colours of the user's theme (scripts/demo-take.sh
// relies on that). Scene cells are always RGB.
type Cell struct {
	Rune      rune
	Mask      uint8
	Fg, Bg    geom.RGB
	FgPal     uint8
	BgDefault bool
	Bold      bool
}

// sceneCell builds the canonical scene cell for pattern mask in fg on bg.
func sceneCell(mask uint8, fg, bg geom.RGB) Cell {
	switch {
	case mask == glyph.Empty || fg == bg:
		return Cell{Fg: bg, Bg: bg}
	case mask == glyph.Full:
		return Cell{Fg: fg, Bg: fg}
	case mask&1 == 0:
		return Cell{Mask: ^mask, Fg: bg, Bg: fg}
	}
	return Cell{Mask: mask, Fg: fg, Bg: bg}
}

// Buffer is the shared render target. Color and Depth are flat slices indexed
// y*W+x, allocated on Resize and reused every frame. Depth holds perpendicular
// (camera-Z) distance; smaller is nearer.
//
// A buffer made with NewBuffer covers a grid of terminal cells, cols×rows,
// each showing gx×gy pixels for its Glyph. Its pixel arrays are sized for
// octants, so SetGlyph never allocates. The overlay holds the HUD, one Cell
// per terminal cell (Rune 0 = nothing); Clear empties it. Compose resolves
// every cell once, overlay or scene, into the cells a presenter reads
// (spec 003 FR-8, FR-20).
//
// A buffer made with NewSceneBuffer has pixels only, for rendering at a
// reduced scale (FR-22) before Upscale copies it onto a cell buffer.
type Buffer struct {
	W, H  int // pixels
	Color []geom.RGB
	Depth []float32

	// PixelAspect is a pixel's width over its height on screen; 1 means
	// square. The raycaster and rasterizer widen or narrow the view by it,
	// so blocks stay square whatever the cell shape (FR-21).
	PixelAspect float64

	cols, rows int
	glyph      Glyph
	overlay    []Cell // cy*cols+cx
	cells      []Cell // composed, cy*cols+cx
	composed   bool
}

// NewBuffer creates a half-block buffer for a cols×rows terminal.
func NewBuffer(cols, rows int) *Buffer {
	b := &Buffer{PixelAspect: 1}
	b.Resize(cols, rows)
	return b
}

// NewSceneBuffer creates a pixel-only buffer that can hold up to maxW×maxH
// pixels without allocating.
func NewSceneBuffer(maxW, maxH int) *Buffer {
	b := &Buffer{PixelAspect: 1}
	b.Color = make([]geom.RGB, maxW*maxH)
	b.Depth = make([]float32, maxW*maxH)
	b.ResizePixels(maxW, maxH)
	return b
}

// Cols and Rows give the size in terminal cells; Glyph the cell mode.
func (b *Buffer) Cols() int    { return b.cols }
func (b *Buffer) Rows() int    { return b.rows }
func (b *Buffer) Glyph() Glyph { return b.glyph }

// Resize (re)sizes the buffer to cols×rows terminal cells, keeping its glyph
// mode. It allocates only when the cells outgrow what the buffer can hold.
func (b *Buffer) Resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	b.cols, b.rows = cols, rows
	px := cols * 2 * rows * 4 // room for octants
	if cap(b.Color) < px {
		b.Color = make([]geom.RGB, px)
		b.Depth = make([]float32, px)
	}
	if n := cols * rows; cap(b.overlay) < n {
		b.overlay = make([]Cell, n)
		b.cells = make([]Cell, n)
	} else {
		b.overlay = b.overlay[:n]
		b.cells = b.cells[:n]
		clear(b.overlay)
	}
	b.SetGlyph(b.glyph)
}

// SetGlyph switches the cell mode. It never allocates.
func (b *Buffer) SetGlyph(g Glyph) {
	b.glyph = g
	gx, gy := g.Size()
	b.W, b.H = b.cols*gx, b.rows*gy
	b.Color = b.Color[:b.W*b.H]
	b.Depth = b.Depth[:b.W*b.H]
	b.composed = false
}

// ResizePixels sizes a scene buffer to w×h pixels. It allocates only past the
// capacity the buffer was made with.
func (b *Buffer) ResizePixels(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	b.W, b.H = w, h
	if cap(b.Color) < w*h {
		b.Color = make([]geom.RGB, w*h)
		b.Depth = make([]float32, w*h)
	}
	b.Color = b.Color[:w*h]
	b.Depth = b.Depth[:w*h]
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
	b.composed = false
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
	if cx < 0 || cx >= b.cols || cy < 0 || cy >= b.rows || c.Rune == 0 {
		return
	}
	b.overlay[cy*b.cols+cx] = c
	b.composed = false
}

// Compose resolves every cell on the calling goroutine. Pool.Compose does
// the same work across cores.
func (b *Buffer) Compose() {
	b.composeRows(0, b.rows)
	b.composed = true
}

// Cell returns the composed terminal cell (cx, cy), composing first if the
// buffer changed since. The cell must be in range.
func (b *Buffer) Cell(cx, cy int) Cell {
	if !b.composed {
		b.Compose()
	}
	return b.cells[cy*b.cols+cx]
}

// composeRows resolves cell rows cy0 (inclusive) to cy1 (exclusive). Rows
// are independent, so bands on different goroutines never share memory.
func (b *Buffer) composeRows(cy0, cy1 int) {
	gx, gy := b.glyph.Size()
	var px [8]geom.RGB
	for cy := cy0; cy < cy1; cy++ {
		for cx := 0; cx < b.cols; cx++ {
			i := cy*b.cols + cx
			if o := b.overlay[i]; o.Rune != 0 {
				b.cells[i] = o
				continue
			}
			if gx == 1 {
				top := b.Color[2*cy*b.W+cx]
				bot := b.Color[(2*cy+1)*b.W+cx]
				b.cells[i] = sceneCell(glyph.UpperHalf, top, bot)
				continue
			}
			for r := 0; r < gy; r++ {
				row := (cy*gy + r) * b.W
				px[2*r] = b.Color[row+2*cx]
				px[2*r+1] = b.Color[row+2*cx+1]
			}
			b.cells[i] = fitOctant(&px)
		}
	}
}

// fitOctant reduces a cell's 8 pixels (octant order) to two colours and a
// pattern (spec 003 FR-20): the two most distant pixels seed two groups,
// every pixel joins the nearer seed, and each group becomes its average.
// Flat block faces make most cells one or two colours already, so the fit is
// usually exact. Integer maths, no allocation.
func fitOctant(px *[8]geom.RGB) Cell {
	bi, bj, best := 0, 0, -1
	for i := 0; i < 8; i++ {
		for j := i + 1; j < 8; j++ {
			if d := dist2(px[i], px[j]); d > best {
				bi, bj, best = i, j, d
			}
		}
	}
	if best == 0 {
		return sceneCell(glyph.Empty, px[0], px[0])
	}
	a, c := px[bi], px[bj]
	var mask uint8
	var sa, sc [3]int
	var na, nc int
	for k := 0; k < 8; k++ {
		p := px[k]
		if dist2(p, a) <= dist2(p, c) {
			mask |= 1 << k
			sa[0], sa[1], sa[2] = sa[0]+int(p.R), sa[1]+int(p.G), sa[2]+int(p.B)
			na++
		} else {
			sc[0], sc[1], sc[2] = sc[0]+int(p.R), sc[1]+int(p.G), sc[2]+int(p.B)
			nc++
		}
	}
	return sceneCell(mask, avg(sa, na), avg(sc, nc))
}

func dist2(a, b geom.RGB) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}

func avg(s [3]int, n int) geom.RGB {
	return geom.RGB{R: uint8((s[0] + n/2) / n), G: uint8((s[1] + n/2) / n), B: uint8((s[2] + n/2) / n)}
}

// Upscale copies src onto b's pixels by nearest neighbour (spec 003 FR-22),
// on the calling goroutine. Pool.Upscale splits it across cores.
func (b *Buffer) Upscale(src *Buffer) {
	b.upscaleRows(src, 0, b.H)
	b.composed = false
}

// upscaleRows copies rows y0 to y1. It touches only those rows of Color, so
// bands on different goroutines share no memory; callers clear composed.
func (b *Buffer) upscaleRows(src *Buffer, y0, y1 int) {
	for y := y0; y < y1; y++ {
		srow := (y * src.H / b.H) * src.W
		drow := y * b.W
		for x := 0; x < b.W; x++ {
			b.Color[drow+x] = src.Color[srow+x*src.W/b.W]
		}
	}
}
