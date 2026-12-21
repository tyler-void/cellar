# cellar: spec 003 (true numbers, a real output path, a browser build)

Status: DONE (2026-12-21, §15) · created 2026-12-21 · written against `875951a`, start from `9612a22` (§10) · **amended 2026-12-21 (§9: resolution, §10: new base, §11: gate G-1, §12: before P2b, §13: P2b review, §14: P3 review, §15: done)**
Roles: Tyler decides and approves gated actions · Claude Code CLI implements · Project Claude sessions research and audit
In the repo this is `specs/003-output-path-and-web/`. Append-only: changes land as new decisions (D-xxx), never as silent edits.

Evidence tags: **VERIFIED** (measured or read on 2026-12-21, see §8), **INFERRED**, **GUESS**.
Timings marked *sandbox* come from a 2-core Xeon 2.3 GHz. Re-measure on Tyler's machine before any number goes into the README.

## 1. Goal

A stranger opens the repo, sees "Go", watches it run, plays it in a browser, and every number they read is one CI can reproduce.

## 2. What is wrong today

| # | Finding | Evidence |
|---|---|---|
| F-1 | GitHub shows Shell 44.1%, Go 41.8%, PowerShell 14% | E-1 |
| F-2 | "Zero-allocation render loop, benchmarks enforce it" holds for `RenderWorld` only. The whole frame allocates 857 times idle and ~19,200 times while turning. Nothing fails in CI | E-2 |
| F-3 | "120×40 terminal (240×80 pixels)" is wrong. 120×40 cells is 120×80 px. The 1.9 ms scene is a flat wall; the generated world costs about 1.5× more | E-3 |
| F-4 | The HUD fix (`6430cf0`) is correct but made idle frames worse: 0 → 0.3 KB written per frame, 164 → 857 allocations. "An idle view touches the terminal not at all" is no longer true | E-4 |
| F-5 | `scripts/__pycache__/demo-drive.cpython-314.pyc` is committed (it holds only a relative path, no leak) | E-5 |
| F-6 | "Hand-written" and "from scratch" sit next to `claude` in the public contributor list | E-1 |
| F-7 | The held block and the entity are one flat colour, so they read as a grey blob in the README still | read in `raster.go` |

## 3. Requirements

### P1. Truth and hygiene
- **FR-1** Correct README, `CLAUDE.md` and the comment in `raycaster_test.go`: pixel size, scene, what allocates and what does not, idle behaviour. Until FR-8 and FR-11 land, the alloc badge says "raycaster", not "render loop".
- **FR-2** Replace "hand-written", "hand-rolled" and "written from scratch" with "no engine, no graphics library", plus one line: built spec-first with Claude Code; design, measurements and review by Tyler. *Rationale:* readers can see the co-author; saying it first is stronger than being caught.
- **FR-3** Add `.gitattributes` marking `.specify/**` and `.claude/**` as `linguist-vendored`.
- **FR-4** Remove `scripts/__pycache__/` from git, ignore `__pycache__/`, and fix the `.gitignore` comment that still names `docs/demo.gif`.
- **FR-5** `.specify/memory/constitution.md` is still the blank template. Fill it from the invariants already in `CLAUDE.md`, or delete it.
- **FR-6** Shade `RenderMesh` triangles by their normal with the same sun as the world. No per-pixel shadow ray for meshes.
- **FR-7** (gated, Tyler) About text, topics, website link. These change public metadata, so Claude Code proposes the text and Tyler applies it.

### P2. Output path
- **FR-8 Overlay composition.** The HUD writes rune + colours into an overlay layer in `Buffer`; `Present` resolves each cell once and compares the *final* cell with the previous one. This replaces `Touch`. *Rationale:* today a HUD cell is set to `▀` and then to text every frame; tcell marks a cell dirty whenever its content changes, so it is redrawn forever (F-4).
- **FR-9 Presenter interface** with two implementations: `ansi` (default when `Screen.Tty()` returns a Tty) and `tcell` (fallback, and the browser). tcell keeps input, resize and terminal restore. For `ansi`, lock the whole screen with `LockRegion` and never call `Show`, so the two writers cannot interleave.
- **FR-10 ANSI encoder.** One preallocated byte buffer per frame, one `Write`. Skip unchanged cells, emit only the half of the SGR that changed, use a space when both pixels match, swap `▀`/`▄` when that saves a colour change. Wrap the frame in synchronized output (`CSI ? 2026 h/l`).
  - Optional `-tol N` (default 0 = lossless): skip a cell when every channel is within N of what is **on screen** (not of the last frame, or errors drift).
