package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/tyler-void/cellar/internal/camera"
	"github.com/tyler-void/cellar/internal/entity"
	"github.com/tyler-void/cellar/internal/geom"
	"github.com/tyler-void/cellar/internal/glyph"
	"github.com/tyler-void/cellar/internal/termtest"
	"github.com/tyler-void/cellar/internal/world"
)

// TestFitOctant is spec 003 FR-20 on single cells: a cell of one colour is
// uniform, a cell of two colours comes back exactly (pattern and colours),
// and with more colours each group becomes its average.
func TestFitOctant(t *testing.T) {
	a := geom.RGB{R: 200, G: 40, B: 10}
	c := geom.RGB{R: 10, G: 90, B: 220}
	var px [8]geom.RGB
	for k := range px {
		px[k] = a
	}
	if got := fitOctant(&px); got != (Cell{Fg: a, Bg: a}) {
		t.Fatalf("uniform cell: %+v", got)
	}
	for _, mask := range []uint8{0b00000001, 0b10010110, 0b01111110, 0b11110000} {
		for k := range px {
			if mask>>k&1 == 1 {
				px[k] = a
			} else {
				px[k] = c
			}
		}
		if got, want := fitOctant(&px), sceneCell(mask, a, c); got != want {
			t.Fatalf("two colours, pattern %08b: got %+v, want %+v", mask, got, want)
		}
	}
	// Three shades: the two near-red pixels average together.
	for k := range px {
		px[k] = c
	}
	px[0], px[1] = geom.RGB{R: 200, G: 40, B: 10}, geom.RGB{R: 204, G: 44, B: 14}
	got := fitOctant(&px)
	if got.Mask != 0b11 || got.Fg != (geom.RGB{R: 202, G: 42, B: 12}) || got.Bg != c {
		t.Fatalf("averaged group: %+v", got)
	}
}

// room builds a closed, lit room with some clutter and a camera inside it.
func room() (*world.World, *camera.Camera) {
	const n = 24
	w := world.New(n, n, n)
	for a := 0; a < n; a++ {
		for c := 0; c < n; c++ {
			w.Set(a, 0, c, world.Grass)
			w.Set(0, a, c, world.Wood)
			w.Set(a, c, n-1, world.Leaves)
			if (a*7+c*3)%11 == 0 {
				w.Set(a, 1+(a+c)%4, c, world.Stone)
			}
		}
	}
	return w, &camera.Camera{Pos: geom.Vec3{X: 12, Y: 5, Z: 6}, Yaw: 0.3, Pitch: -0.35, FOV: 1.3}
}

// TestOctantFitQuality measures the fit on a lit scene, as E-12 did: the
// share of cells whose 8 pixels all lie within 3 per channel of the colour
// the fit gives them, and the PSNR of the fitted picture. Flat block faces
// should keep both high.
func TestOctantFitQuality(t *testing.T) {
	w, cam := room()
	b := NewBuffer(160, 50)
	b.SetGlyph(Octants)
	b.Clear(Sky)
	RenderWorld(b, w, cam, DefaultSun(), true)
	b.Compose()
	close3, cells := 0, 0
	var se float64
	for cy := 0; cy < b.Rows(); cy++ {
		for cx := 0; cx < b.Cols(); cx++ {
			c := b.Cell(cx, cy)
			ok := true
			for k := 0; k < 8; k++ {
				p := b.Color[(cy*4+k/2)*b.W+cx*2+k%2]
				f := c.Bg
				if c.Mask>>k&1 == 1 {
					f = c.Fg
				}
				for _, d := range [3]int{int(p.R) - int(f.R), int(p.G) - int(f.G), int(p.B) - int(f.B)} {
					se += float64(d * d)
					if d > 3 || d < -3 {
						ok = false
					}
				}
			}
			cells++
			if ok {
				close3++
			}
		}
	}
	share := float64(close3) / float64(cells)
	psnr := 10 * math.Log10(255*255/(se/float64(cells*8*3)))
	t.Logf("cells within 3/255: %.1f%%, PSNR %.1f dB", 100*share, psnr)
	if share < 0.85 || psnr < 35 {
		t.Fatalf("fit too lossy: %.1f%% of cells within 3, PSNR %.1f dB", 100*share, psnr)
	}
}

