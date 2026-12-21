package render

import (
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/world"
)

// bandRows is how many pixel rows a worker claims at a time. Bands are small
// so that cheap rows (sky) and expensive rows (ground, with shadow rays and
// AO) spread evenly over the workers.
const bandRows = 4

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
	pass    worldPass    // written before the tokens are sent, read after
	next    atomic.Int64 // first row of the next unclaimed band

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
	h := p.pass.b.H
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
		p.pass.rows(y0, y1)
	}
}

// RenderWorld is RenderWorld split across the pool's workers. It returns when
// every row is done. If rendering panicked on any worker, it panics with a
// *WorkerPanic after all workers have stopped.
func (p *Pool) RenderWorld(b *Buffer, w *world.World, cam *camera.Camera, sun Sun, lit bool) {
	p.pass = newWorldPass(b, w, cam, sun, lit)
	if p.helpers == 0 {
		p.pass.rows(0, b.H)
		return
	}
	p.next.Store(0)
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
