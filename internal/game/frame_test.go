package game

import (
	"bytes"
	"testing"

	"github.com/tyler-void/cellar/internal/render"
	"github.com/tyler-void/cellar/internal/termtest"
)

// TestFrameAllocs is spec 003 FR-11, the allocation gate: a whole frame
// (raycast on the worker pool, meshes, HUD, compose with the octant fit, and
// the ANSI presenter writing to a terminal) allocates nothing, idle or
// turning, with half-blocks and with octants, and changing the render scale
// allocates nothing either. An idle frame also writes nothing to the
// terminal (AC-4).
func TestFrameAllocs(t *testing.T) {
	for _, gl := range []render.Glyph{render.Half, render.Octants} {
		t.Run(gl.String(), func(t *testing.T) {
			g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI, Glyph: gl}, false)
			g.showInfo = true // the info line draws numbers too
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

			frame := 0
			rescale := func() {
				frame++
				g.scaler.idx = frame % len(scaleSteps)
				g.cam.Yaw += g.turnSpeed
				g.render()
			}
			if n := testing.AllocsPerRun(30, rescale); n != 0 {
				t.Errorf("changing the scale: %v allocations per frame, want 0", n)
			}
		})
	}
}

// TestANSIPicture is spec 003 FR-12 and AC-11, the correctness gate: over
// the 200-frame test path (turning, edits, HUD toggles, lighting and flight,
// a resize, glyph switches and scale changes), starting in each glyph mode,
// the bytes the ANSI presenter writes, replayed by a strict decoder, show
// exactly the composed frame (the fitted octants) after every frame.
func TestANSIPicture(t *testing.T) {
	for _, gl := range []render.Glyph{render.Half, render.Octants} {
		t.Run(gl.String(), func(t *testing.T) {
			g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI, Glyph: gl}, true)
			scr := termtest.New(120, 40)
			tty.take() // anything tcell wrote while setting up
			octantFrames := 0
			for i := 0; i < pathFrames; i++ {
				pathStep(g, i)
				if g.buf.Cols() != scr.W || g.buf.Rows() != scr.H {
					scr.Resize(g.buf.Cols(), g.buf.Rows())
					for j := range scr.Cells { // a resized terminal may show anything
						scr.Cells[j] = termtest.Cell{Rune: '?'}
					}
				}
				g.render()
				if g.buf.Glyph() == render.Octants {
					octantFrames++
				}
				if err := scr.Feed(tty.take()); err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				for cy := 0; cy < scr.H; cy++ {
					for cx := 0; cx < scr.W; cx++ {
						want := g.buf.Cell(cx, cy)
						if got := scr.At(cx, cy); !termtest.Shows(got, wantOf(want), 0) {
							t.Fatalf("frame %d (%v, scale %v) cell (%d,%d): terminal shows %+v, frame has %+v",
								i, g.buf.Glyph(), g.scaler.Scale(), cx, cy, got, want)
						}
					}
				}
			}
			if octantFrames == 0 || octantFrames == pathFrames {
				t.Fatalf("the path should cover both glyph modes (%d of %d frames in octants)", octantFrames, pathFrames)
			}
		})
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
		col, ok := termtest.Uniform(scr.At(x, 1))
		if !ok || col != termtest.RGB(render.Sky) {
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

// TestAuto256Colour: in auto mode on a 256-colour terminal (xterm-256color,
// no COLORTERM) the game must not send 24-bit colour. The ANSI encoder always
// does, so auto has to pick tcell there, which maps colours down.
func TestAuto256Colour(t *testing.T) {
	g, tty := newTermGame(t, "xterm-256color", "", 120, 40, Options{}, true)
	if n := g.scr.Colors(); n >= 1<<24 {
		t.Fatalf("test terminal reports %d colours; it should be a 256-colour one", n)
	}
	tty.take()
	for i := 0; i < 5; i++ {
		g.cam.Yaw += g.turnSpeed
		g.recomputeTarget()
		g.render()
	}
	out := tty.take()
	if len(out) == 0 {
		t.Fatal("nothing was drawn")
	}
	for _, rgb := range [][]byte{[]byte("38;2;"), []byte("48;2;")} {
		if i := bytes.Index(out, rgb); i >= 0 {
			t.Fatalf("auto mode sent 24-bit colour %q to a 256-colour terminal at byte %d", rgb, i)
		}
	}
}

// TestPresenterChoice: auto picks the ANSI encoder (24-bit SGR) on a
// true-colour terminal, and "-present ansi" forces it even on a 256-colour one.
func TestPresenterChoice(t *testing.T) {
	for _, tc := range []struct {
		name, term, colorterm, present string
	}{
		{"auto on true colour", "xterm-kitty", "truecolor", render.PresentAuto},
		{"forced ansi on 256 colours", "xterm-256color", "", render.PresentANSI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, tty := newTermGame(t, tc.term, tc.colorterm, 40, 10, Options{Present: tc.present}, true)
			tty.take()
			g.cam.Yaw += 0.5
			g.render()
			if !bytes.Contains(tty.take(), []byte("38;2;")) {
				t.Fatal("expected the ANSI encoder's 24-bit SGR")
			}
		})
	}
}

// wantOf turns a resolved framebuffer cell into what the decoder should show.
func wantOf(c render.Cell) termtest.Want {
	w := termtest.Want{Rune: c.Rune, Mask: c.Mask, Fg: termtest.RGB(c.Fg), Bg: termtest.RGB(c.Bg), Bold: c.Bold}
	if c.FgPal != 0 {
		w.Fg = termtest.Color{Pal: c.FgPal}
	}
	if c.BgDefault {
		w.Bg = termtest.Color{Def: true}
	}
	return w
}
