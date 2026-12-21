package game

import (
	"testing"

	"github.com/tyler-void/cellar/internal/render"
	"github.com/tyler-void/cellar/internal/termtest"
)

// TestFrameAllocs is spec 003 FR-11, the allocation gate: a whole frame
// (raycast on the worker pool, meshes, HUD and the ANSI presenter writing to
// a terminal) allocates nothing, idle or turning. An idle frame also writes
// nothing to the terminal (AC-4).
func TestFrameAllocs(t *testing.T) {
	g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI}, false)
	g.render()
	g.render()

	tty.written.Store(0)
	if n := testing.AllocsPerRun(50, g.render); n != 0 {
		t.Errorf("idle frame: %v allocations, want 0", n)
	}
	if w := tty.written.Load(); w != 0 {
		t.Errorf("idle frames wrote %d bytes, want 0", w)
	}

	turn := func() {
		g.cam.Yaw += g.turnSpeed
		g.recomputeTarget()
		g.render()
	}
	if n := testing.AllocsPerRun(50, turn); n != 0 {
		t.Errorf("turning frame: %v allocations, want 0", n)
	}
	if tty.written.Load() == 0 {
		t.Error("turning frames wrote nothing; the test is not measuring output")
	}
}

// TestANSIPicture is spec 003 FR-12, the correctness gate: over the 200-frame
// test path (turning, edits, HUD toggles, lighting and flight, a resize) the
// bytes the ANSI presenter writes, replayed by a strict decoder, show exactly
// the framebuffer after every frame.
func TestANSIPicture(t *testing.T) {
	g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI}, true)
	scr := termtest.New(120, 40)
	tty.take() // anything tcell wrote while setting up
	for i := 0; i < pathFrames; i++ {
		pathStep(g, i)
		if g.buf.Cols() != scr.W || g.buf.Rows() != scr.H {
			scr.Resize(g.buf.Cols(), g.buf.Rows())
			for j := range scr.Cells { // a resized terminal may show anything
				scr.Cells[j] = termtest.Cell{Rune: '?'}
			}
		}
		g.render()
		if err := scr.Feed(tty.take()); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		for cy := 0; cy < scr.H; cy++ {
			for cx := 0; cx < scr.W; cx++ {
				want := g.buf.Cell(cx, cy)
				if got := scr.At(cx, cy); !termtest.Shows(got, wantOf(want), 0) {
					t.Fatalf("frame %d cell (%d,%d): terminal shows %+v, frame has %+v", i, cx, cy, got, want)
				}
			}
		}
	}
}

// TestHUDClearsANSI is the HUD regression test (6430cf0) on the ANSI path:
// hiding help must clear its text from the terminal where the scene under it
// did not change (spec 003 AC-3).
func TestHUDClearsANSI(t *testing.T) {
	g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI}, true)
	scr := termtest.New(120, 40)
	g.cam.Pitch = 1.2 // look up: rows 0-2 are uniform sky in both frames
	g.recomputeTarget()
	g.render()
	if err := scr.Feed(tty.take()); err != nil {
		t.Fatal(err)
	}
	if r := scr.At(5, 1).Rune; r == ' ' || r == termtest.Full || r == termtest.Upper {
		t.Fatalf("help line should be drawn on row 1, got %q", r)
	}
	g.showHelp = false
	g.render()
	if err := scr.Feed(tty.take()); err != nil {
		t.Fatal(err)
	}
	for x := 1; x < 45; x++ {
		top, bot, ok := termtest.Pixels(scr.At(x, 1))
		if !ok || top != termtest.RGB(render.Sky) || bot != termtest.RGB(render.Sky) {
			t.Fatalf("stale help text %+v at (%d,1) after hiding help", scr.At(x, 1), x)
		}
	}
}

// TestANSIBytes is AC-4's turning half: losslessly, the ANSI presenter writes
// at least 1.5 times fewer bytes than the tcell presenter over the same 60
// turning frames.
func TestANSIBytes(t *testing.T) {
	bytesFor := func(pres string) int64 {
		g, tty := newTtyGame(t, 120, 40, Options{Present: pres}, false)
		g.render()
		tty.written.Store(0)
		for i := 0; i < 60; i++ {
			g.cam.Yaw += g.turnSpeed
			g.recomputeTarget()
			g.render()
		}
		return tty.written.Load()
	}
	ansi, tc := bytesFor(render.PresentANSI), bytesFor(render.PresentTcell)
	t.Logf("60 turning frames: ansi %d B, tcell %d B, ratio %.2f", ansi, tc, float64(tc)/float64(ansi))
	if float64(tc) < 1.5*float64(ansi) {
		t.Fatalf("ansi %d B is not 1.5x below tcell %d B", ansi, tc)
	}
}

// wantOf turns a resolved framebuffer cell into what the decoder should show.
func wantOf(c render.Cell) termtest.Want {
	w := termtest.Want{Rune: c.Rune, Fg: termtest.RGB(c.Fg), Bg: termtest.RGB(c.Bg), Bold: c.Bold}
	if c.FgPal != 0 {
		w.Fg = termtest.Color{Pal: c.FgPal}
	}
	if c.BgDefault {
		w.Bg = termtest.Color{Def: true}
	}
	return w
}
