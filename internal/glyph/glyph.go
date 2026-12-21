// Package glyph maps the 256 octant patterns (2×4 sub-cells of a terminal
// cell) to the Unicode characters that draw them, and back. Half-blocks are
// the octant patterns 1234 (▀) and 5678 (▄), so half-block mode uses the same
// table. It imports nothing, so both render and the test decoder can use it.
//
//go:generate sh -c "python3 -I ../../scripts/gen-octants.py > octants.go && gofmt -w octants.go"
package glyph

// Masks of a few patterns used by name elsewhere.
const (
	Empty     uint8 = 0x00
	Full      uint8 = 0xFF
	UpperHalf uint8 = 0x0F // cells 1-4
	LowerHalf uint8 = 0xF0 // cells 5-8
)

var masks = func() map[rune]uint8 {
	m := make(map[rune]uint8, 256)
	for p, r := range Octant {
		m[r] = uint8(p)
	}
	return m
}()

// Mask returns the pattern character r draws, if r is one of the 256 octant
// characters (space and the full block included).
func Mask(r rune) (uint8, bool) {
	p, ok := masks[r]
	return p, ok
}
