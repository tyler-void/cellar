// Package termtest replays terminal output into a grid of cells, so tests can
// check that the bytes cellar's ANSI presenter writes draw the picture the
// framebuffer holds (spec 003 FR-12). It is a strict, small terminal: it
// understands what the encoder is meant to send (cursor position and forward
// moves, true-colour and bold SGR, synchronized-output mode, UTF-8 text) and
// returns an error for anything else, or for drawing with a colour that was
// never set. Like a terminal with auto-wrap off, writing in the last column
// leaves the cursor there.
package termtest

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/tyler-void/cellar/internal/geom"
)

// Block glyphs whose look is two pixels.
const (
	Upper = '▀'
	Lower = '▄'
	Full  = '█'
)

// Cell is what the terminal holds in one cell. Rune 0 means never written.
type Cell struct {
	Rune   rune
	Fg, Bg geom.RGB
	Bold   bool
}

// Screen is the replayed terminal.
type Screen struct {
	W, H  int
	Cells []Cell // y*W+x

	x, y       int
	fg, bg     geom.RGB
	fgOK, bgOK bool
	bold       bool
}

// New returns a w×h screen with nothing written and no colours set.
func New(w, h int) *Screen {
	return &Screen{W: w, H: h, Cells: make([]Cell, w*h)}
}

// Resize changes the screen size, keeping the cells that still fit, as a
// terminal does when its window shrinks or grows.
func (s *Screen) Resize(w, h int) {
	n := make([]Cell, w*h)
	for y := 0; y < h && y < s.H; y++ {
		for x := 0; x < w && x < s.W; x++ {
			n[y*w+x] = s.Cells[y*s.W+x]
		}
	}
	s.W, s.H, s.Cells = w, h, n
	s.x, s.y = min(s.x, w-1), min(s.y, h-1)
}

// At returns the cell at (x, y).
func (s *Screen) At(x, y int) Cell { return s.Cells[y*s.W+x] }

// Feed replays p.
func (s *Screen) Feed(p []byte) error {
	for i := 0; i < len(p); {
		if p[i] == 0x1b {
			n, err := s.escape(p[i:])
			if err != nil {
				return fmt.Errorf("at byte %d: %w", i, err)
			}
			i += n
			continue
		}
		r, n := utf8.DecodeRune(p[i:])
		if r == utf8.RuneError {
			return fmt.Errorf("at byte %d: invalid UTF-8", i)
		}
		if r < 0x20 {
			return fmt.Errorf("at byte %d: control byte %#x", i, r)
		}
		if err := s.put(r); err != nil {
			return fmt.Errorf("at byte %d: %w", i, err)
		}
		i += n
	}
	return nil
}

func (s *Screen) put(r rune) error {
	if s.x < 0 || s.x >= s.W || s.y < 0 || s.y >= s.H {
		return fmt.Errorf("rune %q outside the screen at (%d,%d)", r, s.x, s.y)
	}
	needFg := r != ' '
	if needFg && !s.fgOK {
		return fmt.Errorf("rune %q drawn before a foreground colour was set", r)
	}
	if r != Full && !s.bgOK {
		return fmt.Errorf("rune %q drawn before a background colour was set", r)
	}
	s.Cells[s.y*s.W+s.x] = Cell{Rune: r, Fg: s.fg, Bg: s.bg, Bold: s.bold}
	if s.x < s.W-1 {
		s.x++
	}
	return nil
}

