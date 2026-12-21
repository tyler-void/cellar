package game

import (
	"math/rand/v2"
	"testing"
)

// cost is a made-up frame time at a render scale: the scene share (ray) and
// the whole frame (total), in ms. frame is the frame number.
type cost func(scale float64, frame int) (total, ray float64)

// sceneCost is the usual model: the scene share grows with the pixel count
// (scale²), the rest (output, HUD, compose) does not.
func sceneCost(rayFull, rest float64) cost {
	return func(s float64, _ int) (float64, float64) {
		ray := rayFull * s * s
		return ray + rest, ray
	}
}

// change is one scale change: when (s) and to what.
type change struct {
	at    float64
	scale float64
}

// drive runs the controller for the given seconds of game time. Frames come
// at 30 Hz, or slower when a frame takes longer than a tick.
func drive(s *scaler, seconds float64, c cost) []change {
	var out []change
	now := 0.0
	for f := 0; now < seconds; f++ {
		total, ray := c(s.Scale(), f)
		if s.Observe(now, total, ray) {
			out = append(out, change{now, s.Scale()})
		}
		step := 1.0 / 30
		if total/1000 > step {
			step = total / 1000
		}
		now += step
	}
	return out
}

// noFlap fails t if the scale reverses direction within 5 s: down then up,
// or up then down (AC-12). Two steps the same way (settling from full size
// to 1/2) may be closer.
func noFlap(t *testing.T, cs []change) {
	t.Helper()
	prev := 1.0
	dirs := make([]bool, len(cs)) // true: down
	for i, c := range cs {
		dirs[i] = c.scale < prev
		prev = c.scale
		if i > 0 && dirs[i] != dirs[i-1] && c.at-cs[i-1].at < reverseGap {
			t.Fatalf("scale reversed within %.1f s: %v", c.at-cs[i-1].at, cs)
		}
	}
}

// atMostOnePer5s fails t if any 5 s window after settle holds two changes.
func atMostOnePer5s(t *testing.T, cs []change, settle float64) {
	t.Helper()
	for i := 1; i < len(cs); i++ {
		if cs[i-1].at >= settle && cs[i].at-cs[i-1].at < 5 {
			t.Fatalf("two changes within 5 s of steady turning: %v", cs)
		}
	}
}

func TestScaleGoesDownWhenSlow(t *testing.T) {
	s := newScaler(0)
	cs := drive(&s, 30, sceneCost(24, 6)) // 30 ms at full size
	if len(cs) != 1 || s.Scale() != 0.75 {
		t.Fatalf("30 ms frames should settle at 3/4 with one change, got %v", cs)
	}

	s = newScaler(0)
	cs = drive(&s, 30, sceneCost(60, 6)) // 66 ms: one step is not enough
	if len(cs) != 2 || s.Scale() != 0.5 {
		t.Fatalf("66 ms frames should settle at 1/2 with two changes, got %v", cs)
	}
	if cs[1].at-cs[0].at < sameDirGap {
		t.Fatalf("two steps down less than 1 s apart: %v", cs)
	}
}

// TestScaleRecoversFromHiccup: one frame of 150 ms (a slow write, say) may
// push the scale down, but once frames are fast again it comes back to full
// size and stays there.
func TestScaleRecoversFromHiccup(t *testing.T) {
	// 21 ms at full size: 12 ms of scene, 9 ms of rest. At 3/4 that is
	// 15.75 ms, so a rule of "go up when under 14 ms" would stay at 3/4 for
	// good; D-011's prediction (21 ms) brings it back.
	s := newScaler(0)
	normal := sceneCost(12, 9)
	hiccup := func(sc float64, f int) (float64, float64) {
		total, ray := normal(sc, f)
		if f == 100 {
			total += 134
		}
		return total, ray
	}
	cs := drive(&s, 40, hiccup)
	if s.Scale() != 1 {
		t.Fatalf("scale should be back at full size, is %v after %v", s.Scale(), cs)
	}
	if len(cs) != 2 || cs[0].scale != 0.75 || cs[1].scale != 1 {
		t.Fatalf("want one step down and one back up, got %v", cs)
	}
	noFlap(t, cs)
}

// TestScaleDoesNotFlap is AC-12 with noisy frame times around the
// thresholds: over two minutes of steady turning, never two changes in
// opposite directions within 5 s, and at most a handful of changes at all.
func TestScaleDoesNotFlap(t *testing.T) {
	for _, mean := range []float64{20, 24, 26, 28, 32} {
		for seed := uint64(1); seed <= 5; seed++ {
			r := rand.New(rand.NewPCG(seed, 7))
			noisy := func(sc float64, _ int) (float64, float64) {
				ray := (mean*0.6 + r.Float64()*8 - 4) * sc * sc
				rest := mean*0.4 + r.Float64()*6 - 3
				return ray + rest, ray
			}
			s := newScaler(0)
			cs := drive(&s, 120, noisy)
			noFlap(t, cs)
			atMostOnePer5s(t, cs, 10)
			if len(cs) > 3 {
				t.Fatalf("mean %v ms seed %d: %d changes in 2 min: %v", mean, seed, len(cs), cs)
			}
		}
	}
}

// TestScaleWrongPrediction: when the prediction is wrong (here the rest also
// shrinks with the scale, so going up costs more than predicted), the scale
// may go up once, comes down again no sooner than 5 s later, and then stays
// down for at least the 30 s backoff.
func TestScaleWrongPrediction(t *testing.T) {
	wrong := func(sc float64, _ int) (float64, float64) {
		ray := 8 * sc * sc
		rest := 20 * sc * sc
		return ray + rest, ray // 28 ms at full size, 15.75 at 3/4
	}
	s := newScaler(0)
	cs := drive(&s, 120, wrong)
	noFlap(t, cs)
	atMostOnePer5s(t, cs, 0)
	ups := 0
	for i, c := range cs {
		if i > 0 && c.scale > cs[i-1].scale {
			ups++
			if i >= 2 && c.at-cs[i-1].at < upBackoff && cs[i-1].at-cs[i-2].at < failedUpWindow {
				t.Fatalf("went up again within the backoff after a failed step up: %v", cs)
			}
		}
	}
	if ups > 4 {
		t.Fatalf("%d steps up in 2 min: %v", ups, cs)
	}
}

func TestScaleFixed(t *testing.T) {
	for _, want := range []float64{1, 0.75, 0.5} {
		s := newScaler(want)
		if cs := drive(&s, 10, sceneCost(60, 30)); len(cs) != 0 || s.Scale() != want {
			t.Fatalf("fixed %v: scale %v, changes %v", want, s.Scale(), cs)
		}
	}
}
