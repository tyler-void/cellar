package game

import (
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/input"
	"github.com/tyler-void/cellar/internal/physics"
	"github.com/tyler-void/cellar/internal/render"
)

// frameRate is the fixed render + physics cadence.
const frameRate = 30
const dt = 1.0 / float64(frameRate)

// Run drives the game until the player quits. Input is polled on a separate
// goroutine and drained each tick; physics integrates every tick (so gravity
// applies regardless of input).
func (g *Game) Run() {
	events := make(chan tcell.Event, 128)
	quit := make(chan struct{})

	go func() {
		for {
			ev := g.scr.PollEvent()
			if ev == nil {
				return
			}
			select {
			case events <- ev:
			case <-quit:
				return
			}
		}
	}()

	ticker := time.NewTicker(time.Second / frameRate)
	defer ticker.Stop()
	defer g.Close()

	start := time.Now()
	g.recomputeTarget()
	g.render()

	for {
		if g.stepFrame(events, func() float64 { return time.Since(start).Seconds() }) {
			close(quit)
			return
		}
		<-ticker.C
	}
}

// stepFrame runs one tick: it handles every pending event, applies physics
// and renders. While the game is paused (it lost focus, D-014) it waits for
// the next event instead, as often as it takes, with no physics, no raycast
// and no drawing. It returns true when the player quits or the events end.
func (g *Game) stepFrame(events <-chan tcell.Event, now func() float64) (quit bool) {
	var intent physics.Intent
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return true
			}
			if g.handle(ev, &intent) {
				return true
			}
			continue
		default:
		}
		if !g.paused {
			break
		}
		ev, ok := <-events
		if !ok {
			return true
		}
		if g.handle(ev, &intent) {
			return true
		}
	}
	physics.Step(g.world, g.body, intent, g.cam.Yaw, dt)
	g.cam.Pos = g.body.Eye()
	g.recomputeTarget()
	g.renderFrame(now())
	return false
}

// handle processes a single event; returns true on quit.
func (g *Game) handle(ev tcell.Event, intent *physics.Intent) bool {
	switch e := ev.(type) {
	case *tcell.EventResize:
		cols, rows := g.scr.Size()
		g.resize(cols, rows)
	case *tcell.EventFocus:
		g.paused = !e.Focused
	case *tcell.EventKey:
		act, payload := input.Map(e)
		return g.apply(act, payload, intent)
	}
	return false
}

// resize sizes the frame to cols×rows terminal cells and makes the next
// frame a full redraw. The scene buffer grows to hold a full-size octant
// frame, so later scale changes allocate nothing.
func (g *Game) resize(cols, rows int) {
	g.buf.Resize(cols, rows)
	if cap(g.scene.Color) < cols*2*rows*4 {
		g.scene = render.NewSceneBuffer(cols*2, rows*4)
	}
	g.updateAspect()
	g.pres.Invalidate()
}

// setGlyph switches between half-blocks and octants. It allocates nothing.
func (g *Game) setGlyph(gl render.Glyph) {
	g.buf.SetGlyph(gl)
	g.updateAspect()
	g.pres.Invalidate()
	if g.onGlyph != nil {
		g.onGlyph(gl)
	}
}

// updateAspect reads the cell size in pixels from the terminal (tcell's
// WindowSize) and sets the shape of one framebuffer pixel, so blocks stay
// square (spec 003 FR-21). A terminal that reports no pixel size is taken
// to have cells twice as tall as wide.
func (g *Game) updateAspect() {
	cellW, cellH := 1.0, 2.0
	if tty, ok := g.scr.Tty(); ok && tty != nil {
		if ws, err := tty.WindowSize(); err == nil && ws.Width > 0 && ws.Height > 0 && ws.PixelWidth > 0 && ws.PixelHeight > 0 {
			cellW = float64(ws.PixelWidth) / float64(ws.Width)
			cellH = float64(ws.PixelHeight) / float64(ws.Height)
		}
	}
	gx, gy := g.buf.Glyph().Size()
	g.buf.PixelAspect = (cellW / float64(gx)) / (cellH / float64(gy))
}

// renderFrame renders one frame and gives its time to the scaler: the
// whole render(), the write to the terminal included, because a slow
// terminal shows up only there (D-010), and its scene share. now is the game
// time in seconds.
func (g *Game) renderFrame(now float64) {
	t0 := time.Now()
	g.render()
	g.frames++
	g.frameMs = float64(time.Since(t0).Microseconds()) / 1000
	g.scaler.Observe(now, g.frameMs, g.sceneMs)
}

// render runs the full pass order. The scene (raycast, meshes, selection)
// goes into the glyph grid's own pixels, or, when the scale is below 1, into
// the smaller scene buffer that is then scaled up to it (FR-22). Then the HUD
// goes into the overlay, the pool composes every cell (fitting octants), and
// the presenter puts the result on the terminal. It allocates nothing.
func (g *Game) render() {
	out := g.buf
	tgt := out
	if s := g.scaler.Scale(); s < 1 {
		w := int(float64(out.W)*s + 0.5)
		h := int(float64(out.H)*s + 0.5)
		g.scene.ResizePixels(w, h)
		// Same view on screen: the scene's pixels are wider or taller by
		// however much rounding the scale left.
		g.scene.PixelAspect = out.PixelAspect * float64(out.W*g.scene.H) / float64(g.scene.W*out.H)
		tgt = g.scene
	}
	out.Clear(render.Sky)
	if tgt != out {
		tgt.Clear(render.Sky)
	}

	t0 := time.Now()
	g.pool.RenderWorld(tgt, g.world, g.cam, g.sun, g.lit)
	for i := range g.entities {
		render.RenderMesh(tgt, g.entities[i].Mesh, g.entities[i].Pos, g.entities[i].Color, g.cam, g.sun, g.lit)
	}
	render.RenderHeld(tgt, g.heldMesh, render.BlockColor(g.selected), g.cam, g.sun, g.lit)
	render.RenderSelection(tgt, g.target, g.cam)
	g.sceneMs = float64(time.Since(t0).Microseconds()) / 1000
	if tgt != out {
		g.pool.Upscale(out, tgt)
	}

	render.RenderHUD(out, render.HUDState{
		Selected: g.selected,
		Targeted: g.target.OK,
		Flying:   g.body.Mode == physics.Fly,
		Lit:      g.lit,
		Pos:      g.cam.Pos,
		ShowHelp: g.showHelp,
		ShowInfo: g.showInfo,
		Scale:    g.scaler.Scale(),
		FrameMs:  g.frameMs,
	})
	g.pool.Compose(out)
	g.pres.Present(out)
}
