package render

import (
	"math"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/world"
)

// ViewDist is the maximum distance the world raycaster looks before giving up
// on a pixel (it stays sky).
const ViewDist = 48.0

// worldPass holds the per-frame constants of the world raycast (Pass A), so
// any band of rows can be rendered on its own. RenderWorld renders every row
// in one call; Pool hands bands to several goroutines. Both run rows, so the
// pixels come out bit for bit the same.
type worldPass struct {
	b              *Buffer
	w              *world.World
	pos            geom.Vec3
	fwd, right, up geom.Vec3
	aspect, tanF   float64
	invW, invH     float64
	sun            Sun
	lit            bool
}

func newWorldPass(b *Buffer, w *world.World, cam *camera.Camera, sun Sun, lit bool) worldPass {
	return worldPass{
		b:      b,
		w:      w,
		pos:    cam.Pos,
		fwd:    cam.Direction(),
		right:  cam.Right(),
		up:     cam.Up(),
		aspect: float64(b.W) / float64(b.H),
		tanF:   math.Tan(cam.FOV / 2),
		invW:   1.0 / float64(b.W),
		invH:   1.0 / float64(b.H),
		sun:    sun,
		lit:    lit,
	}
}

// rows casts one ray per pixel for pixel rows y0 (inclusive) to y1
// (exclusive). It writes only those rows of the buffer and only reads the
// world, so bands on different goroutines never touch the same memory. The
// inner loop does value maths and a DDA walk, so it allocates nothing. When
// lit is true each hit is shaded by the sun (directional + hard shadow +
// ambient occlusion); otherwise the flat per-face fallback shading is used.
func (p *worldPass) rows(y0, y1 int) {
	b := p.b
	for y := y0; y < y1; y++ {
		ndcY := 1 - 2*(float64(y)+0.5)*p.invH
		oy := p.up.Scale(ndcY * p.tanF)
		for x := 0; x < b.W; x++ {
			ndcX := 2*(float64(x)+0.5)*p.invW - 1
			dir := p.fwd.Add(p.right.Scale(ndcX * p.tanF * p.aspect)).Add(oy).Normalize()

			hit := p.w.Cast(p.pos, dir, ViewDist)
			if !hit.OK {
				continue
			}
			// Perpendicular (camera-Z) depth: project the Euclidean hit
			// distance onto the forward axis. This is the shared depth metric
			// the rasterizer also writes, and it removes fisheye distortion.
			z := hit.Dist * dir.Dot(p.fwd)
			var f float64
			if p.lit {
				hp := p.pos.Add(dir.Scale(hit.Dist))
				f = lightAt(p.w, hit, hp, p.sun)
			} else {
				f = faceFactor(hit.Face) * distFactor(hit.Dist, ViewDist)
			}
			b.TestSet(x, y, float32(z), shade(BlockColor(hit.Block), f))
		}
	}
}

// RenderWorld casts one ray per pixel into the voxel world (Pass A) on the
// calling goroutine. Pool.RenderWorld does the same work split across cores.
func RenderWorld(b *Buffer, w *world.World, cam *camera.Camera, sun Sun, lit bool) {
	p := newWorldPass(b, w, cam, sun, lit)
	p.rows(0, b.H)
}
