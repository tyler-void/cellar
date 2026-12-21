package render

import (
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/world"
)

// bandRows is how many rows a worker claims at a time: pixel rows for the
// world raycast and for upscaling, cell rows for compose. Bands are small so
// that cheap rows (sky) and expensive rows (ground, with shadow rays and AO)
// spread evenly over the workers.
const bandRows = 4

// poolJob is the kind of work a frame's bands do.
type poolJob uint8

const (
	jobWorld   poolJob = iota // worldPass.rows over pixel rows
	jobCompose                // Buffer.composeRows over cell rows
	jobUpscale                // Buffer.upscaleRows over pixel rows
)

// Pool renders the world pass on several goroutines (spec 003 FR-13). The
// goroutines start once, in NewPool, and wait for work between frames, so a
// frame starts no goroutine and allocates nothing. Each frame, workers claim
// bands of rows from a shared counter until none are left; the calling
// goroutine works too. Every pixel is computed by worldPass.rows, the same
// code RenderWorld runs, so the frame is identical to the serial one.
//
// A panic while rendering, on any worker, is recovered there, and the first
// one is raised again on the calling goroutine once every worker has stopped
// (WorkerPanic). A panic on a helper goroutine would otherwise end the
// process without running main's deferred Fini, leaving the terminal in the
// alternate screen.
type Pool struct {
	helpers int           // goroutines besides the caller
	start   chan struct{} // one token per helper per frame
	done    sync.WaitGroup
	// The current job, written before the tokens are sent and read after.
	job      poolJob
	pass     worldPass
	dst, src *Buffer
	limit    int          // rows in the job
	next     atomic.Int64 // first row of the next unclaimed band

	mu       sync.Mutex
	panicked *WorkerPanic // first panic of the current frame
}

// WorkerPanic is what Pool.RenderWorld panics with when rendering panicked:
// the original value and the stack of the goroutine where it happened.
type WorkerPanic struct {
	Value any
	Stack []byte
}

func (e *WorkerPanic) Error() string {
	return fmt.Sprintf("render worker panicked: %v\n\n%s", e.Value, e.Stack)
}

// testBandHook, when set by a test, runs before each band; helper says
// whether the band runs on a helper goroutine rather than the caller.
var testBandHook func(y0 int, helper bool)

// NewPool starts a pool with the given number of workers, counting the
// goroutine that calls RenderWorld. With one worker it renders serially.
func NewPool(workers int) *Pool {
	if workers < 1 {
		workers = 1
	}
	p := &Pool{helpers: workers - 1, start: make(chan struct{}, workers)}
	for i := 0; i < p.helpers; i++ {
		go p.loop()
	}
	return p
}

// Workers is the number of goroutines that render a frame, the caller included.
func (p *Pool) Workers() int { return p.helpers + 1 }

func (p *Pool) loop() {
	for range p.start {
		p.safeWork(true)
		p.done.Done()
	}
}

// safeWork runs work and records a panic instead of letting it escape.
func (p *Pool) safeWork(helper bool) {
	defer func() {
		if r := recover(); r != nil {
			p.mu.Lock()
			if p.panicked == nil {
				p.panicked = &WorkerPanic{Value: r, Stack: debug.Stack()}
			}
			p.mu.Unlock()
		}
	}()
	p.work(helper)
}

func (p *Pool) work(helper bool) {
	h := p.limit
	for {
		y0 := int(p.next.Add(bandRows)) - bandRows
		if y0 >= h {
			return
		}
		y1 := y0 + bandRows
		if y1 > h {
			y1 = h
		}
		if testBandHook != nil {
			testBandHook(y0, helper)
		}
		switch p.job {
		case jobWorld:
			p.pass.rows(y0, y1)
		case jobCompose:
			p.dst.composeRows(y0, y1)
		case jobUpscale:
			p.dst.upscaleRows(p.src, y0, y1)
		}
	}
}

// RenderWorld is RenderWorld split across the pool's workers. It returns when
// every row is done. If rendering panicked on any worker, it panics with a
// *WorkerPanic after all workers have stopped.
func (p *Pool) RenderWorld(b *Buffer, w *world.World, cam *camera.Camera, sun Sun, lit bool) {
	p.pass = newWorldPass(b, w, cam, sun, lit)
	p.run(jobWorld, b.H)
}

// Compose is Buffer.Compose split across the pool's workers.
func (p *Pool) Compose(b *Buffer) {
	p.dst = b
	p.run(jobCompose, b.rows)
	b.composed = true
}

// Upscale is Buffer.Upscale split across the pool's workers.
func (p *Pool) Upscale(dst, src *Buffer) {
	p.dst, p.src = dst, src
	p.run(jobUpscale, dst.H)
	dst.composed = false
}

// run does one job over limit rows: on the caller alone when the pool has
// no helpers, otherwise across every worker. A panic in any worker is raised
// again here, after all of them have stopped.
func (p *Pool) run(job poolJob, limit int) {
	p.job, p.limit = job, limit
	p.next.Store(0)
	if p.helpers == 0 {
		p.work(false)
		return
	}
	p.done.Add(p.helpers)
	for i := 0; i < p.helpers; i++ {
		p.start <- struct{}{}
	}
	p.safeWork(false)
	p.done.Wait()
	if p.panicked != nil {
		e := p.panicked
		p.panicked = nil
		panic(e)
	}
}

// Close stops the helper goroutines. The pool must not be used afterwards.
func (p *Pool) Close() { close(p.start) }