- **FR-11 Allocation gate.** A test using `testing.AllocsPerRun` over the full `render()` with the `ansi` presenter: 0 allocations idle and 0 while turning. It fails CI.
- **FR-12 Correctness gate.** A small ANSI decoder in the tests replays the encoder's bytes into a cell grid and compares it with the framebuffer after 200 frames of turning, editing, HUD toggles and a resize. *Rationale:* the prototype only counted bytes; nobody has checked that they draw the right picture.
- **FR-13 Parallel rows.** A persistent worker pool splits `RenderWorld` by rows. Output must be byte-identical to the serial version. *Rationale:* the README video runs at 240×134 px, where one thread already spends ~10 ms (sandbox) and spec 004 needs that budget.
- **FR-14 Benchmarks** run on the generated world, with the pixel size in the name (`Frame/120x80px`, `Frame/240x134px`), and report bytes per frame for turning.

### P3. Browser build
- **FR-15** `make web` builds `GOOS=js GOARCH=wasm` into `web/dist/` with tcell's web files and `wasm_exec.js`. No renderer change: it is the same tcell program in a browser terminal.
- **FR-16** In the browser: fixed 120×40, `Esc` releases focus instead of quitting, nothing loads until the visitor clicks, and touch-only devices get the video.
- **FR-17** cellar publishes the static bundle; the portfolio repo embeds it in an iframe. Changes to the portfolio repo go in their own PR there.

## 4. Out of scope
- Water, day/night, save/load, global illumination. *Rationale:* cost without a CV story.
- SSH demo. *Rationale:* Go's `x/crypto/ssh` supports no compression (E-8), so it costs roughly 0.8–1.1 MB/s per viewer at 120×40.
- tcell v3 and key-release input. *Rationale:* needs Go 1.26, and v3 drops `SimulationScreen`, which the tests use. FR-9 shrinks that surface first; decide after.
- Rewriting history for the two wrong `Claude-Session` links. *Rationale:* a force-push to public `main` to fix a link only the owner can open.

## 5. Acceptance criteria
- **AC-1** The repo page lists Go first.
- **AC-2** Every number in the README has a command next to it that reproduces it.
- **AC-3** FR-11 and FR-12 pass in CI. Removing the overlay handling makes the HUD test fail (mutation check).
- **AC-4** Idle: 0 bytes per frame. Turning at 120×40: at least 1.5× fewer bytes than the tcell presenter, lossless.
- **AC-5** Serial and parallel frames are byte-identical over a 200-frame path.
- **AC-6** `make web` output loads in Chrome and Firefox and holds ≥ 25 frames/s at 120×40 while turning.
- **AC-7** Identity scan over every blob in history: no legal name, personal email or home path.
- **AC-8** kitty, one other truecolor terminal, and tmux show no tearing, stale text or wrong colours (Tyler, by eye).

## 6. Order and gates
P1 → **G-1** (Tyler reads the README) → P2 → **G-2** (AC-8) → re-record still and video with FR-6 in → P3 → **G-3** (Tyler plays it on the portfolio preview).

## 7. Decisions
- **D-001 · 2026-12-21** Browser build is in scope (Tyler: "chơi luôn"). It does not break "terminal-only": no new renderer, no GPU.
- **D-002 · 2026-12-21** Keep tcell for input and lifecycle, replace only its output. *Why:* that is where the allocations are.
- **D-003 · 2026-12-21** `Touch` stays until FR-8 replaces it. *Why:* it fixes a visible bug; its cost is small and now known.

