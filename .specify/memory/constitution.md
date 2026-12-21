# cellar Constitution

These rules come from the invariants in `CLAUDE.md` (spec 003 FR-5). A plan's
Constitution Check tests a feature against them.

## Core Principles

### I. Characters in a terminal

cellar draws text characters into a terminal: half-blocks today, octants once
spec 003 FR-18 lands. There is no GPU renderer, no windowed renderer and no
bitmap mode (spec 003 D-005). The browser build is the same tcell program
running in a browser terminal, not a second renderer (spec 003 D-001).

### II. No allocation on the per-frame path

`RenderWorld`, `lightAt`, `RenderMesh` and `physics.Step` allocate nothing in
steady state. The means: value types for maths (`geom.Vec3`, `RGB`), `Cast`
returning a `Hit` value, integer AO, buffers allocated once, and no `fmt`,
interfaces, slices or escaping closures in those paths. `Buffer.Resize` is the
only method that allocates. The output path (Present, the HUD, tcell's Show)
still allocates today; spec 003 P2 removes that and FR-11 turns it into a test
that fails. Until then, claim zero allocations only for what a benchmark shows
at 0 allocs/op.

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

- Anything drawn straight onto the tcell screen after `Present` (the HUD) calls
  `Buffer.Touch` for each cell, or `Present` skips that cell next frame and
  stale text stays on screen. Spec 003 FR-8 replaces this with an overlay layer
  in `Buffer`; until then the rule holds (spec 003 D-003).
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

**Version**: 1.0.0 | **Ratified**: 2026-12-21 | **Last Amended**: 2026-12-21
