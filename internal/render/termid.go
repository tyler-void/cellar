package render

import (
	"bytes"
	"strconv"
	"strings"
)

// TermQuery asks the terminal who it is (spec 003 D-009): XTVERSION
// (CSI > q), answered by DCS > | name ST on terminals that know it, then
// primary device attributes (CSI c), which every terminal answers. The DA1
// reply comes last, so once it is in, there is nothing more to wait for.
const TermQuery = "\x1b[>q\x1b[c"

// minKittyOctants is the first kitty that draws octants itself (0.40.0).
var minKittyOctants = [3]int{0, 40, 0}

// ParseTermReply reads what the terminal sent back to TermQuery. done is
// true once the DA1 reply is complete; name is the XTVERSION text, if any
// came ("kitty(0.40.1)", "tmux 3.4"). glyph is Octants only for kitty 0.40.0
// or newer; any other answer, tmux inside kitty included, and no answer at
// all, gets half-blocks.
func ParseTermReply(b []byte) (glyph Glyph, name string, done bool) {
	if i := bytes.Index(b, []byte("\x1bP>|")); i >= 0 {
		rest := b[i+4:]
		if j := bytes.Index(rest, []byte("\x1b\\")); j >= 0 {
			name = string(rest[:j])
		}
	}
	if i := bytes.Index(b, []byte("\x1b[?")); i >= 0 {
		for _, c := range b[i+3:] {
			if c == 'c' {
				done = true
				break
			}
			if !(c >= '0' && c <= '9' || c == ';') {
				break
			}
		}
	}
	return glyphFor(name), name, done
}

func glyphFor(name string) Glyph {
	v, ok := strings.CutPrefix(name, "kitty(")
	if !ok {
		return Half
	}
	v, ok = strings.CutSuffix(v, ")")
	if !ok {
		return Half
	}
	parts := strings.Split(v, ".")
	var got [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return Half
		}
		got[i] = n
	}
	for i := 0; i < 3; i++ {
		if got[i] != minKittyOctants[i] {
			if got[i] > minKittyOctants[i] {
				return Octants
			}
			return Half
		}
	}
	return Octants
}
