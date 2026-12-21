package render

import (
	"bytes"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// recTty is a tcell.Tty that records what reaches it.
type recTty struct{ got bytes.Buffer }

func (t *recTty) Start() error                          { return nil }
func (t *recTty) Stop() error                           { return nil }
func (t *recTty) Drain() error                          { return nil }
func (t *recTty) Close() error                          { return nil }
func (t *recTty) NotifyResize(func())                   {}
func (t *recTty) WindowSize() (tcell.WindowSize, error) { return tcell.WindowSize{}, nil }
func (t *recTty) Read([]byte) (int, error)              { select {} }
func (t *recTty) Write(p []byte) (int, error)           { return t.got.Write(p) }

// TestGuardedTtyMute: while muted, tcell's writes (Write) are dropped but
// still report success, and the presenter's (WriteFrame) get through. The
// ANSI presenter mutes on creation and unmutes on Close (spec 003 FR-9).
func TestGuardedTtyMute(t *testing.T) {
	rec := &recTty{}
	g := NewGuardedTty(rec)

	if n, err := g.Write([]byte("a")); n != 1 || err != nil || rec.got.String() != "a" {
		t.Fatalf("unmuted Write: n=%d err=%v tty has %q", n, err, rec.got.String())
	}
	p := newANSIPresenter(g, 0)
	if n, err := g.Write([]byte("tcell")); n != 5 || err != nil {
		t.Fatalf("muted Write should report success, got n=%d err=%v", n, err)
	}
	if rec.got.String() != "a" {
		t.Fatalf("muted Write reached the tty: %q", rec.got.String())
	}
	if _, err := g.WriteFrame([]byte("F")); err != nil || rec.got.String() != "aF" {
		t.Fatalf("WriteFrame while muted: err=%v tty has %q", err, rec.got.String())
	}
	p.Close()
	g.Write([]byte("z"))
	if rec.got.String() != "aFz" {
		t.Fatalf("Close should unmute: tty has %q", rec.got.String())
	}
}
