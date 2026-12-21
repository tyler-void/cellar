package game

import (
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/render"
)

// countingTty is a tcell.Tty with no terminal behind it. It discards what tcell
// writes and counts the bytes, so the whole output path (Present, the HUD and
// Show) runs as it does in a real terminal and can be measured headlessly. The
// simulation screen cannot do this: it never encodes escape sequences.
type countingTty struct {
	cols, rows int
	written    atomic.Int64
	done       chan struct{}
	once       sync.Once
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
	return tcell.WindowSize{Width: t.cols, Height: t.rows}, nil
}

// Read blocks until the screen shuts down: there is no input.
func (t *countingTty) Read([]byte) (int, error) {
	<-t.done
	return 0, io.EOF
}

func (t *countingTty) Write(p []byte) (int, error) {
	t.written.Add(int64(len(p)))
	return len(p), nil
}

// newTtyGame builds a game on a real terminfo screen (xterm-kitty, truecolor)
// backed by a countingTty, and lets the player land so every frame afterwards
// is steady state.
func newTtyGame(b *testing.B, cols, rows int) (*Game, *countingTty) {
	b.Helper()
	b.Setenv("COLORTERM", "truecolor")
	ti, err := tcell.LookupTerminfo("xterm-kitty")
	if err != nil {
		b.Fatalf("terminfo: %v", err)
	}
	tty := newCountingTty(cols, rows)
	scr, err := tcell.NewTerminfoScreenFromTtyTerminfo(tty, ti)
	if err != nil {
		b.Fatalf("screen: %v", err)
	}
	if err := scr.Init(); err != nil {
		b.Fatalf("init: %v", err)
	}
	b.Cleanup(scr.Fini)
	if w, h := scr.Size(); w != cols || h != rows {
		b.Fatalf("screen is %dx%d, want %dx%d", w, h, cols, rows)
	}
	g := New(scr, cols, rows)
	step(g, 180)
	g.recomputeTarget()
	return g, tty
}

// BenchmarkRenderFull measures one whole frame, g.render(), as the game loop
// runs it: clear, raycast, meshes, selection, Present, HUD and Show into a
// terminal. "idle" is a still view; "turning" turns right one step a frame,
// as holding an arrow key does. It reports heap allocations and the bytes
// written to the terminal per frame. It only reports: nothing here fails on a
// high number (spec 003 FR-11 adds that gate).
func BenchmarkRenderFull(b *testing.B) {
	for _, tc := range []struct {
		name string
		turn bool
	}{
		{"idle/120x80px", false},
		{"turning/120x80px", true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			g, tty := newTtyGame(b, 120, 40)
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

// BenchmarkWorldFrame times the lit raycast (Clear + RenderWorld) on the
// generated world from the spawn view, which costs more than the flat wall in
// render.BenchmarkFrame. The names carry the framebuffer size in pixels.
func BenchmarkWorldFrame(b *testing.B) {
	for _, tc := range []struct {
		name       string
		cols, rows int
	}{
		{"120x80px", 120, 40},
		{"240x134px", 240, 67},
	} {
		b.Run(tc.name, func(b *testing.B) {
			g, _ := newTtyGame(b, tc.cols, tc.rows)
			if g.buf.W*g.buf.H == 0 {
				b.Fatal("empty buffer")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				g.buf.Clear(render.Sky)
				render.RenderWorld(g.buf, g.world, g.cam, g.sun, true)
			}
		})
	}
}
