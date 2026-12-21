package game

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/geom"
)

// TestPauseAndResume is spec 003 D-014: when the game loses focus (the
// browser page sends tcell.EventFocus when Esc releases the keyboard, the
// canvas scrolls out of view or the tab is hidden), a tick waits for the next
// event instead of running: no physics, no raycast, no drawing. Focus back
// resumes at once with one frame.
func TestPauseAndResume(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180)
	// Lift the player into the air, so a tick that ran physics would show.
	g.body.Feet = g.body.Feet.Add(geom.Vec3{Y: 5})
	g.cam.Pos = g.body.Eye()
	now := func() float64 { return 0 }

	events := make(chan tcell.Event, 4)
	if g.stepFrame(events, now) || g.frames != 1 {
		t.Fatalf("an unpaused tick should render once, frames = %d", g.frames)
	}
	feet := g.body.Feet

	events <- tcell.NewEventFocus(false)
	done := make(chan bool, 1)
	go func() { done <- g.stepFrame(events, now) }()
	select {
	case <-done:
		t.Fatal("a paused tick returned instead of waiting for focus")
	case <-time.After(150 * time.Millisecond):
	}

	events <- tcell.NewEventFocus(true)
	select {
	case quit := <-done:
		if quit {
			t.Fatal("focus back should not quit")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("focus back did not resume the game")
	}
	if g.frames != 2 {
		t.Fatalf("the paused wait drew %d frames; want exactly one, after focus came back", g.frames-1)
	}
	if g.body.Feet.Y >= feet.Y {
		t.Fatal("after resuming, gravity should act again")
	}

	// Pausing then closing the events ends the game without a frame.
	events <- tcell.NewEventFocus(false)
	close(events)
	if !g.stepFrame(events, now) || g.frames != 2 {
		t.Fatalf("closed events while paused should end the loop with no frame (frames %d)", g.frames)
	}
}
