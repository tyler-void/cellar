package game

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tyler-void/cellar/internal/input"
	"github.com/tyler-void/cellar/internal/physics"
	"github.com/tyler-void/cellar/internal/render"
	"github.com/tyler-void/cellar/internal/world"
)

func newSimGame(t *testing.T) (*Game, tcell.SimulationScreen) {
	t.Helper()
	scr := tcell.NewSimulationScreen("")
	if err := scr.Init(); err != nil {
		t.Fatalf("sim screen init: %v", err)
	}
	scr.SetSize(120, 40)
	return New(scr, 120, 40, Options{}), scr
}

func step(g *Game, n int) {
	for i := 0; i < n; i++ {
		physics.Step(g.world, g.body, physics.Intent{}, g.cam.Yaw, dt)
		g.cam.Pos = g.body.Eye()
	}
}

func TestNewGeneratesWorld(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	solid := 0
	for _, b := range g.world.Blocks {
		if b.IsSolid() {
			solid++
		}
	}
	if solid == 0 {
		t.Fatal("generated world has no solid blocks")
	}
}

func TestPlayerFallsAndLands(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180) // a few seconds of physics
	if !g.body.Grounded {
		t.Fatal("player should land (be grounded) after falling onto the generated ground")
	}
	if physics.Overlaps(g.world, g.body.Feet, g.body.Half, g.body.Height) {
		t.Fatal("landed player overlaps terrain")
	}
}

func TestFramePipeline(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180)
	for i := 0; i < 3; i++ {
		g.render() // must not panic with lighting on
	}
	g.cam.Pitch = -1.2
	g.recomputeTarget()
	if !g.target.OK {
		t.Fatal("looking down at the ground should yield a target block")
	}
}

func TestEditFlow(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180)
	g.cam.Pitch = -1.4
	g.recomputeTarget()
	if !g.target.OK {
		t.Skip("no ground target at this spawn (generation-dependent)")
	}
	bx, by, bz := g.target.X, g.target.Y, g.target.Z
	var in physics.Intent
	g.apply(input.Break, 0, &in)
	if g.world.Solid(bx, by, bz) {
		t.Fatal("Break did not clear the targeted block")
	}
	if g.apply(input.Quit, 0, &in) != true {
		t.Fatal("Quit should return true")
	}
}

func TestFlyToggle(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	var in physics.Intent
	g.apply(input.ToggleFly, 0, &in)
	if g.body.Mode != physics.Fly {
		t.Fatal("ToggleFly should switch to Fly mode")
	}
	g.apply(input.ToggleFly, 0, &in)
	if g.body.Mode != physics.Walk {
		t.Fatal("ToggleFly should switch back to Walk mode")
	}
}

func TestSelectCycling(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	var in physics.Intent
	start := g.selected
	g.apply(input.SelectNext, 0, &in)
	if g.selected == start && len(world.Placeable) > 1 {
		t.Fatal("SelectNext did not change the selected block")
	}
	g.apply(input.SelectSlot, 2, &in)
	if g.selected != world.Placeable[2] {
		t.Fatalf("SelectSlot(2) -> %v, want %v", g.selected, world.Placeable[2])
	}
}

func TestPlaceRejectedInsidePlayer(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	step(g, 180)
	// Aim straight down at the block under the feet; placing on its top face
	// would land in the player's own body and must be rejected.
	g.cam.Pitch = -1.5
	g.recomputeTarget()
	if !g.target.OK {
		t.Skip("no target under feet")
	}
	dx, dy, dz := g.target.Face.Normal()
	nx, ny, nz := g.target.X+dx, g.target.Y+dy, g.target.Z+dz
	before := g.world.At(nx, ny, nz)
	if g.body.OccupiesCell(nx, ny, nz) {
		var in physics.Intent
		g.apply(input.Place, 0, &in)
		if g.world.At(nx, ny, nz) != before {
			t.Fatal("placed a block inside the player's body")
		}
	}
}

// Hiding the help overlay must clear its text even where the scene under it is
// unchanged (plain sky): Present skips unchanged cells, so the HUD has to mark
// the cells it drew for redraw.
func TestHUDClearsWhenHelpHidden(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	g.cam.Pitch = 1.2 // look up: rows 0-2 are uniform sky in both frames
	g.render()
	if r, _, _, _ := scr.GetContent(5, 1); r == '▀' {
		t.Fatal("help line should be drawn on row 1 while help is shown")
	}
	g.showHelp = false
	g.render()
	for x := 1; x < 45; x++ {
		if r, _, _, _ := scr.GetContent(x, 1); r != '▀' {
			t.Fatalf("stale help text %q at (%d,1) after hiding help", r, x)
		}
	}
}

// TestFixedGlyph: with FixedGlyph (the browser build) the O key changes
// nothing; without it, O switches to octants.
func TestFixedGlyph(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		scr := tcell.NewSimulationScreen("")
		if err := scr.Init(); err != nil {
			t.Fatal(err)
		}
		scr.SetSize(40, 10)
		g := New(scr, 40, 10, Options{FixedGlyph: fixed})
		var in physics.Intent
		g.apply(input.ToggleGlyph, 0, &in)
		if got, want := g.buf.Glyph() == render.Octants, !fixed; got != want {
			t.Errorf("FixedGlyph=%v: octants after O = %v, want %v", fixed, got, want)
		}
		g.Close()
		scr.Fini()
	}
}

// TestStartYaw: the start yaw is where the camera first looks; the default is
// 0, which the benchmarks' "from spawn" view and the demo path rely on.
func TestStartYaw(t *testing.T) {
	g, scr := newSimGame(t)
	defer scr.Fini()
	if g.cam.Yaw != 0 {
		t.Fatalf("default start yaw %v, want 0", g.cam.Yaw)
	}
	scr2 := tcell.NewSimulationScreen("")
	if err := scr2.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr2.Fini()
	g2 := New(scr2, 40, 10, Options{StartYaw: FirstViewYaw})
	defer g2.Close()
	if g2.cam.Yaw != FirstViewYaw {
		t.Fatalf("start yaw %v, want %v", g2.cam.Yaw, FirstViewYaw)
	}
}
