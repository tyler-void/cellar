package game

import (
	"fmt"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/render"
)

// countingTty is a tcell.Tty with no terminal behind it. It counts the bytes
// written and, when capturing, keeps them, so the whole output path (the
// presenter, and tcell's Show for the tcell presenter) runs as it does in a
// real terminal and can be measured and decoded headlessly. The simulation
// screen cannot do this: it never encodes escape sequences.
type countingTty struct {
	cols, rows int
	written    atomic.Int64

	// cellPxW and cellPxH, when set, are the cell size in pixels that
	// WindowSize reports (0: the terminal reports none). writeDelay makes
	// every write take that long, like a terminal that is slow to read.
	cellPxW, cellPxH atomic.Int64
	writeDelay       atomic.Int64 // ns
	done             chan struct{}
	once             sync.Once

	capturing bool
	mu        sync.Mutex
	captured  []byte
}

func newCountingTty(cols, rows int) *countingTty {
	return &countingTty{cols: cols, rows: rows, done: make(chan struct{})}
}

func (t *countingTty) Start() error        { return nil }
func (t *countingTty) Stop() error         { return nil }
func (t *countingTty) Drain() error        { t.once.Do(func() { close(t.done) }); return nil }
func (t *countingTty) Close() error        { return t.Drain() }
func (t *countingTty) NotifyResize(func()) {}

func (t *countingTty) WindowSize() (tcell.WindowSize, error) {
	w, h := int(t.cellPxW.Load()), int(t.cellPxH.Load())
	return tcell.WindowSize{Width: t.cols, Height: t.rows, PixelWidth: w * t.cols, PixelHeight: h * t.rows}, nil
}

// Read blocks until the screen shuts down: there is no input.
func (t *countingTty) Read([]byte) (int, error) {
	<-t.done
	return 0, io.EOF
}

func (t *countingTty) Write(p []byte) (int, error) {
	if d := t.writeDelay.Load(); d > 0 {
		time.Sleep(time.Duration(d))
	}
	t.written.Add(int64(len(p)))
	if t.capturing {
		t.mu.Lock()
		t.captured = append(t.captured, p...)
		t.mu.Unlock()
	}
	return len(p), nil
}

// take returns the bytes captured since the last call.
func (t *countingTty) take() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.captured
	t.captured = nil
	return p
}

// newTtyGame builds a game the way main does: a terminfo screen (xterm-kitty,
// true colour) on a GuardedTty, here over a countingTty instead of /dev/tty.
// The player lands first, so later frames are steady state. When capture is
// set, the tty keeps every byte written once the game exists.
func newTtyGame(tb testing.TB, cols, rows int, opt Options, capture bool) (*Game, *countingTty) {
	tb.Helper()
	return newTermGame(tb, "xterm-kitty", "truecolor", cols, rows, opt, capture)
}

// newTermGame is newTtyGame for any terminfo name and $COLORTERM value.
func newTermGame(tb testing.TB, term, colorterm string, cols, rows int, opt Options, capture bool) (*Game, *countingTty) {
	tb.Helper()
	tb.Setenv("COLORTERM", colorterm)
	ti, err := tcell.LookupTerminfo(term)
	if err != nil {
		tb.Fatalf("terminfo: %v", err)
	}
	tty := newCountingTty(cols, rows)
	guard := render.NewGuardedTty(tty)
	scr, err := tcell.NewTerminfoScreenFromTtyTerminfo(guard, ti)
	if err != nil {
		tb.Fatalf("screen: %v", err)
	}
	if err := scr.Init(); err != nil {
		tb.Fatalf("init: %v", err)
	}
	tb.Cleanup(func() {
		guard.SetMuted(false)
		scr.Fini()
	})
	if w, h := scr.Size(); w != cols || h != rows {
		tb.Fatalf("screen is %dx%d, want %dx%d", w, h, cols, rows)
	}
	g := New(scr, cols, rows, opt)
	tb.Cleanup(g.Close)
	tty.capturing = capture
	step(g, 180)
	g.recomputeTarget()
	return g, tty
}

// BenchmarkRenderFull measures one whole frame, g.render(), as the game loop
// runs it: clear, raycast, meshes, selection, HUD, compose (the octant fit)
// and the presenter, into a terminal. "idle" is a still view; "turning"
// turns right one step a frame, as holding an arrow key does. It reports heap
// allocations and the bytes written to the terminal per frame (spec 003
// FR-14). Names give the presenter, the glyph grid's pixels and, below 1,
// the render scale; 430x90 cells is a full-screen kitty on a 3440x1440
// display with 8x16 px cells.
func BenchmarkRenderFull(b *testing.B) {
	for _, c := range []struct {
		pres       string
		glyph      render.Glyph
		cols, rows int
		scale      float64
	}{
		{render.PresentANSI, render.Half, 120, 40, 1},
		{render.PresentTcell, render.Half, 120, 40, 1},
		{render.PresentANSI, render.Octants, 120, 40, 1},
		{render.PresentANSI, render.Half, 430, 90, 1},
		{render.PresentANSI, render.Octants, 430, 90, 1},
		{render.PresentANSI, render.Octants, 430, 90, 0.75},
		{render.PresentANSI, render.Octants, 430, 90, 0.5},
	} {
		gx, gy := c.glyph.Size()
		size := fmt.Sprintf("%dx%dpx", c.cols*gx, c.rows*gy)
		if c.scale < 1 {
			size += fmt.Sprintf("@%d%%", int(c.scale*100))
		}
		for _, tc := range []struct {
			name string
			turn bool
		}{
			{"idle", false},
			{"turning", true},
		} {
			b.Run(c.pres+"/"+tc.name+"/"+size, func(b *testing.B) {
				g, tty := newTtyGame(b, c.cols, c.rows, Options{Present: c.pres, Glyph: c.glyph, Scale: c.scale}, false)
				g.render()
				g.render()
				tty.written.Store(0)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if tc.turn {
						g.cam.Yaw += g.turnSpeed
						g.recomputeTarget()
					}
					g.render()
				}
				b.StopTimer()
				b.ReportMetric(float64(tty.written.Load())/float64(b.N), "B/frame")
			})
		}
	}
}

// BenchmarkFrame times the lit world raycast (Clear + RenderWorld) on the
// generated world from the spawn view, serial and split across GOMAXPROCS
// workers. The names carry the framebuffer size in pixels (spec 003 FR-14).
func BenchmarkFrame(b *testing.B) {
	for _, tc := range []struct {
		name       string
		cols, rows int
	}{
		{"120x80px", 120, 40},
		{"240x134px", 240, 67},
		{"860x360px", 430, 180}, // 430x90 cells of octants, as half-block rows
	} {
		for _, par := range []bool{false, true} {
			name := tc.name + "/serial"
			if par {
				name = tc.name + "/parallel"
			}
			b.Run(name, func(b *testing.B) {
				g, _ := newTtyGame(b, tc.cols, tc.rows, Options{}, false)
				workers := 1
				if par {
					workers = runtime.GOMAXPROCS(0)
				}
				pool := render.NewPool(workers)
				defer pool.Close()
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					g.buf.Clear(render.Sky)
					pool.RenderWorld(g.buf, g.world, g.cam, g.sun, true)
				}
				b.StopTimer()
				b.ReportMetric(float64(workers), "workers")
			})
		}
	}
}
