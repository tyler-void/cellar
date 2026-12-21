package render

import (
	"math"
	"testing"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

// sameFrame reports whether two buffers hold bit-identical colours and depths.
func sameFrame(a, b *Buffer) bool {
	if a.W != b.W || a.H != b.H {
		return false
	}
	for i := range a.Color {
		if a.Color[i] != b.Color[i] || math.Float32bits(a.Depth[i]) != math.Float32bits(b.Depth[i]) {
			return false
		}
	}
	return true
}

// TestPoolMatchesSerial is spec 003 FR-13: the pool's frame must equal the
// serial RenderWorld bit for bit, for any worker count, including counts that
// do not divide the rows and more workers than bands.
func TestPoolMatchesSerial(t *testing.T) {
	// A closed room: every ray hits a block, so a band of rows the pool
	// skipped would show up as sky instead of passing unnoticed.
	const n = 24
	w := world.New(n, n, n)
	for a := 0; a < n; a++ {
		for c := 0; c < n; c++ {
			w.Set(a, 0, c, world.Grass)
			w.Set(a, n-1, c, world.Stone)
			w.Set(0, a, c, world.Wood)
			w.Set(n-1, a, c, world.Sand)
			w.Set(a, c, 0, world.Dirt)
			w.Set(a, c, n-1, world.Leaves)
			if (a*7+c*3)%11 == 0 {
				w.Set(a, 1+(a+c)%4, c, world.Stone)
			}
		}
	}
	cam := &camera.Camera{Pos: geom.Vec3{X: 12, Y: 5, Z: 6}, Yaw: 0.3, Pitch: -0.35, FOV: 1.3}
	serial := NewBuffer(61, 23) // odd sizes: bands do not divide the rows
	par := NewBuffer(61, 23)
	serial.Clear(Sky)
	RenderWorld(serial, w, cam, DefaultSun(), true)
	for y := 0; y < serial.H; y++ {
		if serial.Color[y*serial.W] == Sky {
			t.Fatalf("row %d shows sky; the room should fill the view", y)
		}
	}
	for _, workers := range []int{1, 2, 3, 7, 64} {
		p := NewPool(workers)
		for _, lit := range []bool{true, false} {
			for i := 0; i < 5; i++ {
				cam.Yaw += 0.4
				serial.Clear(Sky)
				RenderWorld(serial, w, cam, DefaultSun(), lit)
				par.Clear(Sky)
				p.RenderWorld(par, w, cam, DefaultSun(), lit)
				if !sameFrame(serial, par) {
					t.Fatalf("workers=%d lit=%v frame %d: pool differs from serial", workers, lit, i)
				}
			}
		}
		p.Close()
	}
}
