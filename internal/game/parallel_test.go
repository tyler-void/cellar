package game

import (
	"math"
	"runtime"
	"slices"
	"testing"

	"github.com/tyler-void/cellar/internal/render"
	"github.com/tyler-void/cellar/internal/world"
)

// TestParallelMatchesSerial is spec 003 AC-5: over the 200-frame test path,
// starting in each glyph mode, the world pass rendered by the pool is
// byte-identical to the serial one, and so are the composed cells (the
// octant fit) from Pool.Compose and Buffer.Compose.
func TestParallelMatchesSerial(t *testing.T) {
	for _, gl := range []render.Glyph{render.Half, render.Octants} {
		t.Run(gl.String(), func(t *testing.T) { parallelMatchesSerial(t, gl) })
	}
}

func parallelMatchesSerial(t *testing.T, gl render.Glyph) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	g.setGlyph(gl)
	step(g, 180)
	pool := render.NewPool(max(4, runtime.GOMAXPROCS(0)))
	defer pool.Close()
	serial := render.NewBuffer(g.buf.Cols(), g.buf.Rows())
	before := append([]world.Block(nil), g.world.Blocks...)
	for i := 0; i < pathFrames; i++ {
		pathStep(g, i)
		if serial.Cols() != g.buf.Cols() || serial.Rows() != g.buf.Rows() {
			serial.Resize(g.buf.Cols(), g.buf.Rows())
		}
		serial.SetGlyph(g.buf.Glyph())
		serial.PixelAspect = g.buf.PixelAspect
		serial.Clear(render.Sky)
		render.RenderWorld(serial, g.world, g.cam, g.sun, g.lit)
		g.buf.Clear(render.Sky)
		pool.RenderWorld(g.buf, g.world, g.cam, g.sun, g.lit)
		for p := range serial.Color {
			if serial.Color[p] != g.buf.Color[p] ||
				math.Float32bits(serial.Depth[p]) != math.Float32bits(g.buf.Depth[p]) {
				t.Fatalf("frame %d pixel %d: parallel %v/%v, serial %v/%v", i, p,
					g.buf.Color[p], g.buf.Depth[p], serial.Color[p], serial.Depth[p])
			}
		}
		serial.Compose()
		pool.Compose(g.buf)
		for cy := 0; cy < serial.Rows(); cy++ {
			for cx := 0; cx < serial.Cols(); cx++ {
				if a, b := serial.Cell(cx, cy), g.buf.Cell(cx, cy); a != b {
					t.Fatalf("frame %d cell (%d,%d): pool composed %+v, serial %+v", i, cx, cy, b, a)
				}
			}
		}
	}
	if slices.Equal(before, g.world.Blocks) {
		t.Fatal("the path should have broken or placed blocks")
	}
	if g.buf.Cols() != pathResizeW {
		t.Fatalf("the path should have resized the view to %d columns", pathResizeW)
	}
}
