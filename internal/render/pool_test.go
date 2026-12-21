package render

import (
	"bytes"
	"math"
	"sync/atomic"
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

// TestPoolPanicReachesCaller: a panic on a helper goroutine must not end the
// process (main's deferred Fini would not run). RenderWorld re-raises it on
// the calling goroutine as a *WorkerPanic with the value and the stack, after
// the frame, and the pool keeps working afterwards.
func TestPoolPanicReachesCaller(t *testing.T) {
	w := world.New(16, 16, 16)
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			w.Set(x, y, 10, world.Stone)
		}
	}
	cam := &camera.Camera{Pos: geom.Vec3{X: 8, Y: 8, Z: 1}, FOV: 1.2}
	b := NewBuffer(40, 40) // 80 px rows: 20 bands, enough for helpers to get some
	p := NewPool(8)
	defer p.Close()

	var helperBands atomic.Int64
	testBandHook = func(y0 int, helper bool) {
		if helper {
			helperBands.Add(1)
			panic("boom in a helper")
		}
	}
	defer func() { testBandHook = nil }()

	var got any
	for i := 0; i < 50 && got == nil; i++ {
		func() {
			defer func() { got = recover() }()
			p.RenderWorld(b, w, cam, DefaultSun(), true)
		}()
	}
	if helperBands.Load() == 0 {
		t.Skip("no helper claimed a band in 50 frames")
	}
	wp, ok := got.(*WorkerPanic)
	if !ok {
		t.Fatalf("RenderWorld panicked with %T %v, want *WorkerPanic", got, got)
	}
	if wp.Value != "boom in a helper" || !bytes.Contains(wp.Stack, []byte("testBandHook")) && !bytes.Contains(wp.Stack, []byte("TestPoolPanicReachesCaller")) {
		t.Fatalf("panic value %v, stack:\n%s", wp.Value, wp.Stack)
	}

	testBandHook = nil
	serial := NewBuffer(40, 40)
	serial.Clear(Sky)
	RenderWorld(serial, w, cam, DefaultSun(), true)
	b.Clear(Sky)
	p.RenderWorld(b, w, cam, DefaultSun(), true)
	if serial.Color[serial.W*serial.H/2+serial.W/2] == Sky {
		t.Fatal("the wall should be in view")
	}
	if !sameFrame(serial, b) {
		t.Fatal("the pool should render correctly after a recovered panic")
	}
}
