package glyph

import (
	"strings"
	"testing"
)

// cellsOf reads the pattern a character's Unicode name describes, without the
// generator's table: BLOCK OCTANT-<cells>, or a block element described by
// which rows (quarters of the height) and columns (halves of the width) it
// fills. It is an independent reading of the names, so a wrong entry in the
// table shows up as a mismatch.
func cellsOf(t *testing.T, name string) uint8 {
	t.Helper()
	mask := func(rows [4]bool, cols [2]bool) uint8 {
		var m uint8
		for r := 0; r < 4; r++ {
			for c := 0; c < 2; c++ {
				if rows[r] && cols[c] {
					m |= 1 << (r*2 + c)
				}
			}
		}
		return m
	}
	all := [4]bool{true, true, true, true}
	both := [2]bool{true, true}
	if rest, ok := strings.CutPrefix(name, "BLOCK OCTANT-"); ok {
		var m uint8
		for _, d := range rest {
			m |= 1 << (d - '1')
		}
		return m
	}
	if rest, ok := strings.CutPrefix(name, "QUADRANT "); ok {
		var m uint8
		for _, q := range strings.Split(rest, " AND ") {
			var rows [4]bool
			var cols [2]bool
			v, h, _ := strings.Cut(q, " ")
			if v == "UPPER" {
				rows = [4]bool{true, true, false, false}
			} else {
				rows = [4]bool{false, false, true, true}
			}
			cols[map[string]int{"LEFT": 0, "RIGHT": 1}[h]] = true
			m |= mask(rows, cols)
		}
		return m
	}
	rowsOf := map[string][4]bool{
		"UPPER HALF":               {true, true, false, false},
		"LOWER HALF":               {false, false, true, true},
		"UPPER ONE QUARTER":        {true, false, false, false},
		"LOWER ONE QUARTER":        {false, false, false, true},
		"UPPER THREE QUARTERS":     {true, true, true, false},
		"LOWER THREE QUARTERS":     {false, true, true, true},
		"MIDDLE LEFT ONE QUARTER":  {false, true, true, false},
		"MIDDLE RIGHT ONE QUARTER": {false, true, true, false},
	}
	switch name {
	case "SPACE":
		return 0
	case "FULL BLOCK":
		return mask(all, both)
	case "LEFT HALF BLOCK":
		return mask(all, [2]bool{true, false})
	case "RIGHT HALF BLOCK":
		return mask(all, [2]bool{false, true})
	case "MIDDLE LEFT ONE QUARTER BLOCK":
		return mask(rowsOf["MIDDLE LEFT ONE QUARTER"], [2]bool{true, false})
	case "MIDDLE RIGHT ONE QUARTER BLOCK":
		return mask(rowsOf["MIDDLE RIGHT ONE QUARTER"], [2]bool{false, true})
	}
	body, ok := strings.CutSuffix(name, " BLOCK")
	if !ok {
		t.Fatalf("cannot read %q", name)
	}
	cols := both
	if rest, ok := strings.CutPrefix(body, "LEFT HALF "); ok {
		cols, body = [2]bool{true, false}, rest
	} else if rest, ok := strings.CutPrefix(body, "RIGHT HALF "); ok {
		cols, body = [2]bool{false, true}, rest
	}
	rows, ok := rowsOf[body]
	if !ok {
		t.Fatalf("cannot read %q", name)
	}
	return mask(rows, cols)
}

// TestOctantTable is spec 003 FR-19: all 256 patterns have a character, no
// two share one, each character's Unicode name describes exactly its
// pattern, and Mask inverts the table.
func TestOctantTable(t *testing.T) {
	seen := map[rune]int{}
	for p := 0; p < 256; p++ {
		r := Octant[p]
		if q, dup := seen[r]; dup {
			t.Fatalf("patterns %d and %d share %U", q, p, r)
		}
		seen[r] = p
		if got := cellsOf(t, octantNames[p]); int(got) != p {
			t.Errorf("pattern %08b is %U %s, whose name means %08b", p, r, octantNames[p], got)
		}
		if m, ok := Mask(r); !ok || int(m) != p {
			t.Errorf("Mask(%U) = %d, %v; want %d", r, m, ok, p)
		}
	}
	for _, c := range []struct {
		p uint8
		r rune
	}{{UpperHalf, '▀'}, {LowerHalf, '▄'}, {Full, '█'}, {Empty, ' '}} {
		if Octant[c.p] != c.r {
			t.Errorf("pattern %08b is %q, want %q", c.p, Octant[c.p], c.r)
		}
	}
	if _, ok := Mask('x'); ok {
		t.Error("Mask('x') should not be a block character")
	}
}
