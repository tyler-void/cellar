package render

import (
	"github.com/gdamore/tcell/v2"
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
	PresentAuto  = "auto"  // ansi when the screen has a tty, else tcell
	PresentANSI  = "ansi"  // own encoder, written straight to the tty
	PresentTcell = "tcell" // SetContent + Show
)

// NewPresenter picks a presenter for scr. The ANSI presenter needs the
// screen's tty (Screen.Tty); without one, or in "tcell" mode, the tcell
// presenter is used. tol is the ANSI presenter's colour tolerance (0 =
// lossless; see ansiPresenter).
func NewPresenter(scr tcell.Screen, mode string, tol int) Presenter {
	if mode != PresentTcell {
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
			if r == 0 {
				r = upperHalfBlock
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
