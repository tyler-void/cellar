# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

**cellar** (formerly TermiGoCraft; the folder and `specs/` still use the old name) is a first-person voxel world rendered in the terminal: Go, one dependency (`gdamore/tcell/v2`), no engine. It is terminal-only by decision. Don't add a GPU or windowed renderer, and don't propose one as a next step.

## Commands

```bash
make build        # go build -o cellar .
make run          # go run .  (needs a real truecolor terminal; kitty is the test terminal)
make test         # go test ./...  (all headless)
make bench        # go test ./internal/render/ -bench=. -benchmem -run=^$
make vet          # go vet ./...
make fmt          # gofmt -l -w .

go test ./internal/physics -run TestName -v                      # one test
go test ./internal/render -bench=BenchmarkFrame -benchmem -run=^$  # one benchmark
```

CI (`.github/workflows/ci.yml`) fails on unformatted files (`gofmt -l .`), then runs vet, build, test and the render benchmarks. The benchmarks only **report** `allocs/op`; nothing fails when it rises above 0. After touching any per-frame path, run `make bench` and check by eye that `BenchmarkFrame` (lit world frame) and `BenchmarkClearPresent` still show `0 allocs/op`.

## Architecture

Import graph (no cycles): `geom` is the leaf; `world`, `camera` and `entity` import only `geom`; `physics` imports `geom` and `world`; `render` imports `world`, `camera`, `entity` and `geom`; `game` wires everything together. Only `main`, `game`, `render` and `input` import tcell. Keep `world`, `physics`, `camera` and `geom` terminal-free, so they stay testable headlessly.

**One tick** (`internal/game/loop.go`, fixed 30 FPS, `dt = 1/30`):
1. Drain the event channel. A separate goroutine runs `scr.PollEvent`. Movement keys add into a per-tick `physics.Intent`. Look, edit, selection and toggle actions apply immediately in `game/update.go:apply`. Terminals send no key-release events, so movement happens once per key event or key repeat, not while a key is held. Space means Jump while walking and Up while flying.
2. `physics.Step` runs on every tick, input or not, so gravity keeps acting. Then `cam.Pos = body.Eye()` and the aim target is recomputed with `world.Cast`.
3. Render order: `Buffer.Clear` → `RenderWorld` (per-pixel raycast plus lighting) → `RenderMesh` for entities → `RenderHeld` → `RenderSelection` (wireframe) → `Buffer.Present` → `RenderHUD` → `scr.Show()`. The HUD is drawn straight onto the tcell screen after Present. It skips the depth buffer and the dirty-cell tracking.

**Shared framebuffer** (`render/framebuffer.go`). `W = cols`, `H = rows*2`. Each terminal cell is one `▀`: foreground is the top pixel, background the bottom one. `Color` and `Depth` are flat slices indexed `y*W+x`. `Depth` holds **perpendicular camera-Z distance**, not Euclidean distance. `world.Cast` returns Euclidean `Dist`, and the raycaster multiplies it by `dir·fwd`. Any new pass must write the same metric through `TestSet`, or occlusion between the raycast world and rasterized meshes breaks. `Present` skips cells whose colours match `prev`, because tcell's `SetContent` allocates. `Resize` is the only allocating method, and it forces a full redraw.

**World** (`internal/world`). A flat `[]Block` indexed `x + SX*(y + SY*z)`, 64×32×64 by default. `At` returns `Air` out of bounds, and `Set` ignores out-of-bounds writes. `Cast` is an Amanatides & Woo DDA that returns a `Hit` **value** (`OK`, cell, `Face`, `Dist`, `Block`). One function serves the per-pixel rays, the sun shadow ray and block targeting. Placement uses `Hit.Face.Normal()`, and `game.placeBlock` refuses any cell that would overlap the player's AABB.

**Physics** (`internal/physics`). `Body` is an AABB with its position at the feet. Walk mode applies gravity, then resolves collision one axis at a time against `world.Solid`: clamp, then zero that velocity component, which gives wall sliding. Jumps happen only when grounded, and there is an unstick step plus a world-bounds clamp. Fly mode has no gravity and no collision.

**Lighting** (`render/lighting.go`, `lightAt`). Lambert `n·L` for one fixed `DefaultSun`, gated by **one** hard shadow `Cast` (`shadowBias` offset, `shadowDist` range), times voxel AO. The AO is the 0fps `vertexAO` rule at the face's four corners, bilinearly interpolated by the hit position. It is deterministic (no sampling noise). `L` toggles back to the flat `faceFactor * distFactor` path as a performance fallback.

## Invariants

- **Zero heap allocations per steady-state frame.** Math uses value types (`geom.Vec3`, `RGB`), `Cast` returns a value, AO works in ints and the buffers are preallocated. No closures, interfaces, slices or `fmt` in `RenderWorld`, `lightAt`, `Present` or `physics.Step`. Budget: the README measures about 1.9 ms for a lit 240×80 frame, against 33 ms per tick.
- Test the game end to end with `tcell.NewSimulationScreen` (see `newSimGame` in `internal/game/game_test.go`), not a real terminal.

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
