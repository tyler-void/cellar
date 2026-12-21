package render

import (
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
type Pool struct {
	helpers int           // goroutines besides the caller
	start   chan struct{} // one token per helper per frame
	done    sync.WaitGroup
	pass    worldPass    // written before the tokens are sent, read after
	next    atomic.Int64 // first row of the next unclaimed band
}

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
		p.work()
		p.done.Done()
	}
}

func (p *Pool) work() {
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
		p.pass.rows(y0, y1)
	}
}

// RenderWorld is RenderWorld split across the pool's workers. It returns when
// every row is done.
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
	p.work()
	p.done.Wait()
}

// Close stops the helper goroutines. The pool must not be used afterwards.
func (p *Pool) Close() { close(p.start) }
