# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

**cellar** (formerly TermiGoCraft; `specs/` still uses the old name) is a first-person voxel world rendered in the terminal: Go, one dependency (`gdamore/tcell/v2`), no engine. It is terminal-only by decision. Don't add a GPU or windowed renderer, and don't propose one as a next step.

## Commands

```bash
make build        # go build -o cellar .
make run          # go run .  (needs a real truecolor terminal; kitty is the test terminal)
make test         # go test ./...  (all headless)
make bench        # go test ./internal/render/ ./internal/game/ -bench=. -benchmem -run=^$
make vet          # go vet ./...
make fmt          # gofmt -l -w .

go test ./internal/physics -run TestName -v                      # one test
go test ./internal/game -bench='Frame/120x80px' -benchmem -run=^$  # one benchmark
```

CI (`.github/workflows/ci.yml`) fails on unformatted files (`gofmt -l .`), vet, build or test, runs `render` and `game` under `-race`, then prints the benchmarks. Two tests are gates (spec 003): `TestFrameAllocs` (FR-11) fails if a whole frame with the ANSI presenter allocates at all, idle or turning, or if an idle frame writes a byte; `TestANSIPicture` (FR-12) replays 200 frames of the encoder's bytes through `internal/termtest`, a strict decoder, and fails on any cell that doesn't show what the framebuffer holds. The benchmarks themselves only report: `BenchmarkFrame/<px>/{serial,parallel}` (lit raycast, generated world), `BenchmarkRenderFull/{ansi,tcell}/{idle,turning}/120x80px` (whole frame, with `B/frame`) in `internal/game/measure_test.go`, and `BenchmarkWallFrame` (flat wall) in `render`.

## Architecture

Import graph (no cycles): `geom` is the leaf; `world`, `camera` and `entity` import only `geom`; `physics` imports `geom` and `world`; `render` imports `world`, `camera`, `entity` and `geom`; `game` wires everything together. Only `main`, `game`, `render` and `input` import tcell. Keep `world`, `physics`, `camera` and `geom` terminal-free, so they stay testable headlessly.