## 8. Evidence (2026-12-21)
- **E-1** Repo page, signed out, at `875951a`: languages, contributors `tyler-void` and `claude`, CI green, `cellar.mp4` player present. VERIFIED
- **E-2** `AllocsPerRun` over `render()` on a real tcell screen with a counting Tty, 120×40: 857 idle, 19,183 turning; `RenderWorld` alone 0; `Present` alone 2,115. VERIFIED
- **E-3** `NewBuffer(120, 40)` gives W=120, H=80. Sandbox: wall 2.0 ms, generated world 3.0 ms at 120×80 px, 10.1 ms at 240×134 px. VERIFIED
- **E-4** Same harness at `c6e6763` and `875951a`: idle 0.0 → 0.3 KB/frame, 164 → 857 allocations. tcell `cell.go` `Put` sets a cell dirty when its string changes. VERIFIED (numbers and code), INFERRED (that this is the whole cause)
- **E-5** `git show --stat 9c45627`; strings of the `.pyc`. VERIFIED
- **E-6** Prototype encoder, turning at 120×40: tcell 59.0 KB/frame, encoder 37.2 (lossless), 31.3 (tol 3), 27.2 (tol 6); 0 allocations. Bytes counted, picture **not** checked. VERIFIED as counted
- **E-7** The unmodified code at `c6e6763` built for WASM and ran in headless Chrome at 120×40 with ~29 screen updates/s while turning; 872 KB gzipped. VERIFIED
- **E-8** `golang.org/x/crypto@v0.62.0/ssh/common.go`: `supportedCompressions = {"none"}`. VERIFIED
- **E-9** tcell v2.13.10 has `Tty()` and `LockRegion`, and itself emits mode 2026. VERIFIED
- **E-10** HUD fix: with `Touch` removed, `TestHUDClearsWhenHelpHidden` fails; with it, passes. 50 tests, 7 packages, shellcheck 0.12.0 clean. VERIFIED

## 9. Amendment 1 (2026-12-21): resolution that follows the window

Tyler plays on a 34" Odyssey G5 (3440×1440) and wants more pixels and a resolution that adapts. The game already follows the window (`EventResize` → `Buffer.Resize`). What is fixed is the number of pixels per cell (1×2) and the lack of any reaction when a frame gets slow.

### Decisions
- **D-004 · 2026-12-21** Octants become the default where the terminal draws them, half-blocks stay as fallback. *Why:* 4× the pixels and it is still text. Tyler can change this at G-2.
- **D-005 · 2026-12-21** No bitmap mode (kitty graphics protocol). *Why:* it stops being characters, which is the point of the project, and 1720×720 px costs ~455 ms per frame on one sandbox thread.
- **D-006 · 2026-12-21** FR-13 (parallel rows) moves to the front of P2. *Why:* on the G5, even half-blocks take ~33 ms on one sandbox thread.

### Requirements
- **FR-18 Glyph modes.** `-glyph auto|half|octant` and a key to switch live. Half = 1×2 pixels per cell, octant = 2×4 (Unicode 16). `auto` picks octant for kitty ≥ 0.40.0 and half elsewhere, including the browser build. T-1: find a reliable way to ask the terminal for its name and version; until then use `KITTY_WINDOW_ID` plus the flag.
- **FR-19 Octant table.** 256 patterns to code points. They are not one contiguous range: some patterns already existed as other block characters. Generate the table from the Unicode names and test all 256.
- **FR-20 Two colours per cell.** Pick the two most distant colours among the 8 pixels, assign each pixel to the nearer one, average each group. No allocations.
- **FR-21 True pixel shape.** Read the cell size in pixels from tcell's `WindowSize` (`PixelWidth`, `PixelHeight`) and feed the real aspect ratio to the camera. Fall back to 1:2 when the terminal reports 0. *Rationale:* any cell that is not 1:2 stretches the picture today.
- **FR-22 Dynamic render scale.** Render into a smaller buffer when frames run long, then scale up by nearest neighbour to the glyph grid. Steps 1, 3/4, 1/2. Go down when the smoothed frame time passes 26 ms, up when it stays under 14 ms for 60 frames, never more than one step per second. `-scale auto|1|0.75|0.5`. Buffers are allocated for scale 1 on resize, so changing scale allocates nothing.
- **FR-23 HUD line**, off by default: cells, glyph mode, pixels, scale, ms per frame.
- **FR-24 README** gets a "how sharp can it go" row: the same view in both modes.

