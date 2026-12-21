// Command poster writes the browser page's poster: the game's first view,
// landed, with no HUD, at 120x40 half-block cells (120x80 px, 3:2), scaled up
// by nearest neighbour so the pixels stay sharp. make web runs it.
//
//	go run ./scripts/poster -o web/dist/poster.png
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"

	"github.com/tyler-void/cellar/internal/game"
)

func main() {
	out := flag.String("o", "poster.png", "output PNG")
	scale := flag.Int("scale", 8, "screen pixels per game pixel")
	flag.Parse()

	b := game.Poster(120, 40, game.Options{StartYaw: game.FirstViewYaw})
	s := *scale
	img := image.NewRGBA(image.Rect(0, 0, b.W*s, b.H*s))
	for y := 0; y < b.H*s; y++ {
		for x := 0; x < b.W*s; x++ {
			c := b.Color[(y/s)*b.W+x/s]
			img.Set(x, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
