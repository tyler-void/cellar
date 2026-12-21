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
// the world pass rendered by the pool is byte-identical to the serial one.
func TestParallelMatchesSerial(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180)
	pool := render.NewPool(max(4, runtime.GOMAXPROCS(0)))
	defer pool.Close()
	serial := render.NewBuffer(g.buf.W, g.buf.H/2)
	before := append([]world.Block(nil), g.world.Blocks...)
	for i := 0; i < pathFrames; i++ {
		pathStep(g, i)
		if serial.W != g.buf.W || serial.H != g.buf.H {
			serial.Resize(g.buf.W, g.buf.H/2)
		}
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
	}
	if slices.Equal(before, g.world.Blocks) {
		t.Fatal("the path should have broken or placed blocks")
	}
	if g.buf.W != pathResizeW {
		t.Fatalf("the path should have resized the view to %d columns", pathResizeW)
	}
}
