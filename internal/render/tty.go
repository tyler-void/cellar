package render

import (
	"sync"

	"github.com/gdamore/tcell/v2"
)

// GuardedTty wraps the tty that tcell draws to, so that tcell and the ANSI
// presenter can never interleave their output (spec 003 FR-9).
//
// tcell does not only write when the program calls Show: its own goroutine
// redraws the whole screen when the window is resized (tScreen.mainLoop), and
// the resize also replaces its cell buffer, which drops any LockRegion. So
// locking cells is not enough. Instead, every write goes through one mutex,
// and while the ANSI presenter owns the screen, writes from tcell are dropped
// (Muted). The presenter writes with WriteFrame, which is never dropped.
// Unmute before tcell's Fini, so it can restore the terminal.
type GuardedTty struct {
	tcell.Tty
	mu    sync.Mutex
	muted bool
}

// NewGuardedTty wraps t.
func NewGuardedTty(t tcell.Tty) *GuardedTty { return &GuardedTty{Tty: t} }

// Write is tcell's path to the terminal. It is dropped while muted.
func (g *GuardedTty) Write(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.muted {
		return len(p), nil
	}
	return g.Tty.Write(p)
}

// WriteFrame is the ANSI presenter's path to the terminal. It is never dropped.
func (g *GuardedTty) WriteFrame(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.Tty.Write(p)
}

// SetMuted starts or stops dropping tcell's writes.
func (g *GuardedTty) SetMuted(m bool) {
	g.mu.Lock()
	g.muted = m
	g.mu.Unlock()
}