### Acceptance criteria
- **AC-9** Full screen on the G5: octant mode at 30 ticks/s while turning, with the scale it settles on written down.
- **AC-10** Resizing the window or changing the font size (kitty: `ctrl+shift+minus`) never crashes, leaves no stale cells, and keeps cubes square.
- **AC-11** Octant output decodes back to the fitted picture (extends FR-12's decoder).
- **AC-12** Scale does not flap: at most one change in any 5 s of steady turning.

### Evidence (2026-12-21)
- **E-11** One view at the G5's size with 8×16 px cells (430×90 cells), one sandbox thread: half 430×180 px 32.8 ms, octant 860×360 px 125.9 ms, pixels 1720×720 px 455.3 ms. Two renders side by side on two cores ran at full speed each. VERIFIED
- **E-12** Two-colour octant fit: 95.6% of cells within ~3/255 of the original, PSNR 42.3 dB, 5.9 ms per frame at 860×360. Flat block faces are what makes this work. VERIFIED (one view, picture simulated, not photographed from kitty)
- **E-13** kitty draws octants itself, no font needed: changelog 0.40.0 (2025-03-08), `kitty/decorations.c`. VERIFIED. Konsole had a bug report about badly drawn octants in April 2025; current state unknown.
- **E-14** tcell v2.13.10 `WindowSize` carries pixel sizes. VERIFIED in source

## 10. Amendment 2 (2026-12-21): new base `9612a22`

Two commits landed after this spec was written: `6360ea2` and `9612a22`, a plain rewrite of the README plus one line in `CLAUDE.md`. No code changed, so every measurement in §8 still holds.

- **FR-2, half done.** "Hand-written", "hand-rolled" and "from scratch" are gone. The line that says cellar was built spec-first with Claude Code is still missing.
- **FR-1, still open.** The badge is gone and the README now says that CI does not fail on allocations. These sentences are still wrong: "120×40 cells (240×80 pixels)", "A frame of normal play allocates no heap memory", "With nothing allocated per frame, the garbage collector has nothing to do", "A still view sends nothing to the terminal", and the 0 allocs/op for `Present` (see E-2, E-4).
- **FR-3 to FR-7** are untouched.

## 11. Amendment 3 (2026-12-21): gate G-1

Tyler read the P1 README on PR #1 and approved G-1 with two changes, made on the same PR before it merges. FR-7 is applied: Tyler had Claude Code run the proposed `gh repo edit` (About text and ten topics; the website stays empty until G-3).

- **D-007 · 2026-12-21** The README credit line reads: "Built spec-first with Claude Code. Tyler sets the design and approves each phase; every number below comes from a benchmark in this repo." It replaces FR-2's "design, measurements and review by Tyler". *Why:* it says what Tyler does and points at what a reader can check.
- **D-008 · 2026-12-21** Ambient light is scaled by face axis, X 1.3, Z 0.85, top and bottom 1.0, through one helper (`ambientScale`) used by both `lightAt` and `meshLight`. *Why:* every face turned away from the sun got the same ambient light, so a cube seen from its shaded side was still one blob (F-7). `TestShadedSideFacesDiffer` checks that the -X and -Z faces differ and that world and meshes agree.

## 12. Amendment 4 (2026-12-21): before P2b

P2a (PR #2, `05d2617`) passed the audit; merging it waits for Tyler. These three correct FR-18 and FR-22 and take effect when Tyler approves P2a.

- **D-009** `-glyph auto` asks the terminal itself: XTVERSION (`CSI > q`) followed by DA1 (`CSI c`) on the tty, before tcell starts reading input, and stops at the DA1 reply or after 200 ms. kitty 0.40.0 or newer gets octants; every other answer, tmux included, gets half-blocks. This closes T-1 and withdraws the `KITTY_WINDOW_ID` rule in FR-18. *Why:* a shell inside tmux inherits `KITTY_WINDOW_ID`, so that rule would turn octants on inside tmux (E-15).
- **D-010** The frame time that drives FR-22 is the whole `render()` call, including the blocking write to the tty. *Why:* a slow terminal shows up only there; the counting tty in the benchmarks hides it.
- **D-011** FR-22 goes up on a prediction, not on "under 14 ms": scale the raycast share by the pixel ratio of the next step, keep the rest, and go up when the predicted total stays under 22 ms for 60 frames. Going down stays at 26 ms. *Why:* a full-size octant frame on Tyler's machine should take roughly 15 to 22 ms (E-16), so after one hiccup the old rule could stay at 3/4 for good although full size fits.

### Evidence (2026-12-21)
- **E-15** Asked from inside kitty 0.32.2 on a virtual display: `ESC P >|kitty(0.32.2) ESC \` and the DA1 reply, together in 25 ms. The same question inside tmux 3.4 in that kitty: `tmux 3.4`, with `KITTY_WINDOW_ID` still set. VERIFIED
- **E-16** On Tyler's i7-11800H, 16 workers draw 240×134 px in 1.6 ms (README of `05d2617`). 860×360 px is 9.6 times as many pixels, so about 15 ms of raycast plus the octant fit and the output. INFERRED
- **E-17** Audit of `05d2617`: 70 tests, race detector clean. A panic forced in a worker in a pty restored the terminal in 20 of 20 runs. After six live resizes in kitty 0.32.2, the ansi and tcell screenshots had 0 different pixels. VERIFIED

## 13. Amendment 5 (2026-12-21): P2b review

Tyler reviewed P2b on PR #3 (`1771f47`) and accepted it, pending G-2 by eye.

- **D-012 · 2026-12-21** The render-scale controller decides on the median of the last 15 frames (half a second), not a moving average, and waits for a full window after each change; and it steps down only if the scene share is predicted to save at least 15% of the frame (`scene × (1 − r²) ≥ 0.15 × frame`), the mirror of D-011's prediction for stepping up. *Why:* the output is the same glyph grid at any scale (242, 240 and 222 KB per turning frame at 100, 75 and 50%), so when the terminal is the slow part a smaller scene saves nothing. In a real kitty at 430×90 cells of octants the rules of §12 fell to 1/2 and stayed there at about 30 ms per frame; with D-012 auto mode stayed at 100%, median 12.7 ms. One slow frame no longer moves the scale (research.md R-011).
- **D-013 · 2026-12-21** `-glyph auto` waits up to 1 s for the terminal's reply to XTVERSION + DA1 (was 200 ms in D-009). *Why:* a reply that arrives after the limit reaches tcell as key presses: 300 ms late, "kitty(0.51.1)" opened the info line and "ghostty 1.2.0" started the game flying with octants on. Terminals answer DA1 at once, so the full second is spent only on one that is slow or does not answer.

## 14. Amendment 6 (2026-12-21): P3 review

Tyler reviewed P3 on PR #5 (`4161c6b`) and asked for these before G-3.

- **D-014 · 2026-12-21** The browser game really pauses whenever it is not being played: when Esc has released the keyboard, when the canvas is out of view (an iframe scrolled away) or when its tab is hidden. The page tells the game through tcell's focus event (`EnableFocus` in the js build); while unfocused the loop waits for the next event and runs no physics, no raycast and no drawing. *Why:* after Esc the page said "Paused" but the game kept drawing 30 frames a second, even scrolled out of view, using the visitor's CPU and battery for nothing, and the world went on moving behind the overlay.
- **D-015 · 2026-12-21** In the browser, W A S D, C, Space and the arrow keys are held keys: the page tracks keydown and keyup and sends every held key at 30 Hz, several at once; other keys fire once per press and ignore key repeat; blur clears them all. The terminal version stays as it is. *Why:* a browser knows when a key is released, which a terminal does not, so the browser version can walk and turn at the same time and stop the moment a key is let go, instead of following the keyboard's auto-repeat.

## 15. Amendment 7 (2026-12-21): done

P3 passed G-3, and the browser build is live at https://tyler-void.github.io/cellar/ and on the portfolio at https://tyler-void.dev/work/cellar. The audit of `b9c2d13` found one visible regression (seams at block edges at odd cell sizes, now fixed) and asked for these last changes. Spec 003 is done; spec 004 comes next.

- **D-016 · 2026-12-21** The game starts at yaw 4.8 (`game.FirstViewYaw`), in both the terminal and the browser builds; `game.Options.StartYaw` defaults to 0 and `-yaw` overrides it. *Why:* at yaw 0 the first view is the shaded side of a pine that fills the middle of the picture; at 4.8 it is sunlit trees and the sand basin. The default stays 0 so the tests, the "from spawn" benchmarks and their README numbers do not change, and `scripts/demo-take.sh` passes `-yaw 0` so the README demo path replays as recorded.
