package render

import (
	"bytes"
	"testing"

	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/termtest"
)

// screenMatches fails t unless every cell of scr looks like the cell b
// resolves to (scene pixels within tol, overlay exact).
func screenMatches(t *testing.T, scr *termtest.Screen, b *Buffer, tol int, what string) {
	t.Helper()
	if scr.W != b.Cols() || scr.H != b.Rows() {
		t.Fatalf("%s: screen %dx%d, buffer %dx%d", what, scr.W, scr.H, b.Cols(), b.Rows())
	}
	for cy := 0; cy < b.Rows(); cy++ {
		for cx := 0; cx < b.Cols(); cx++ {
			want := b.Cell(cx, cy)
			got := scr.At(cx, cy)
			if !termtest.Shows(got, wantOf(want), tol) {
				t.Fatalf("%s: cell (%d,%d) shows %+v, want %+v", what, cx, cy, got, want)
			}
		}
	}
}

// present runs one Present and replays its bytes into scr.
func present(t *testing.T, p *ansiPresenter, out *bytes.Buffer, scr *termtest.Screen, b *Buffer) int {
	t.Helper()
	out.Reset()
	p.Present(b)
	n := out.Len()
	if err := scr.Feed(out.Bytes()); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return n
}

// paint fills b with a pattern that changes with frame f: flat runs (spaces
// and full blocks), two-colour cells, and cells that differ by one channel
// step, so every glyph and colour path of the encoder is used.
func paint(b *Buffer, f int) {
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			v := uint8((x*3 + y*7 + f*5) % 40)
			c := geom.RGB{R: 40 + v, G: 90, B: uint8(200 - (y+f)%3)}
			if (x/5+y/4+f)%3 == 0 {
				c = Sky
			}
			b.Color[y*b.W+x] = c
		}
	}
}

func TestANSIRoundTrip(t *testing.T) {
	b := NewBuffer(37, 13)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(37, 13)
	for f := 0; f < 30; f++ {
		b.Clear(Sky)
		paint(b, f)
		if f%4 != 0 {
			drawString(b, 2+f%5, 1, "light:on  [FLY]", palWhite)
			b.SetOverlay(10, 6, text('+', palYellow, true))
			b.SetOverlay(12, 6, Cell{Rune: ' ', Bg: geom.RGB{R: 9, G: 99, B: 199}})
		}
		present(t, p, &out, scr, b)
		screenMatches(t, scr, b, 0, "frame")
	}
}

// TestANSIIdleWritesNothing is AC-4's idle half at the encoder: a frame
// identical to the last one, HUD included, writes zero bytes.
func TestANSIIdleWritesNothing(t *testing.T) {
	b := NewBuffer(40, 12)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(40, 12)
	b.Clear(Sky)
	paint(b, 3)
	RenderHUD(b, HUDState{Selected: 2, Targeted: true, ShowHelp: true})
	if n := present(t, p, &out, scr, b); n == 0 {
		t.Fatal("the first frame should draw everything")
	}
	for i := 0; i < 3; i++ {
		b.Clear(Sky)
		paint(b, 3)
		RenderHUD(b, HUDState{Selected: 2, Targeted: true, ShowHelp: true})
		if n := present(t, p, &out, scr, b); n != 0 {
			t.Fatalf("idle frame %d wrote %d bytes, want 0", i, n)
		}
	}
}

// TestANSIOverlayClears is FR-8's point: text the HUD stops drawing goes back
// to the scene on the next frame, even where the scene did not change.
func TestANSIOverlayClears(t *testing.T) {
	b := NewBuffer(50, 8)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(50, 8)
	b.Clear(Sky)
	RenderHUD(b, HUDState{ShowHelp: true})
	present(t, p, &out, scr, b)
	if got := scr.At(5, 1).Rune; got == ' ' || got == termtest.Upper {
		t.Fatalf("help text should be on row 1, got %q", got)
	}
	b.Clear(Sky)
	RenderHUD(b, HUDState{ShowHelp: false})
	present(t, p, &out, scr, b)
	screenMatches(t, scr, b, 0, "after hiding help")
	for x := 1; x < 45; x++ {
		if top, bot, ok := termtest.Pixels(scr.At(x, 1)); !ok || top != termtest.RGB(Sky) || bot != termtest.RGB(Sky) {
			t.Fatalf("stale help text %+v at (%d,1)", scr.At(x, 1), x)
		}
	}
}

func TestANSIResizeRedrawsAll(t *testing.T) {
	b := NewBuffer(30, 10)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(30, 10)
	b.Clear(Sky)
	paint(b, 1)
	present(t, p, &out, scr, b)
	for _, size := range [][2]int{{44, 14}, {20, 6}} {
		b.Resize(size[0], size[1])
		scr.Resize(size[0], size[1])
		// Scramble what the "terminal" shows: a resize may leave anything.
		for i := range scr.Cells {
			scr.Cells[i] = termtest.Cell{Rune: 'x'}
		}
		b.Clear(Sky)
		paint(b, 2)
		present(t, p, &out, scr, b)
		screenMatches(t, scr, b, 0, "after resize")
	}
}

