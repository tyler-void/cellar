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

## P2b (FR-18 to FR-24, with §12)

### R-010 · The octant table (FR-19)

`scripts/gen-octants.py` builds the table from Unicode 16 names (Python 3.14, `unicodedata` 16.0.0): 230 patterns are `BLOCK OCTANT-<cells>` at U+1CD00..U+1CDE5, and 26 were unified with characters that already look the same (L2/21-235 p. 3: "seventeen were unified with visually identical half-blocks, quarter-blocks, and quadrants already encoded in the Block Elements block; two were unified with quarter-blocks already encoded in the Symbols for Legacy Computing block; six were unified with other block characters being proposed; and the empty block can be mapped to an existing space character"). VERIFIED (UCD NamesList 16.0.0, the proposal text)

Patterns 35 and 46 (left/right column, middle two rows) are U+1FBE6 / U+1FBE7 MIDDLE LEFT/RIGHT ONE QUARTER BLOCK, the only characters in Unicode 16 with those shapes; the proposal lists no table, and its count leaves it open which existing characters it meant. So the mapping was INFERRED from the names, then checked: kitty 0.51.1, in a headless Wayfire, drew all 256 table characters; sampling the centre of each of the 8 sub-rectangles of every cell of the screenshot matched the table for 256 of 256. VERIFIED (in kitty)

### R-011 · The scaler steps down only when it would help (proposed D-012)

In a real kitty at 430×90 cells of octants, `-scale 1` gave 14.7 ms per turning frame (median, write included), but auto mode with §12's rules fell to 1/2 within 2 s and then measured about 30 ms per frame for 15 s. The output is the glyph grid whatever the scale: 242, 240 and 222 KB per turning frame at 100, 75 and 50% (`BenchmarkRenderFull/ansi/turning/860x360px*`). So when the write is what is slow (D-010 counts it, rightly), a smaller scene saves nothing, and D-011's step-up prediction counts the write as fixed rest and never comes back. VERIFIED (measured), INFERRED (that kitty's back-pressure was the slow part in that run; another session's load may have added to it)

Two changes on top of D-010/D-011, for Tyler to accept as **D-012** or reject:
- Decisions use the median of the last 15 frames (0.5 s) instead of a moving average, and wait for a full window after each change. One slow frame moves nothing; a sustained slowdown still does.
- Step down only if the scene share is predicted to save at least 15% of the frame: `scene × (1 − r²) ≥ 0.15 × frame`, the mirror of D-011's prediction for stepping up.

After them, auto mode in the same kitty stayed at 100%, median 12.7 ms. Also beyond §12, to meet AC-12 strictly: steps the same way at least 1 s apart, reversals at least 5 s apart, and a step up undone within 10 s blocks steps up for 30 s. Tests drive the scaler with made-up frame times (`scale_test.go`); each of these rules has a mutation that fails a test.

### R-012 · Measuring in a real kitty

A scratch script ran headless Wayfire at 3440×1440 and kitty 0.51.1 with Tyler's config (10 pt, `cell_height -2px`: 8×16 px cells, 430×90 of them, the G5's full screen), started cellar, turned on the info line (I) and held the right arrow at 30 Hz through kitty's remote control, reading the info line back with `kitty @ get-text` every 8 frames. `-glyph auto` chose octants there (XTVERSION `kitty(0.51.1)`). The info line's ms is the whole `render()` of the previous frame, the write to kitty included (D-010), so it is the number the scaler sees. Not measured there: bytes per frame (the counting tty gives those, and the encoder writes the same bytes for the same frames) and whether kitty itself keeps up at 30 frames/s on screen, which only a look at the G5 tells (AC-9).

### R-013 · Turning costs more than the spawn view

`BenchmarkFrame` times the raycast from the spawn view. While turning, the view sweeps over terrain that costs more per ray: at 860×360 px the spawn view takes 6.0 ms on 16 workers, while a turning frame's scene share is about 2.8 times the CPU. The README gives both the raycast row and the whole turning frame.

### R-014 · FR-24 images

`docs/sharp-half.png` and `docs/sharp-octant.png` are the same 440×220 detail of the same view at 430×90 cells, from the R-012 kitty, magnified 2× with nearest neighbour. They are new pictures, not a re-recording of the still or the video, which stay as they are until after G-2.

### R-015 · Noted, not changed

kitty logs `Unsupported screen mode: 9001` and a note about modifyOtherKeys at startup: tcell's own init sequences (v2.13.10), there before this work. Harmless.
