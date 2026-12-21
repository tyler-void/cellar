# cellar spec 003: research and implementation notes

Written by Claude Code while implementing. Decisions that are Tyler's go in `spec.md` as D-xxx; these notes (R-xxx) record how the spec was carried out where it left room, and what the code showed along the way. Evidence tags as in the spec.

## P2a (FR-8 to FR-14)

### R-001 · Two writers: a guarded tty, not only LockRegion (FR-9)

FR-9 says: lock the whole screen with `LockRegion` and never call `Show`, so tcell and the ANSI encoder cannot interleave. Reading tcell v2.13.10 showed that this alone does not hold:

- `tScreen.mainLoop` handles a window resize (SIGWINCH) on tcell's own goroutine: `resize()`, `cells.Invalidate()`, then `draw()`, which writes the whole screen to the tty. It never waits for `Show`. VERIFIED (`tscreen.go`, `mainLoop`)
- `resize()` calls `CellBuffer.Resize`, which builds new cells with `lock == false`, so the locks are gone at exactly that moment. VERIFIED (`cell.go`, `Resize`)
- `draw()` writes its whole buffer with one `WriteTo(t.tty)`. VERIFIED

So `main` now opens the tty itself (`tcell.NewDevTty`), wraps it in `render.GuardedTty` and builds the screen with `NewTerminfoScreenFromTty`. Every write takes one mutex; while the ANSI presenter owns the screen, tcell's writes are dropped (muted), and the presenter writes with `WriteFrame`, which never is. `main` unmutes before `Fini` so tcell can restore the terminal. In ansi mode the game never calls `Show` or `Sync`, so the only tcell writes that get dropped are its resize redraws, which the presenter's full redraw replaces on the next frame. INFERRED (from the source above; a pty run with a SIGWINCH resize exited cleanly and left the alternate screen, see R-008)

If the tty cannot be opened that way, `main` falls back to `tcell.NewScreen()` and the tcell presenter. `NewDevTty` does not exist for js/wasm (VERIFIED, `tty_unix.go` build tags), so P3 needs its own screen constructor.

### R-002 · HUD colours stay the terminal's theme (FR-8)

The first version of the overlay gave the HUD fixed RGB on black. Tyler's kitty runs Catppuccin Mocha (`~/.config/kitty/kitty.conf`: background `#1E1E2E`, color11 `#F9E2AF`, color8 `#585B70`, color15 `#A6ADC8`); kitty's own defaults are background `#000000`, color11 `#fffd00` (VERIFIED, `kitty/options/definition.py`, kitty 0.51.1). The HUD drew in palette colours 11, 8 and 15 on the default background, so it took on the theme, and `scripts/demo-take.sh` says the HUD inherits the user's colours. Fixed RGB would have changed what AC-8 checks by eye.

So `render.Cell` carries `FgPal` (palette index + 1) and `BgDefault` for overlay cells. The encoder sends `38;5;N` and `49`, the tcell presenter `PaletteColor(N)` and `ColorDefault`. Scene cells are always RGB.

### R-003 · Encoder details beyond FR-10

FR-10 lists: skip unchanged cells, send only the changed half of the SGR, a space when both pixels match, swap `▀`/`▄` when that saves a colour change, synchronized output, one buffer, one `Write`. The encoder also:

- draws a uniform cell as `█` when the current foreground already has its colour (a space needs the background);
- moves forward on the same row with `CSI n C` (3 to 5 bytes) instead of a full `CSI row;col H`;
- treats the cursor as unknown after it writes the last column (tcell turns auto-margin off, so terminals differ there). No test can see this guard: the next cell is always on a new row and gets an absolute move anyway (an equivalent mutant);
- sizes its buffer on resize from a per-cell bound (64 bytes: a 14-byte move, a 5-byte bold change, a 36-byte two-colour SGR, a 4-byte rune) plus 32 per frame, so a frame never grows it;
- resets SGR (`CSI 0 m`) at the start of a full redraw, when the terminal's state is unknown.

### R-004 · Worker pool (FR-13)

`RenderWorld` became per-frame constants (`worldPass`) plus `rows(y0, y1)`; the serial path and the pool call the same function, so frames are bit-identical (a hash of 20 lit and unlit frames was the same before and after the refactor). The pool starts `GOMAXPROCS - 1` goroutines once; per frame the caller sends one empty struct per helper on a buffered channel, everyone (caller included) claims 4-row bands from an atomic counter, and a `WaitGroup` ends the frame. Small bands spread cheap sky rows and expensive ground rows evenly. Nothing allocates.

A first version of `TestPoolMatchesSerial` used an open scene whose top rows were sky: a pool that skipped a band there still passed. It now renders a closed room where every row has hits and checks that first.

### R-005 · Flags not in the spec

`-present auto|ansi|tcell` picks the presenter. Auto uses ansi only on a tty whose terminal tcell reports as true colour (`Colors() >= 1<<24`): the encoder always sends 24-bit SGR, and on a 256-colour terminal tcell maps colours down (Tyler's review of cca7caa; `TestAuto256Colour`). It is there so the two can be compared by eye for AC-8, and as a way out if a terminal misbehaves. `-tol N` is FR-10's.

### R-006 · The allocation gate and string building

The HUD used to build its status line with `+` and `strconv.Itoa` every frame. `TestFrameAllocs` fails on that pattern (1 allocation per frame, checked by putting it back). It does not fail on every string operation: `strconv.Itoa` of 0 to 99 returns a static string, and a short concatenation passed to a function that does not keep it fits a 32-byte stack buffer. The HUD now writes digits one by one, which allocates nothing at any value.

### R-007 · tcell presenter idle cost

With the tcell presenter an idle frame allocates once and writes 28 bytes: `Show` always sends the synchronized-output brackets and hides the cursor. AC-4's "idle: 0 bytes" is met by the ANSI presenter only. VERIFIED (`BenchmarkRenderFull/tcell/idle`)

### R-008 · Checks in a real pty

The built binary was run in a Python pty at 120×40 with `TERM=xterm-kitty`, resized to 100×30 with SIGWINCH, turned with arrow keys, left idle for a second and quit with Esc, in both presenter modes. Both exited 0, entered and left the alternate screen, and printed no panic. The ANSI mode wrote 0 bytes in the idle second (tcell mode: 840), redrew fully after the resize, and sent the HUD as `38;5;11`, `38;5;15` and `49`. This is not AC-8: nobody looked at the picture in a real terminal.

### R-009 · Review of cca7caa (Tyler)

- Auto mode picked the encoder on any tty, so a 256-colour terminal got 24-bit SGR. Fixed as in R-005.
- A panic on a pool helper ended the process without main's deferred `Fini` (3 of 4 pty runs stayed in the alternate screen). Helpers now recover, keep the first value and its stack, and `Pool.RenderWorld` panics with `*WorkerPanic` on the calling goroutine after the frame's `WaitGroup`, so `Fini` runs. `TestPoolPanicReachesCaller` makes helpers panic through a test-only band hook; it crashes the test binary if the recover is removed. `TestFrameAllocs` still reads 0.
- Two mutations survived the tests: `GuardedTty.Write` not dropping while muted, and `begin()` keeping the known colours on a full redraw. `TestGuardedTtyMute` and `TestANSIInvalidateResendsColours` now fail for each. The second needed frames that start in the state the last one ended in; a frame whose first cell needs new colours anyway hides the bug.
