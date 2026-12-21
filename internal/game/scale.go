package game

// Render scale (spec 003 FR-22, D-010, D-011). When frames run long, the
// scene is rendered into a smaller buffer and scaled up to the glyph grid.
// The controller here only decides the scale; it is pure, takes the time from
// its caller, and is driven by made-up frame times in the tests.

// scaleSteps are the render scales, largest first.
var scaleSteps = [...]float64{1, 0.75, 0.5}

const (
	// Go down when the smoothed frame time passes downMs.
	downMs = 26.0
	// Go up when the predicted frame time at the next larger scale stays
	// under upMs for upFrames frames in a row (D-011).
	upMs     = 22.0
	upFrames = 60
	// Smoothing of the measured times (exponential moving average).
	emaAlpha = 0.2
	// Spacing between changes, in seconds: steps in the same direction (going
	// down twice when very slow) at least sameDirGap apart, a change of
	// direction at least reverseGap apart, so the scale cannot flap (AC-12).
	sameDirGap = 1.0
	reverseGap = 5.0
	// If a step up is undone by a step down within failedUpWindow seconds, the
	// prediction was wrong for this scene: no step up for upBackoff seconds.
	failedUpWindow = 10.0
	upBackoff      = 30.0
)

// scaler chooses the render scale from measured frame times.
type scaler struct {
	auto bool
	idx  int // into scaleSteps

	primed     bool
	total, ray float64 // smoothed ms: whole frame (D-010) and its raycast share
	good       int     // frames in a row predicted to fit one step up

	changed        bool    // any change yet
	lastChange     float64 // s
	lastDir        int     // +1 down (smaller), -1 up (larger)
	upBlockedUntil float64 // s
}

// newScaler makes a controller. fixed 0 means automatic; otherwise the scale
// stays at the step closest to fixed.
func newScaler(fixed float64) scaler {
	if fixed <= 0 {
		return scaler{auto: true}
	}
	best := 0
	for i, s := range scaleSteps {
		if abs(s-fixed) < abs(scaleSteps[best]-fixed) {
			best = i
		}
	}
	return scaler{idx: best}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// Scale is the current render scale.
func (s *scaler) Scale() float64 { return scaleSteps[s.idx] }

// Observe takes one frame: now in seconds, the whole frame's time in ms
// (render() including the write to the terminal, D-010) and the part of it
// spent rendering the scene, which scales with the pixel count. It reports
// whether the scale changed.
func (s *scaler) Observe(now, totalMs, rayMs float64) bool {
	if !s.auto {
		return false
	}
	if !s.primed {
		s.total, s.ray, s.primed = totalMs, rayMs, true
	} else {
		s.total += emaAlpha * (totalMs - s.total)
		s.ray += emaAlpha * (rayMs - s.ray)
	}

	if s.total > downMs && s.idx < len(scaleSteps)-1 && s.canChange(now, +1) {
		s.step(now, +1)
		return true
	}
	if s.idx == 0 {
		return false
	}
	if s.predictUp() < upMs {
		s.good++
	} else {
		s.good = 0
	}
	if s.good >= upFrames && now >= s.upBlockedUntil && s.canChange(now, -1) {
		s.step(now, -1)
		return true
	}
	return false
}

// predictUp is the expected frame time one step larger (D-011): the scene
// share grows with the pixel count, the rest stays.
func (s *scaler) predictUp() float64 {
	r := scaleSteps[s.idx-1] / scaleSteps[s.idx]
	return s.ray*r*r + (s.total - s.ray)
}

func (s *scaler) canChange(now float64, dir int) bool {
	if !s.changed {
		return true
	}
	gap := sameDirGap
	if dir != s.lastDir {
		gap = reverseGap
	}
	return now-s.lastChange >= gap
}

// step moves one step (+1 smaller, -1 larger) and carries the smoothed times
// over to the new scale, so the next decision starts from a fair estimate.
func (s *scaler) step(now float64, dir int) {
	if dir > 0 && s.changed && s.lastDir < 0 && now-s.lastChange < failedUpWindow {
		s.upBlockedUntil = now + upBackoff
	}
	r := scaleSteps[s.idx+dir] / scaleSteps[s.idx]
	rest := s.total - s.ray
	s.ray *= r * r
	s.total = s.ray + rest
	s.idx += dir
	s.good = 0
	s.changed, s.lastChange, s.lastDir = true, now, dir
}
