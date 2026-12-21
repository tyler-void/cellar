package game

import (
	"github.com/tyler-void/cellar/internal/input"
	"github.com/tyler-void/cellar/internal/physics"
)

// pathFrames is the length of the fixed test path.
const pathFrames = 200

// pathResize is the frame at which the path resizes the view, and the size it
// resizes to (cells).
const (
	pathResize               = 120
	pathResizeW, pathResizeH = 97, 31
)

// pathStep plays frame i of a fixed path through the game: turning, looking
// down, breaking and placing blocks, toggling help, lighting and flight,
// walking and flying, one resize, switching between half-blocks and octants
// with the O key twice, and three render-scale changes (set directly, as the
// scaler would). It applies the frame's input and one physics tick, as the
// game loop does, but does not render.
func pathStep(g *Game, i int) {
	var in physics.Intent
	act := func(a input.Action, payload int) { g.apply(a, payload, &in) }
	switch {
	case i < 40:
		act(input.LookRight, 0)
	case i < 50:
		act(input.LookDown, 0)
	case i == 52 || i == 54:
		act(input.Break, 0)
	case i == 56:
		act(input.SelectNext, 0)
	case i == 58:
		act(input.Place, 0)
	case i == 62:
		act(input.ToggleHelp, 0)
	case i == 64:
		act(input.ToggleGlyph, 0)
	case i == 70:
		act(input.ToggleLighting, 0)
	case i > 72 && i < 95:
		act(input.MoveForward, 0)
		if i%3 == 0 {
			act(input.LookLeft, 0)
		}
	case i == 95:
		act(input.ToggleFly, 0)
	case i > 95 && i < 115:
		act(input.Jump, 0) // up, while flying
		act(input.LookUp, 0)
	case i == 80:
		g.scaler.idx = 1 // 3/4
	case i == 100:
		g.scaler.idx = 2 // 1/2
	case i == 116:
		act(input.ToggleLighting, 0)
	case i == 125:
		g.scaler.idx = 0
	case i == 132:
		act(input.ToggleGlyph, 0)
	case i == pathResize:
		g.resize(pathResizeW, pathResizeH)
	case i > 120 && i < 150:
		act(input.LookLeft, 0)
		act(input.StrafeRight, 0)
	case i == 150:
		act(input.ToggleHelp, 0)
	case i == 152:
		act(input.SelectSlot, 3)
	case i > 152:
		if i%2 == 0 {
			act(input.LookRight, 0)
		} else {
			act(input.LookDown, 0)
		}
	}
	physics.Step(g.world, g.body, in, g.cam.Yaw, dt)
	g.cam.Pos = g.body.Eye()
	g.recomputeTarget()
}