// TestANSIOctantRoundTrip is AC-11 at the encoder: octant frames, overlay
// included, decode back to exactly the composed cells, and patterns whose
// colours are the current ones swapped are sent with no colour change.
func TestANSIOctantRoundTrip(t *testing.T) {
	w, cam := room()
	b := NewBuffer(60, 20)
	b.SetGlyph(Octants)
	var out bytes.Buffer
	p := newANSIPresenter(&out, 0)
	scr := termtest.New(60, 20)
	for f := 0; f < 12; f++ {
		cam.Yaw += 0.17
		b.Clear(Sky)
		RenderWorld(b, w, cam, DefaultSun(), f%3 != 0)
		RenderHUD(b, HUDState{Selected: world.Stone, Targeted: f%2 == 0, ShowHelp: f < 6, ShowInfo: true, Scale: 1})
		present(t, p, &out, scr, b)
		screenMatches(t, scr, b, 0, "octant frame")
	}

	// Pattern then its inverse with swapped colours: the second cell needs
	// no SGR at all.
	x := geom.RGB{R: 1, G: 2, B: 3}
	y := geom.RGB{R: 250, G: 240, B: 230}
	one := NewBuffer(2, 1)
	one.SetGlyph(Octants)
	pat := []bool{true, false, false, true, true, true, false, false} // octants 1,4,5,6
	for k, on := range pat {
		for cell := 0; cell < 2; cell++ {
			col := x
			if on != (cell == 1) {
				col = y
			}
			one.Color[(k/2)*one.W+cell*2+k%2] = col
		}
	}
	out.Reset()
	p2 := newANSIPresenter(&out, 0)
	p2.Present(one)
	s := out.String()
	if n := bytes.Count([]byte(s), []byte("38;2;")); n != 1 {
		t.Fatalf("want one SGR for two cells that are each other's inverse, got %d in %q", n, s)
	}
	scr2 := termtest.New(2, 1)
	if err := scr2.Feed(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	screenMatches(t, scr2, one, 0, "inverse pair")
	if !bytes.ContainsRune([]byte(s), glyph.Octant[0b00111001]) {
		t.Fatalf("expected octant 1456 (%U) in %q", glyph.Octant[0b00111001], s)
	}
}

// TestPixelAspectKeepsCubesSquare is spec 003 FR-21: a cube seen head-on
// must come out as wide as it is tall on screen, whatever the shape of a
// pixel. The face's width in pixels times the pixel's aspect must equal its
// height in pixels.
func TestPixelAspectKeepsCubesSquare(t *testing.T) {
	cam := &camera.Camera{Pos: geom.Vec3{}, FOV: 1.2}
	for _, c := range []struct {
		cols, rows int
		g          Glyph
		aspect     float64 // pixel width / height
	}{
		{120, 40, Half, 1},        // 8×16 cells
		{120, 40, Octants, 1},     // 8×16 cells
		{120, 40, Half, 0.9 / 1},  // 9×20 cells: (9/1)/(20/2)
		{120, 40, Octants, 1.125}, // 9×16 cells: (9/2)/(16/4)
		{160, 30, Octants, 0.8},
	} {
		b := NewBuffer(c.cols, c.rows)
		b.SetGlyph(c.g)
		b.PixelAspect = c.aspect
		b.Clear(Sky)
		RenderMesh(b, entity.Cube(1), geom.Vec3{Z: 4}, geom.RGB{R: 255}, cam, DefaultSun(), false)
		minX, maxX, minY, maxY := b.W, -1, b.H, -1
		for y := 0; y < b.H; y++ {
			for x := 0; x < b.W; x++ {
				if b.Color[y*b.W+x] != Sky {
					minX, maxX = min(minX, x), max(maxX, x)
					minY, maxY = min(minY, y), max(maxY, y)
				}
			}
		}
		wPx, hPx := float64(maxX-minX+1), float64(maxY-minY+1)
		ratio := wPx * c.aspect / hPx
		if math.Abs(ratio-1) > 0.08 {
			t.Errorf("%v %dx%d pixel aspect %.3f: cube face %vx%v px, on screen %.3f wide per tall",
				c.g, c.cols, c.rows, c.aspect, wPx, hPx, ratio)
		}
	}
}

// TestUpscale is FR-22's nearest-neighbour step: a half-size scene covers
// the full grid, each source pixel as a 2×2 block.
func TestUpscale(t *testing.T) {
	src := NewSceneBuffer(4, 2)
	for i := range src.Color {
		src.Color[i] = geom.RGB{R: uint8(i)}
	}
	dst := NewBuffer(8, 2) // half-blocks: 8×4 px
	dst.Upscale(src)
	for y := 0; y < dst.H; y++ {
		for x := 0; x < dst.W; x++ {
			if want := src.Color[(y/2)*src.W+x/2]; dst.Color[y*dst.W+x] != want {
				t.Fatalf("(%d,%d) = %v, want %v", x, y, dst.Color[y*dst.W+x], want)
			}
		}
	}
	p := NewPool(4)
	defer p.Close()
	par := NewBuffer(8, 2)
	p.Upscale(par, src)
	if !sameFrame(dst, par) {
		t.Fatal("pool upscale differs from serial")
	}
}