// TestANSIInvalidateResendsColours: a full redraw starts with a reset (CSI 0
// m), so the terminal forgets its colours and bold, and the encoder must
// forget them too. Each frame here starts in the state the previous one ended
// in (a uniform scene: background only; a row of the same bold text), so an
// encoder that kept its old state would send no colour at all after the reset,
// and the strict decoder would see a glyph drawn with no colour set, or the
// wrong bold.
func TestANSIInvalidateResendsColours(t *testing.T) {
	for _, tc := range []struct {
		name string
		fill func(b *Buffer)
	}{
		{"uniform scene", func(b *Buffer) {
			for i := range b.Color {
				b.Color[i] = geom.RGB{R: 70, G: 80, B: 90}
			}
		}},
		{"bold text", func(b *Buffer) {
			for x := 0; x < b.Cols(); x++ {
				b.SetOverlay(x, 0, text('#', palYellow, true))
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBuffer(6, 1)
			var out bytes.Buffer
			p := newANSIPresenter(&out, 0)
			scr := termtest.New(6, 1)
			b.Clear(Sky)
			tc.fill(b)
			present(t, p, &out, scr, b)
			p.Invalidate()
			b.Clear(Sky)
			tc.fill(b)
			if n := present(t, p, &out, scr, b); n == 0 {
				t.Fatal("Invalidate should force a full redraw")
			}
			screenMatches(t, scr, b, 0, "after Invalidate")
		})
	}
}

// TestANSITolerance checks FR-10's -tol: frames that differ from the screen by
// at most tol per channel write nothing, the picture never drifts more than
// tol from the current frame, and larger changes are drawn exactly.
func TestANSITolerance(t *testing.T) {
	const tol = 3
	b := NewBuffer(24, 8)
	var out bytes.Buffer
	p := newANSIPresenter(&out, tol)
	scr := termtest.New(24, 8)
	base := geom.RGB{R: 100, G: 100, B: 100}
	fill := func(d int) {
		for i := range b.Color {
			b.Color[i] = geom.RGB{R: uint8(int(base.R) + d), G: base.G, B: base.B}
		}
	}
	b.Clear(Sky)
	fill(0)
	present(t, p, &out, scr, b)
	// Creep by one step a frame: the screen may lag, but never by more than tol.
	for d := 1; d <= 10; d++ {
		b.Clear(Sky)
		fill(d)
		n := present(t, p, &out, scr, b)
		screenMatches(t, scr, b, tol, "creeping frame")
		if d <= tol && n != 0 {
			t.Fatalf("a change of %d within tol %d wrote %d bytes", d, tol, n)
		}
	}
	b.Clear(Sky)
	fill(60)
	present(t, p, &out, scr, b)
	screenMatches(t, scr, b, 0, "a jump past tol is drawn exactly")
}

// TestANSIGlyphs pins the cheap glyph choices: a uniform cell in the current
// foreground costs one full block and nothing else; a cell whose colours are
// the current ones swapped is a lower half-block with no colour change.
func TestANSIGlyphs(t *testing.T) {
	a := geom.RGB{R: 10, G: 20, B: 30}
	c := geom.RGB{R: 200, G: 100, B: 50}
	b := NewBuffer(3, 1)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(3, 1)
	// Cell 0 sets fg=a, bg=c. Cell 1 is uniform a: full block. Cell 2 is c
	// over a, the swap: lower half-block.
	b.Color[0], b.Color[3] = a, c
	b.Color[1], b.Color[4] = a, a
	b.Color[2], b.Color[5] = c, a
	present(t, p, &out, scr, b)
	screenMatches(t, scr, b, 0, "glyphs")
	got := out.String()
	want := "\x1b[?2026h\x1b[0m\x1b[1;1H\x1b[38;2;10;20;30;48;2;200;100;50m▀█▄\x1b[?2026l"
	if got != want {
		t.Fatalf("bytes\n got %q\nwant %q", got, want)
	}
}

// wantOf turns a resolved framebuffer cell into what the decoder should show.
func wantOf(c Cell) termtest.Want {
	w := termtest.Want{Rune: c.Rune, Fg: termtest.RGB(c.Fg), Bg: termtest.RGB(c.Bg), Bold: c.Bold}
	if c.FgPal != 0 {
		w.Fg = termtest.Color{Pal: c.FgPal}
	}
	if c.BgDefault {
		w.Bg = termtest.Color{Def: true}
	}
	return w
}
