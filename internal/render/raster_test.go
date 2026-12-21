package render

import (
	"math"
	"testing"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/entity"
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

// countNonSky returns how many pixels differ from the sky color.
func countNonSky(b *Buffer) int {
	n := 0
	for _, c := range b.Color {
		if c != Sky {
			n++
		}
	}
	return n
}

// TestEntityOcclusion is the proof that the hybrid shares one depth buffer:
// an entity behind a wall must not be drawn; the same entity in front must be.
func TestEntityOcclusion(t *testing.T) {
	cam := &camera.Camera{Pos: geom.Vec3{X: 0, Y: 0, Z: 0}, Yaw: 0, Pitch: 0, FOV: 1.2}
	cube := entity.Cube(1.5)
	red := geom.RGB{R: 255, G: 0, B: 0}

	// Wall directly ahead at z=10.
	w := world.New(40, 40, 40)
	// center the world around the camera line by offsetting via cam? Simpler:
	// put a wall plane the ray actually crosses. Camera at origin looks +Z, so
	// world cells with negative coords are out of bounds. Move camera into the
	// grid instead.
	cam.Pos = geom.Vec3{X: 20, Y: 20, Z: 2}
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			w.Set(x, y, 10, world.Stone)
		}
	}

	// Case 1: entity BEHIND the wall (z=20). Render world then entity.
	behind := NewBuffer(60, 30)
	behind.Clear(Sky)
	RenderWorld(behind, w, cam, DefaultSun(), false)
	before := countNonSky(behind)
	RenderMesh(behind, cube, geom.Vec3{X: 20, Y: 20, Z: 20}, red, cam, DefaultSun(), false)
	afterBehind := countNonSky(behind)
	redBehind := countReddish(behind)

	if redBehind != 0 {
		t.Fatalf("entity behind the wall leaked %d red pixels (should be fully occluded)", redBehind)
	}
	_ = before
	_ = afterBehind

	// Case 2: entity IN FRONT of the wall (z=5). Should draw red pixels.
	front := NewBuffer(60, 30)
	front.Clear(Sky)
	RenderWorld(front, w, cam, DefaultSun(), false)
	RenderMesh(front, cube, geom.Vec3{X: 20, Y: 20, Z: 5}, red, cam, DefaultSun(), false)
	if countReddish(front) == 0 {
		t.Fatal("entity in front of the wall was not drawn")
	}
}

// countReddish counts pixels of a shaded pure-red mesh: some red, no green or
// blue. Sky and the grey wall never match.
func countReddish(b *Buffer) int {
	n := 0
	for _, p := range b.Color {
		if p.R > 0 && p.G == 0 && p.B == 0 {
			n++
		}
	}
	return n
}

// TestMeshLightFollowsSun checks FR-6's rule: a face toward the sun gets
// ambient + intensity·(n·L), a face away from it gets only ambient (scaled
// 1.0 for the bottom), and the unlit path matches the world's per-face factors.
func TestMeshLightFollowsSun(t *testing.T) {
	sun := DefaultSun()
	up := geom.Vec3{Y: 1}
	want := sun.Ambient*ambientY + sun.Intensity*up.Dot(sun.Dir)
	if want > 1 {
		want = 1
	}
	if got := meshLight(up, sun, true); math.Abs(got-want) > 1e-12 {
		t.Fatalf("top face: got %.4f, want %.4f", got, want)
	}
	if got := meshLight(geom.Vec3{Y: -1}, sun, true); got != sun.Ambient {
		t.Fatalf("face away from the sun: got %.4f, want ambient %.4f", got, sun.Ambient)
	}
	if meshLight(up, sun, true) <= meshLight(geom.Vec3{X: -1}, sun, true) {
		t.Fatal("a face toward the sun should be brighter than one turned away")
	}
	for _, c := range []struct {
		n    geom.Vec3
		face world.Face
	}{
		{geom.Vec3{Y: 1}, world.FacePosY},
		{geom.Vec3{Y: -1}, world.FaceNegY},
		{geom.Vec3{X: -1}, world.FaceNegX},
		{geom.Vec3{Z: 1}, world.FacePosZ},
	} {
		if got, want := meshLight(c.n, sun, false), faceFactor(c.face); got != want {
			t.Fatalf("unlit %v: got %.2f, want %.2f", c.n, got, want)
		}
	}
}

// TestRenderMeshShadesFaces looks down at a cube from above and in front: the
// top and front faces must come out in different shades, and the top face in
// exactly the shade meshLight gives an upward normal (spec 003 F-7, FR-6).
func TestRenderMeshShadesFaces(t *testing.T) {
	cam := &camera.Camera{Pos: geom.Vec3{X: 0, Y: 3, Z: 0}, Yaw: 0, Pitch: -0.45, FOV: 1.2}
	col := geom.RGB{R: 220, G: 60, B: 200}
	b := NewBuffer(80, 40)
	b.Clear(Sky)
	RenderMesh(b, entity.Cube(2), geom.Vec3{X: 0, Y: 0, Z: 6}, col, cam, DefaultSun(), true)

	shades := map[geom.RGB]int{}
	for _, p := range b.Color {
		if p != Sky {
			shades[p]++
		}
	}
	if len(shades) < 2 {
		t.Fatalf("cube drew %d shade(s); top and front faces should differ", len(shades))
	}
	top := shade(col, meshLight(geom.Vec3{Y: 1}, DefaultSun(), true))
	if shades[top] == 0 {
		t.Fatalf("no pixel in the top-face shade %v; got %v", top, shades)
	}
	if shades[col] != 0 && top != col {
		t.Fatal("unshaded base colour leaked through")
	}
}

func TestRenderMeshDrawsSomething(t *testing.T) {
	cam := &camera.Camera{Pos: geom.Vec3{X: 0, Y: 0, Z: 0}, Yaw: 0, Pitch: 0, FOV: 1.2}
	b := NewBuffer(60, 30)
	b.Clear(Sky)
	RenderMesh(b, entity.Cube(2), geom.Vec3{X: 0, Y: 0, Z: 6}, geom.RGB{R: 10, G: 200, B: 10}, cam, DefaultSun(), true)
	if countNonSky(b) == 0 {
		t.Fatal("a cube in front of the camera should rasterize visible pixels")
	}
}
