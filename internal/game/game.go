// Package game wires the world, camera, physics, renderer, and input together
// and runs the fixed-timestep loop. It owns the player body and view state.
package game

import (
	"runtime"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/entity"
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/physics"
	"github.com/tyler-void/cellar/internal/render"
	"github.com/tyler-void/cellar/internal/world"
)

// Game holds all mutable run state.
type Game struct {
	scr    tcell.Screen
	world  *world.World
	cam    *camera.Camera
	body   *physics.Body
	buf    *render.Buffer // the glyph grid the presenter shows
	scene  *render.Buffer // where the scene renders when the scale is below 1
	pool   *render.Pool
	pres   render.Presenter
	scaler scaler
	sun    render.Sun
	target world.Hit

	entities []entity.Entity
	heldMesh []geom.Triangle

	selected  world.Block
	selSlot   int
	reach     float64
	turnSpeed float64
	lit       bool
	showHelp  bool
	showInfo  bool
	// paused: the game has lost focus (tcell.EventFocus, sent by the browser
	// page). While paused the loop waits for events and draws nothing (D-014).
	paused     bool
	onGlyph    func(render.Glyph)
	fixedGlyph bool
	frames     int // frames rendered, for tests

	// Times of the last frame, in ms: the whole render() (D-010) and the
	// scene share (raycast, meshes, selection), for the scaler and the HUD.
	frameMs, sceneMs float64
}

// Options choose how frames are drawn and reach the terminal. The zero value
// is the default: half-blocks, automatic scale, automatic presenter.
type Options struct {
	Present string       // render.PresentAuto (""), PresentANSI or PresentTcell
	Tol     int          // ANSI presenter colour tolerance; 0 is lossless
	Glyph   render.Glyph // render.Half or render.Octants (main resolves "auto")
	Scale   float64      // 0: automatic (FR-22); else fixed at 1, 0.75 or 0.5
	// OnGlyph, if set, hears every glyph mode in effect, the first included
	// (the browser page sizes its cells by it).
	OnGlyph func(render.Glyph)
	// FixedGlyph ignores the O key: the glyph mode stays as Glyph.
	FixedGlyph bool
	// StartYaw is where the player first looks, in radians (0 faces +Z).
	// The default 0 keeps the tests, the "from spawn" benchmarks and the
	// README demo path as they are; main passes FirstViewYaw.
	StartYaw float64
}

// FirstViewYaw is the view a player gets on starting the game (spec 003
// D-016): sunlit trees and the sand basin, instead of the shaded side of the
// pine that fills the middle of the picture at yaw 0.
const FirstViewYaw = 4.8

// New builds a game with a freshly generated world sized to the terminal. The
// player spawns above the surface in walking mode under a fixed sun.
func New(scr tcell.Screen, cols, rows int, opt Options) *Game {
	w := world.New(64, 32, 64)
	spawnY := world.Generate(w)

	body := physics.NewBody(geom.Vec3{
		X: float64(w.SX)/2 + 0.5,
		Y: float64(spawnY),
		Z: float64(w.SZ)/2 + 0.5,
	})
	cam := &camera.Camera{Pos: body.Eye(), Yaw: opt.StartYaw, Pitch: -0.2, FOV: 1.3}

	g := &Game{
		scr:       scr,
		world:     w,
		cam:       cam,
		body:      body,
		buf:       render.NewBuffer(cols, rows),
		scene:     render.NewSceneBuffer(cols*2, rows*4),
		pool:      render.NewPool(runtime.GOMAXPROCS(0)),
		scaler:    newScaler(opt.Scale),
		pres:      render.NewPresenter(scr, opt.Present, opt.Tol),
		sun:       render.DefaultSun(),
		selected:  world.Placeable[0],
		selSlot:   0,
		reach:     5.0,
		turnSpeed: 0.08,
		lit:       true,
		showHelp:  true,
		heldMesh:  entity.Cube(0.35),
	}

	ex, ez := w.SX/2+4, w.SZ/2+2
	ey := surfaceTop(w, ex, ez) + 1
	g.entities = []entity.Entity{
		{
			Pos:   geom.Vec3{X: float64(ex) + 0.5, Y: float64(ey) + 0.5, Z: float64(ez) + 0.5},
			Mesh:  entity.Cube(0.9),
			Color: geom.RGB{R: 220, G: 60, B: 200},
		},
	}
	g.onGlyph = opt.OnGlyph
	g.fixedGlyph = opt.FixedGlyph
	g.buf.SetGlyph(opt.Glyph)
	g.updateAspect()
	if g.onGlyph != nil {
		g.onGlyph(opt.Glyph)
	}
	return g
}

// Close stops the render workers and hands the terminal back to tcell. The
// game must not render afterwards.
func (g *Game) Close() {
	g.pool.Close()
	g.pres.Close()
}

func surfaceTop(w *world.World, x, z int) int {
	for y := w.SY - 1; y >= 0; y-- {
		if w.Solid(x, y, z) {
			return y
		}
	}
	return 0
}

// Poster renders the first view a player gets, after landing, with no HUD:
// the browser page shows it before anything loads. It is the same scene as
// the game's first frames, drawn on a simulation screen.
func Poster(cols, rows int, opt Options) *render.Buffer {
	scr := tcell.NewSimulationScreen("")
	if err := scr.Init(); err != nil {
		panic(err)
	}
	defer scr.Fini()
	scr.SetSize(cols, rows)
	g := New(scr, cols, rows, opt)
	defer g.Close()
	for i := 0; i < 180; i++ { // land
		physics.Step(g.world, g.body, physics.Intent{}, g.cam.Yaw, dt)
	}
	g.cam.Pos = g.body.Eye()
	g.recomputeTarget()
	b := g.buf
	b.Clear(render.Sky)
	g.pool.RenderWorld(b, g.world, g.cam, g.sun, g.lit)
	for i := range g.entities {
		render.RenderMesh(b, g.entities[i].Mesh, g.entities[i].Pos, g.entities[i].Color, g.cam, g.sun, g.lit)
	}
	render.RenderHeld(b, g.heldMesh, render.BlockColor(g.selected), g.cam, g.sun, g.lit)
	render.RenderSelection(b, g.target, g.cam)
	return b
}
