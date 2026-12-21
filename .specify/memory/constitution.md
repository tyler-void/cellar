# cellar Constitution

These rules come from the invariants in `CLAUDE.md` (spec 003 FR-5). A plan's
Constitution Check tests a feature against them.

## Core Principles

### I. Characters in a terminal

cellar draws text characters into a terminal: half-blocks, or Unicode 16
octants where the terminal draws them (spec 003 FR-18, D-004). There is no
GPU renderer, no windowed renderer and no bitmap mode (spec 003 D-005). The browser build is the same tcell program
running in a browser terminal, not a second renderer (spec 003 D-001).

### II. No allocation on the per-frame path

A whole frame allocates nothing in steady state, in either glyph mode and at
any render scale, changing scale included: the raycast on the worker pool,
lighting, meshes, the HUD, compose with the octant fit, and the ANSI
presenter writing to the terminal. `TestFrameAllocs` (spec 003 FR-11) fails CI otherwise. The means:
value types for maths (`geom.Vec3`, `RGB`), `Cast` returning a `Hit` value,
integer AO, buffers and goroutines created once, digits written instead of
strings built, and no `fmt` or new slices on the per-frame path. Only
`Buffer.Resize` and a presenter's resize allocate. The fallback tcell
presenter still allocates inside tcell, for changed cells only.

### III. One depth metric

Every pass writes perpendicular camera-Z distance (not Euclidean distance)
through `Buffer.TestSet`. The raycaster converts `Hit.Dist` with `dir·fwd`.
A pass that writes any other metric breaks occlusion between the raycast
world and the rasterized meshes.

### IV. A core with no terminal in it

Imports run one way with no cycles: `geom` is the leaf; `world`, `camera` and
`entity` import only `geom`; `physics` imports `geom` and `world`; `render`
imports `world`, `camera`, `entity` and `geom`; `game` wires them together.
Only `main`, `game`, `render` and `input` import tcell, so `world`, `physics`,
`camera` and `geom` stay testable without a terminal.

### V. Headless tests

Tests never need a real terminal. End-to-end tests run the game on
`tcell.NewSimulationScreen` (`newSimGame` in `internal/game/game_test.go`);
measurements of the output path use a terminfo screen over a counting Tty
(`internal/game/measure_test.go`).

## Rules for drawing

- Overlays (the HUD) are written with `Buffer.SetOverlay`, never drawn on the
  tcell screen. A presenter resolves each cell once and sends only cells whose
  final look changed, so stale text cannot survive (spec 003 FR-8).
- What the ANSI encoder writes must decode to exactly the framebuffer
  (`TestANSIPicture`, spec 003 FR-12), and the parallel world pass must equal
  the serial one bit for bit (`TestParallelMatchesSerial`, AC-5).
- The world is deterministic: `world.Generate` builds the same world every
  run and lighting uses no random sampling, so the README recording scripts
  replay exactly.

## Claims

Every number in the README is measured on a named machine and has the command
that reproduces it next to it. A sentence about what cellar does must be true
of the code on `main`, not of a plan.

## Workflow

Features go spec, plan, tasks, implement, with their documents in
`specs/NNN-*/`. Specs are append-only: a change lands as a new dated decision
(D-xxx), never as a silent edit. CI fails on unformatted files, `go vet`, a
failed build or a failed test.

## Governance

Tyler decides and approves gated actions, and amends this document. An
amendment bumps the version and the date below and says what changed.

**Version**: 1.2.0 | **Ratified**: 2026-12-21 | **Last Amended**: 2026-12-21

1.2.0: octants and render scale (spec 003 P2b) in principles I and II.

1.1.0: principle II covers the whole frame and the drawing rules replace
`Buffer.Touch` with the overlay, after spec 003 P2a (FR-8 to FR-13).
