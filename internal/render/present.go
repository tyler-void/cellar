package render

import (
	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/glyph"
)

// Presenter puts a finished frame on the terminal (spec 003 FR-9). It keeps
// what it last showed and sends only cells whose final look changed, after
// resolving the overlay (Buffer.Cell). tcell keeps input, resize and
// restoring the terminal either way.
type Presenter interface {
	// Present shows b. A change of b's size redraws everything.
	Present(b *Buffer)
	// Invalidate makes the next Present redraw every cell, for when the
	// terminal may have changed behind the presenter's back.
	Invalidate()
	// Close hands the terminal back to tcell.
	Close()
}

// Presenter modes for NewPresenter.
const (
	PresentAuto  = "auto"  // ansi on a true-colour tty, else tcell
	PresentANSI  = "ansi"  // own encoder, written straight to the tty
	PresentTcell = "tcell" // SetContent + Show
)

// trueColor is the colour count tcell reports for a 24-bit terminal.
const trueColor = 1 << 24

// NewPresenter picks a presenter for scr. The ANSI presenter needs the
// screen's tty (Screen.Tty) and always sends 24-bit colour, so in auto mode it
// is used only when tcell reports a true-colour terminal (Colors() >= 1<<24);
// otherwise tcell draws, and maps the colours down to what the terminal has.
// "ansi" forces the encoder whenever there is a tty; "tcell" always uses
// tcell. tol is the ANSI presenter's colour tolerance (0 = lossless; see
// ansiPresenter).
func NewPresenter(scr tcell.Screen, mode string, tol int) Presenter {
	if mode == PresentANSI || (mode != PresentTcell && scr.Colors() >= trueColor) {
		if tty, ok := scr.Tty(); ok && tty != nil {
			return newANSIPresenter(tty, tol)
		}
	}
	return &tcellPresenter{scr: scr}
}

// tcellPresenter draws through tcell: SetContent for each changed cell, then
// Show. It is the fallback when there is no tty (and the browser build's
// path). Scene cells are always the upper half-block.
type tcellPresenter struct {
	scr  tcell.Screen
	prev []Cell
	w, h int
	full bool
}

func (p *tcellPresenter) Present(b *Buffer) {
	if b.Cols() != p.w || b.Rows() != p.h {
		p.w, p.h = b.Cols(), b.Rows()
		p.prev = make([]Cell, p.w*p.h)
		p.full = true
	}
	for cy := 0; cy < p.h; cy++ {
		for cx := 0; cx < p.w; cx++ {
			c := b.Cell(cx, cy)
			i := cy*p.w + cx
			if !p.full && c == p.prev[i] {
				continue // tcell's SetContent allocates: skip unchanged cells
			}
			p.prev[i] = c
			r := c.Rune
			if r == 0 { // scene: its pattern; a uniform cell as ▀ in one colour
				r = upperHalfBlock
				if c.Mask != 0 {
					r = glyph.Octant[c.Mask]
				}
			}
			fg := tcell.NewRGBColor(int32(c.Fg.R), int32(c.Fg.G), int32(c.Fg.B))
			if c.FgPal != 0 {
				fg = tcell.PaletteColor(int(c.FgPal) - 1)
			}
			bg := tcell.NewRGBColor(int32(c.Bg.R), int32(c.Bg.G), int32(c.Bg.B))
			if c.BgDefault {
				bg = tcell.ColorDefault
			}
			st := tcell.StyleDefault.Foreground(fg).Background(bg).Bold(c.Bold)
			p.scr.SetContent(cx, cy, r, nil, st)
		}
	}
	p.full = false
	p.scr.Show()
}

func (p *tcellPresenter) Invalidate() {
	p.full = true
	p.scr.Sync()
}

func (p *tcellPresenter) Close() {}
