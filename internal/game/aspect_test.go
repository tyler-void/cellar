package game

import (
	"math"
	"testing"

	"github.com/tyler-void/cellar/internal/render"
)

// TestResizeReadsCellShape: a font change resizes the window and can change
// the cell's shape. resize must read the new cell size, so blocks stay square
// (spec 003 FR-21, AC-10).
func TestResizeReadsCellShape(t *testing.T) {
	for _, gl := range []render.Glyph{render.Half, render.Octants} {
		g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI, Glyph: gl}, false)
		tty.cellPxW.Store(8)
		tty.cellPxH.Store(16)
		g.resize(120, 40)
		if a := g.buf.PixelAspect; math.Abs(a-1) > 1e-12 {
			t.Fatalf("%v, 8x16 px cells: pixel aspect %v, want 1", gl, a)
		}
		tty.cellPxW.Store(9) // a font whose cells are wider
		g.resize(120, 40)
		gx, gy := gl.Size()
		want := (9.0 / float64(gx)) / (16.0 / float64(gy))
		if a := g.buf.PixelAspect; math.Abs(a-want) > 1e-12 {
			t.Fatalf("%v, 9x16 px cells after resize: pixel aspect %v, want %v", gl, a, want)
		}
	}
}

// TestSceneAspectMatchesView: below scale 1 the scene renders into a smaller
// buffer whose pixels are wider or taller by however much rounding left, so
// its view (pixels across over pixels down, times the pixel's shape) must
// equal the glyph grid's exactly, or the picture stretches when the scale
// changes (FR-21, FR-22).
func TestSceneAspectMatchesView(t *testing.T) {
	g, tty := newTtyGame(t, 101, 37, Options{Present: render.PresentANSI, Glyph: render.Octants}, false)
	tty.cellPxW.Store(9)
	tty.cellPxH.Store(16)
	g.resize(101, 37)
	view := func(b *render.Buffer) float64 { return float64(b.W) / float64(b.H) * b.PixelAspect }
	for idx := 1; idx < len(scaleSteps); idx++ {
		g.scaler.idx = idx
		g.render()
		if g.scene.W >= g.buf.W {
			t.Fatalf("scale %v: the scene should be smaller than the grid", scaleSteps[idx])
		}
		if got, want := view(g.scene), view(g.buf); math.Abs(got/want-1) > 1e-12 {
			t.Fatalf("scale %v: scene %dx%d px view %.6f, grid %dx%d px view %.6f",
				scaleSteps[idx], g.scene.W, g.scene.H, got, g.buf.W, g.buf.H, want)
		}
	}
}

// TestScalerSeesWholeFrame is D-010: the scaler must get the whole
// render(), the write to the terminal included, not only the scene share. A
// terminal that takes 40 ms per write must show up in the times it sees.
func TestScalerSeesWholeFrame(t *testing.T) {
	g, tty := newTtyGame(t, 120, 40, Options{Present: render.PresentANSI}, false)
	tty.writeDelay.Store(40e6)
	now := 0.0
	for i := 0; i < window+1; i++ {
		g.cam.Yaw += g.turnSpeed // turning: every frame writes
		g.recomputeTarget()
		now += 1.0 / 30
		g.renderFrame(now)
	}
	if g.scaler.total < 40 {
		t.Fatalf("the scaler saw %.1f ms per frame; the write alone takes 40", g.scaler.total)
	}
	if g.scaler.ray >= 40 {
		t.Fatalf("the scene share %.1f ms should not include the write", g.scaler.ray)
	}
}