**One tick** (`internal/game/loop.go`, fixed 30 FPS, `dt = 1/30`):
1. Drain the event channel. A separate goroutine runs `scr.PollEvent`. Movement keys add into a per-tick `physics.Intent`. Look, edit, selection and toggle actions apply immediately in `game/update.go:apply`. Terminals send no key-release events, so movement happens once per key event or key repeat, not while a key is held. Space means Jump while walking and Up while flying.
2. `physics.Step` runs on every tick, input or not, so gravity keeps acting. Then `cam.Pos = body.Eye()` and the aim target is recomputed with `world.Cast`.
3. Render order: `Buffer.Clear` → `Pool.RenderWorld` (per-pixel raycast plus lighting, split into 4-row bands across GOMAXPROCS workers) → `RenderMesh` for entities → `RenderHeld` → `RenderSelection` (wireframe) → `RenderHUD` (into the buffer's overlay) → `Presenter.Present`. Nothing draws on the tcell screen directly.

**Shared framebuffer** (`render/framebuffer.go`). `W = cols`, `H = rows*2`. Each terminal cell is one `▀`: foreground is the top pixel, background the bottom one. `Color` and `Depth` are flat slices indexed `y*W+x`. `Depth` holds **perpendicular camera-Z distance**, not Euclidean distance. `world.Cast` returns Euclidean `Dist`, and the raycaster multiplies it by `dir·fwd`. Any new pass must write the same metric through `TestSet`, or occlusion between the raycast world and rasterized meshes breaks. The overlay (`SetOverlay`, one `Cell` per terminal cell) holds the HUD for the current frame; `Clear` empties it and `Buffer.Cell` resolves overlay-or-scene once per cell. `Resize` is the only allocating method.

**Output** (`render/present.go`, `ansi.go`, `tty.go`). A `Presenter` keeps what it last showed and sends only cells whose resolved look changed; a size change means a full redraw. `ansi` (default when the screen has a tty and tcell reports true colour, `Colors() >= 1<<24`; `-present ansi` forces it) encodes frames itself, always in 24-bit colour, into one preallocated byte slice, one `Write` per frame, wrapped in synchronized output, choosing `▀`/`▄`/space/`█` per cell to minimise colour changes; `-tol N` skips scene cells within N of what is on screen. `tcell` (`SetContent` + `Show`, scene cells always `▀`) is the fallback. `main` opens the tty itself and wraps it in a `GuardedTty`: one mutex for all writes, and tcell's writes are muted while `ansi` owns the screen, because tcell redraws on its own goroutine on resize. Unmute before `Fini`. Flags: `-present auto|ansi|tcell`, `-tol N`.

**World** (`internal/world`). A flat `[]Block` indexed `x + SX*(y + SY*z)`, 64×32×64 by default. `At` returns `Air` out of bounds, and `Set` ignores out-of-bounds writes. `Cast` is an Amanatides & Woo DDA that returns a `Hit` **value** (`OK`, cell, `Face`, `Dist`, `Block`). One function serves the per-pixel rays, the sun shadow ray and block targeting. Placement uses `Hit.Face.Normal()`, and `game.placeBlock` refuses any cell that would overlap the player's AABB.

**Physics** (`internal/physics`). `Body` is an AABB with its position at the feet. Walk mode applies gravity, then resolves collision one axis at a time against `world.Solid`: clamp, then zero that velocity component, which gives wall sliding. Jumps happen only when grounded, and there is an unstick step plus a world-bounds clamp. Fly mode has no gravity and no collision.

**Lighting** (`render/lighting.go`, `lightAt`). Ambient scaled by face axis (`ambientScale`: X 1.3, Z 0.85, Y 1.0, so faces turned away from the sun don't merge into one shade), plus Lambert `n·L` for one fixed `DefaultSun`, gated by **one** hard shadow `Cast` (`shadowBias` offset, `shadowDist` range), times voxel AO. The AO is the 0fps `vertexAO` rule at the face's four corners, bilinearly interpolated by the hit position. It is deterministic (no sampling noise). `L` toggles back to the flat `faceFactor * distFactor` path as a performance fallback. Meshes (`RenderMesh`, `meshLight` in `raster.go`) get one light value per triangle from its outward normal under the same sun and the same `ambientScale`, with no shadow ray and no AO; with `L` off they use `faceFactor` by axis.

## Invariants

- **Zero heap allocations per frame, output included** (with the `ansi` presenter; `TestFrameAllocs` enforces it). Math uses value types (`geom.Vec3`, `RGB`), `Cast` returns a value, AO works in ints, the buffers are preallocated, the pool reuses its goroutines, the HUD writes digits instead of building strings, and the encoder appends into a slice sized on resize. No `fmt`, string building, escaping closures or new slices in the per-frame path. The `tcell` presenter still allocates inside `SetContent`, for changed cells only. A 120×40-cell view is 120×80 px (`H = rows*2`); timings are in the README's Performance table, against 33 ms per tick.
- Test the game end to end without a real terminal: `newSimGame` (simulation screen, tcell presenter) in `internal/game/game_test.go`, or `newTtyGame` (terminfo screen on a `GuardedTty` over a counting, capturing tty, as `main` builds it) in `measure_test.go`. Decode captured output with `internal/termtest`.
- The world pass must stay byte-identical between `RenderWorld` and `Pool.RenderWorld` (`TestParallelMatchesSerial`, 200-frame path in `path_test.go`): a band writes only its own rows and only reads the world.
- Draw overlays (the HUD) with `Buffer.SetOverlay`, never on the tcell screen: the presenter only knows what the buffer holds.

## README demo video

`scripts/demo-take.sh shots|record` runs the game alone in kitty, fullscreen in a headless Wayfire, while `scripts/demo-drive.py` sends the keys in `scripts/demo-path.txt` over kitty's remote-control socket. `shots` saves the path's `shot` screenshots; `record` captures `media-src/raw.mkv` with wf-recorder. Then run `scripts/readme-media.sh check|sheet|still|video`. `media-src/` is ignored. The mp4 goes into the README as a GitHub attachment that the owner uploads in the web editor. It is never committed.
- Geometry: a 1920×1072 output, with JetBrains Mono at 10 pt and `cell_height -2px`, gives 8×16 cells (240×67), so each pixel is square. Other font settings stretch the picture.
- The world is deterministic, so a path replays the same way every time. Change the path, run `shots`, read the screenshots, then record. Arrow keys go at exactly 30 Hz (one turn per tick); movement keys go at 45 Hz (no tick without one).
- `check` reads the 30 Hz cadence in the 60 fps take: changes should be 2 frames apart. A lone 4 inside a pan means a missed or doubled turn.

## Spec Kit workflow

Features were built spec → plan → tasks → implement with Spec Kit. The skills are in `.claude/skills/speckit-*`, and each feature's docs are in `specs/NNN-*/` (spec, plan, research with sources, data model, contracts, quickstart, tasks). Read a feature's `research.md` and `contracts/` before changing what it built. `.specify/feature.json` names the active feature. `/speckit-plan` rewrites the block between the `SPECKIT` markers below, so keep those markers. `.specify/memory/constitution.md` is still the unfilled template, so it sets no rules yet.

<!-- SPECKIT START -->
## Active feature: 002-gravity-collision-lighting

Add gravity + AABB voxel collision + jump (walk/fly toggle), a 2-state aiming cursor &
mode/position HUD, and ray-traced lighting (directional sun + hard cast shadows + voxel
ambient occlusion). Builds on feature 001.

**Plan & design docs** (002):
- `specs/002-gravity-collision-lighting/plan.md` — plan, tech context, package changes
- `specs/002-gravity-collision-lighting/research.md` — decisions (AABB+fixed-step physics, per-axis
  swept collision, sun + shadow ray + 0fps voxel AO); sources studied
- `specs/002-gravity-collision-lighting/data-model.md` — Body/Mode/Intent/Sun types
- `specs/002-gravity-collision-lighting/contracts/` — physics, lighting, controls contracts
- `specs/002-gravity-collision-lighting/quickstart.md` — build/run/verify

**Key technical guardrails (002)**:
- New `internal/physics`: AABB `Body` (feet pos + vel + grounded + Walk/Fly mode); `Step` integrates
  gravity on the fixed 30 FPS tick + per-axis collision vs `world.Solid` (clamp + zero-vel → wall slide);
  jump only when grounded; unstick + world-bounds clamp. Camera eye = `Body.Eye()` each tick.
- New `render/lighting.go`: directional sun `n·L` + **one** hard shadow ray (reuse `world.Cast`) +
  voxel AO (`vertexAO(s1,s2,c)=(s1&&s2)?0:3-(s1+s2+c)`, bilerp by hit UV). Deterministic (no shimmer);
  lighting on/off toggle (key L) as perf fallback.
- Preserve the **zero-allocation lit frame** (shadow Cast returns a value; AO uses ints) — extend
  `BenchmarkFrame` to lit path. ≥30 FPS budget (~5-6ms). Test terminal: **kitty**.

**Feature 001 (shipped, foundation)**: tcell/v2 truecolor half-block (`▀`) renderer; per-pixel DDA
voxel raycaster + filled-triangle rasterizer sharing one color+perpendicular-depth framebuffer; flat
`[]uint8` world; input goroutine. See `specs/001-first-person-voxel-world/`.
<!-- SPECKIT END -->