// escape handles one CSI sequence at the start of p and returns its length.
func (s *Screen) escape(p []byte) (int, error) {
	if len(p) < 3 || p[1] != '[' {
		return 0, fmt.Errorf("escape that is not CSI: %q", p[:min(len(p), 8)])
	}
	i := 2
	private := p[i] == '?'
	if private {
		i++
	}
	start := i
	for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';') {
		i++
	}
	if i >= len(p) {
		return 0, fmt.Errorf("unterminated CSI: %q", p)
	}
	params := string(p[start:i])
	final := p[i]
	n := i + 1
	if private {
		if params == "2026" && (final == 'h' || final == 'l') {
			return n, nil
		}
		return 0, fmt.Errorf("unexpected private mode %s%c", params, final)
	}
	args, err := ints(params)
	if err != nil {
		return 0, err
	}
	switch final {
	case 'H':
		row, col := 1, 1
		if len(args) > 0 && args[0] > 0 {
			row = args[0]
		}
		if len(args) > 1 && args[1] > 0 {
			col = args[1]
		}
		if len(args) > 2 {
			return 0, fmt.Errorf("CUP with %d arguments", len(args))
		}
		s.x, s.y = col-1, row-1
	case 'C':
		k := 1
		if len(args) == 1 && args[0] > 0 {
			k = args[0]
		} else if len(args) > 1 {
			return 0, fmt.Errorf("CUF with %d arguments", len(args))
		}
		s.x = min(s.x+k, s.W-1)
	case 'm':
		if err := s.sgr(args); err != nil {
			return 0, err
		}
	default:
		return 0, fmt.Errorf("unexpected CSI %s%c", params, final)
	}
	return n, nil
}

func (s *Screen) sgr(a []int) error {
	if len(a) == 0 {
		a = []int{0}
	}
	for i := 0; i < len(a); {
		switch {
		case a[i] == 0:
			s.fgOK, s.bgOK, s.bold = false, false, false
			i++
		case a[i] == 1:
			s.bold = true
			i++
		case a[i] == 22:
			s.bold = false
			i++
		case (a[i] == 38 || a[i] == 48) && i+4 < len(a) && a[i+1] == 2:
			for _, v := range a[i+2 : i+5] {
				if v < 0 || v > 255 {
					return fmt.Errorf("colour channel %d out of range", v)
				}
			}
			c := geom.RGB{R: uint8(a[i+2]), G: uint8(a[i+3]), B: uint8(a[i+4])}
			if a[i] == 38 {
				s.fg, s.fgOK = c, true
			} else {
				s.bg, s.bgOK = c, true
			}
			i += 5
		default:
			return fmt.Errorf("unexpected SGR parameters %v", a[i:])
		}
	}
	return nil
}

func ints(params string) ([]int, error) {
	if params == "" {
		return nil, nil
	}
	var out []int
	start := 0
	for i := 0; i <= len(params); i++ {
		if i == len(params) || params[i] == ';' {
			v, err := strconv.Atoi(params[start:i])
			if err != nil {
				return nil, fmt.Errorf("bad CSI parameter %q", params[start:i])
			}
			out = append(out, v)
			start = i + 1
		}
	}
	return out, nil
}

// Pixels returns the two pixels a block cell shows (space, upper, lower or
// full block). ok is false for any other rune.
func Pixels(c Cell) (top, bot geom.RGB, ok bool) {
	switch c.Rune {
	case ' ':
		return c.Bg, c.Bg, true
	case Upper:
		return c.Fg, c.Bg, true
	case Lower:
		return c.Bg, c.Fg, true
	case Full:
		return c.Fg, c.Fg, true
	}
	return geom.RGB{}, geom.RGB{}, false
}

// Shows reports whether the terminal cell got looks like the wanted cell,
// given in the fields of render.Cell (want Rune 0: a scene cell of two pixels,
// Fg on top of Bg; a space: only Bg shows; any other rune: text). Scene
// pixels may differ by up to tol per channel; text must match exactly.
func Shows(got Cell, wantRune rune, wantFg, wantBg geom.RGB, wantBold bool, tol int) bool {
	switch wantRune {
	case 0:
		top, bot, ok := Pixels(got)
		return ok && near(top, wantFg, tol) && near(bot, wantBg, tol)
	case ' ':
		top, bot, ok := Pixels(got)
		return ok && top == wantBg && bot == wantBg
	}
	return got.Rune == wantRune && got.Fg == wantFg && got.Bg == wantBg && got.Bold == wantBold
}

func near(a, b geom.RGB, tol int) bool {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}
