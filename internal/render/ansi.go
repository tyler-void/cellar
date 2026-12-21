package render

import (
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/glyph"
)

const (
	fullBlock = '█'

	// cellBytes bounds what one cell can cost: a cursor move "\x1b[RRRRR;CCCCCH"
	// (14), a bold change (5), both colours "\x1b[38;2;r;g;b;48;2;r;g;bm" (36)
	// and a 4-byte rune: 59. frameBytes covers synchronized output on and off
	// (8 + 8) and a reset (4). The buffer is sized from these on resize, so a
	// frame never grows it.
	cellBytes  = 64
	frameBytes = 32

	syncStart = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

// dec holds the decimal text of 0..255, for colour channels.
var dec [256]string

func init() {
	for i := range dec {
		dec[i] = strconv.Itoa(i)
	}
}

// ansiPresenter writes frames straight to the tty with its own encoder
// (spec 003 FR-10). Per frame it builds one byte slice and writes it once,
// wrapped in synchronized output (mode 2026) so the terminal shows the frame
// whole. It skips cells that look the same as what is on screen, moves the
// cursor only when it has to (forward on the same row, or to a new row),
// sends only the colour that changed, and picks each scene cell's glyph to
// need the fewest colour changes: a pattern in fg on bg looks the same as the
// inverse pattern in bg on fg (▀ and ▄ in half-block mode), and a uniform
// cell is a space in the background colour or a full block in the
// foreground colour.
//
// With tol > 0 a scene cell is skipped while every channel of both pixels is
// within tol of what is on screen. prev always holds what is on screen, not
// the last frame, so the error never drifts past tol.
type ansiPresenter struct {
	out   io.Writer
	guard *GuardedTty // non-nil: write with WriteFrame, tcell muted
	tol   int

	buf  []byte
	prev []Cell // what the terminal shows; scene cells have Rune 0
	w, h int
	full bool

	// Terminal state after the last byte written.
	fg, bg     tcolor
	fgOK, bgOK bool // false: unknown, must be sent before use
	bold       bool
	cx, cy     int // cursor; cx < 0 means unknown
}

// tcolor is a colour as the terminal holds it: RGB, a palette colour
// (pal = index + 1) or, for the background, the default (def).
type tcolor struct {
	rgb geom.RGB
	pal uint8
	def bool
}

func rgbColor(c geom.RGB) tcolor { return tcolor{rgb: c} }

func fgOf(c Cell) tcolor {
	if c.FgPal != 0 {
		return tcolor{pal: c.FgPal}
	}
	return tcolor{rgb: c.Fg}
}

func bgOf(c Cell) tcolor {
	if c.BgDefault {
		return tcolor{def: true}
	}
	return tcolor{rgb: c.Bg}
}

func newANSIPresenter(out io.Writer, tol int) *ansiPresenter {
	if tol < 0 {
		tol = 0
	}
	p := &ansiPresenter{out: out, tol: tol, full: true}
	if g, ok := out.(*GuardedTty); ok {
		p.guard = g
		g.SetMuted(true)
	}
	return p
}

func (p *ansiPresenter) Invalidate() { p.full = true }

func (p *ansiPresenter) Close() {
	if p.guard != nil {
		p.guard.SetMuted(false)
	}
}

func (p *ansiPresenter) Present(b *Buffer) {
	if b.Cols() != p.w || b.Rows() != p.h {
		p.w, p.h = b.Cols(), b.Rows()
		p.prev = make([]Cell, p.w*p.h)
		p.buf = make([]byte, 0, p.w*p.h*cellBytes+frameBytes)
		p.full = true
	}
	p.buf = p.buf[:0]
	p.cx = -1
	for cy := 0; cy < p.h; cy++ {
		for cx := 0; cx < p.w; cx++ {
			c := b.Cell(cx, cy)
			i := cy*p.w + cx
			if !p.full && p.same(p.prev[i], c) {
				continue
			}
			if len(p.buf) == 0 {
				p.begin()
			}
			p.moveTo(cx, cy)
			p.emit(c)
			p.prev[i] = c
			p.cx++
			if p.cx >= p.w {
				p.cx = -1 // no auto-wrap: the cursor's column is not certain
			}
		}
	}
	p.full = false
	if len(p.buf) == 0 {
		return // nothing changed: write nothing at all
	}
	p.buf = append(p.buf, syncEnd...)
	if p.guard != nil {
		_, _ = p.guard.WriteFrame(p.buf)
	} else {
		_, _ = p.out.Write(p.buf)
	}
}

// same reports whether cell c may be skipped because the terminal already
// shows on: exactly, or for scene cells with the same pattern, within tol.
// Scene cells are canonical, so equal looks compare equal.
func (p *ansiPresenter) same(on, c Cell) bool {
	if p.tol == 0 || on.Rune != 0 || c.Rune != 0 || on.Mask != c.Mask {
		return on == c
	}
	return near(on.Fg, c.Fg, p.tol) && near(on.Bg, c.Bg, p.tol)
}

func near(a, b geom.RGB, tol int) bool {
	return absDiff(a.R, b.R) <= tol && absDiff(a.G, b.G) <= tol && absDiff(a.B, b.B) <= tol
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// begin opens a frame. After a resize or Invalidate the terminal's colours
// are unknown, so it also resets them.
func (p *ansiPresenter) begin() {
	p.buf = append(p.buf, syncStart...)
	if p.full {
		p.buf = append(p.buf, "\x1b[0m"...)
		p.fgOK, p.bgOK, p.bold = false, false, false
	}
}

func (p *ansiPresenter) moveTo(x, y int) {
	if p.cx == x && p.cy == y {
		return
	}
	if p.cx >= 0 && p.cy == y && x > p.cx {
		p.buf = append(p.buf, "\x1b["...)
		if n := x - p.cx; n > 1 {
			p.buf = strconv.AppendInt(p.buf, int64(n), 10)
		}
		p.buf = append(p.buf, 'C')
	} else {
		p.buf = append(p.buf, "\x1b["...)
		p.buf = strconv.AppendInt(p.buf, int64(y+1), 10)
		p.buf = append(p.buf, ';')
		p.buf = strconv.AppendInt(p.buf, int64(x+1), 10)
		p.buf = append(p.buf, 'H')
	}
	p.cx, p.cy = x, y
}

func (p *ansiPresenter) emit(c Cell) {
	if c.Rune == 0 {
		p.emitScene(c)
		return
	}
	if c.Rune == ' ' { // only the background shows
		p.setColors(p.fg, bgOf(c), false)
		p.buf = append(p.buf, ' ')
		return
	}
	p.setBold(c.Bold)
	p.setColors(fgOf(c), bgOf(c), true)
	p.buf = utf8.AppendRune(p.buf, c.Rune)
}

// emitScene draws a scene cell with whichever glyph needs the fewest colour
// changes: its pattern in Fg on Bg, or the inverse pattern with the colours
// swapped. A uniform cell (Mask 0) is a full block if the foreground already
// has its colour, else a space.
func (p *ansiPresenter) emitScene(c Cell) {
	fg, bg := rgbColor(c.Fg), rgbColor(c.Bg)
	if c.Mask == glyph.Empty {
		if p.fgOK && p.fg == bg {
			p.setBold(false)
			p.buf = utf8.AppendRune(p.buf, fullBlock)
			return
		}
		p.setColors(p.fg, bg, false)
		p.buf = append(p.buf, ' ')
		return
	}
	p.setBold(false)
	direct := p.cost(p.fgOK, p.fg, fg) + p.cost(p.bgOK, p.bg, bg)
	swapped := p.cost(p.fgOK, p.fg, bg) + p.cost(p.bgOK, p.bg, fg)
	if swapped < direct {
		p.setColors(bg, fg, true)
		p.buf = utf8.AppendRune(p.buf, glyph.Octant[^c.Mask])
		return
	}
	p.setColors(fg, bg, true)
	p.buf = utf8.AppendRune(p.buf, glyph.Octant[c.Mask])
}

func (p *ansiPresenter) cost(known bool, have, want tcolor) int {
	if known && have == want {
		return 0
	}
	return 1
}

func (p *ansiPresenter) setBold(on bool) {
	if p.bold == on {
		return
	}
	if on {
		p.buf = append(p.buf, "\x1b[1m"...)
	} else {
		p.buf = append(p.buf, "\x1b[22m"...)
	}
	p.bold = on
}

// setColors makes the terminal's background bg and, if withFg, its
// foreground fg, sending only the half that differs (both in one sequence
// when both do). RGB goes as 38;2 / 48;2, a palette foreground as 38;5, the
// default background as 49.
func (p *ansiPresenter) setColors(fg, bg tcolor, withFg bool) {
	needF := withFg && (!p.fgOK || p.fg != fg)
	needB := !p.bgOK || p.bg != bg
	if !needF && !needB {
		return
	}
	p.buf = append(p.buf, "\x1b["...)
	if needF {
		if fg.pal != 0 {
			p.buf = append(p.buf, "38;5;"...)
			p.buf = append(p.buf, dec[fg.pal-1]...)
		} else {
			p.buf = append(p.buf, "38;2;"...)
			p.buf = appendRGB(p.buf, fg.rgb)
		}
		p.fg, p.fgOK = fg, true
	}
	if needB {
		if needF {
			p.buf = append(p.buf, ';')
		}
		if bg.def {
			p.buf = append(p.buf, "49"...)
		} else {
			p.buf = append(p.buf, "48;2;"...)
			p.buf = appendRGB(p.buf, bg.rgb)
		}
		p.bg, p.bgOK = bg, true
	}
	p.buf = append(p.buf, 'm')
}

func appendRGB(buf []byte, c geom.RGB) []byte {
	buf = append(buf, dec[c.R]...)
	buf = append(buf, ';')
	buf = append(buf, dec[c.G]...)
	buf = append(buf, ';')
	return append(buf, dec[c.B]...)
}
