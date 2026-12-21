package render

import "testing"

// TestParseTermReply covers D-009: kitty 0.40.0 or newer gets octants; older
// kitty, tmux (even inside kitty, E-15), other terminals and no XTVERSION
// answer get half-blocks; done waits for the DA1 reply.
func TestParseTermReply(t *testing.T) {
	for _, c := range []struct {
		reply string
		glyph Glyph
		name  string
		done  bool
	}{
		{"\x1bP>|kitty(0.51.1)\x1b\\\x1b[?62;c", Octants, "kitty(0.51.1)", true},
		{"\x1bP>|kitty(0.40.0)\x1b\\\x1b[?62;c", Octants, "kitty(0.40.0)", true},
		{"\x1bP>|kitty(1.2.3)\x1b\\\x1b[?62;c", Octants, "kitty(1.2.3)", true},
		{"\x1bP>|kitty(0.39.1)\x1b\\\x1b[?62;c", Half, "kitty(0.39.1)", true},
		{"\x1bP>|kitty(0.32.2)\x1b\\\x1b[?62;c", Half, "kitty(0.32.2)", true},
		{"\x1bP>|tmux 3.4\x1b\\\x1b[?1;2;4c", Half, "tmux 3.4", true},
		{"\x1bP>|WezTerm 20240203\x1b\\\x1b[?65;4;6;18;22c", Half, "WezTerm 20240203", true},
		{"\x1b[?62;22c", Half, "", true}, // no XTVERSION: only DA1
		{"\x1bP>|kitty(0.51.1)\x1b\\", Octants, "kitty(0.51.1)", false},
		{"\x1bP>|kitty(0.51.1)\x1b\\\x1b[?62;", Octants, "kitty(0.51.1)", false},
		{"", Half, "", false},
		{"\x1bP>|kitty(zero)\x1b\\\x1b[?62c", Half, "kitty(zero)", true},
	} {
		g, name, done := ParseTermReply([]byte(c.reply))
		if g != c.glyph || name != c.name || done != c.done {
			t.Errorf("%q: got %v %q %v, want %v %q %v", c.reply, g, name, done, c.glyph, c.name, c.done)
		}
	}
}
