<div align="center">

# cellar

A first-person voxel world you can walk, build and dig in, drawn in the terminal. Written in Go.

[![CI](https://github.com/tyler-void/cellar/actions/workflows/ci.yml/badge.svg)](https://github.com/tyler-void/cellar/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/tyler-void/cellar)](https://goreportcard.com/report/github.com/tyler-void/cellar)
![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

</div>

<p align="center">
  <img src="docs/cellar.png" alt="cellar from the air: blocky hills, pine trees and a stepped sand basin in half-block pixels, under a flat blue sky, with the status line reading Stone, FLY, light:on">
</p>

https://github.com/user-attachments/assets/8fea52af-f252-462d-a00b-4c536811b48e

Recorded in kitty. The player jumps and places stone under their feet three times to
build a pillar, digs back down through it into a cellar and looks up the shaft. Then
they fly out and switch the sun off and on.

No engine, no graphics library. A software raycaster draws every frame into truecolor
half-block characters, and the only dependency is
[`tcell/v2`](https://github.com/gdamore/tcell) for terminal input and output.

Built spec-first with Claude Code. Tyler sets the design and approves each phase; every number below comes from a benchmark in this repo.

## Features

- First-person view of a block world, in any truecolor terminal.
- Break and place blocks. A cursor shows which block you're aiming at, and a hotbar picks what to place.
- Gravity and collision: you stand on the ground, slide along walls and jump. `G` switches to free flight.
- Sunlight with hard shadows and ambient occlusion, computed every frame. `L` turns it off.
- The raycast and lighting allocate no heap memory per frame. The terminal output still does: see [Performance](#performance).

## How it works

| Technique | What it does |
|---|---|
| Voxel raycaster (Amanatides & Woo DDA) | Each pixel casts one ray through the grid until it hits a solid block. The world is a flat slice of one-byte blocks, with no meshes, so the cost depends on screen size, not world size. |
| Half-block pixels (`▀` in truecolor) | Each terminal cell holds two pixels: the foreground colour is the top one and the background colour the bottom one. That doubles the vertical resolution. |
| Shared depth buffer | The raycast world and the rasterized triangles (the cube entity, the held block and the selection outline) write to one colour and depth buffer. Occlusion between them comes out right: the cube near spawn disappears behind a wall. |
| Lighting | At each hit point: ambient light that differs by face direction, Lambert shading for the sun, one shadow ray toward it (the same DDA again), and voxel ambient occlusion using the 0fps `vertexAO` rule, interpolated across each face. There is no random sampling, so the image doesn't flicker. The cube and the held block get the same sun by face direction, without shadows or AO. |
| AABB physics | The player is a box. Collision is resolved one axis at a time against solid blocks: clamp the position, zero that axis's velocity. That gives wall sliding. Gravity and jumps run on a fixed 30 Hz step. |
| Allocation-free scene | Preallocated framebuffers, a world with no pointers and maths on value types keep the raycast, lighting and meshes free of heap allocations. The present step hands tcell only the cells whose colours changed. The output after that is not allocation-free yet: tcell allocates for each cell it is given, and the HUD repaints its cells every frame, so even a still view writes to the terminal. |

## Architecture

```
main.go            terminal setup and restore on exit
internal/
├── geom/          Vec3, RGB, Triangle (value types)
├── world/         block grid, terrain, DDA Cast, break and place
├── camera/        first-person camera, basis vectors, per-pixel rays
├── physics/       AABB body, gravity, per-axis collision, jump, fly
├── render/        framebuffer, raycaster, rasterizer, lighting, HUD
├── entity/        non-block meshes, including the held block
├── input/         key-to-action mapping
└── game/          state and the fixed-step loop (input on its own goroutine)
```

`geom` imports nothing. `world`, `camera` and `entity` import only `geom`, `physics` adds
`world`, and `game` wires everything together. There are no cycles. Only `main`, `game`,
`render` and `input` import tcell, so `world`, `physics`, `camera` and `geom` are tested
without a terminal.

## Performance

Each terminal cell holds two pixels, one above the other, so 120×40 cells is 120×80
pixels, and the README video's 240×67 cells is 240×134 pixels.

Measured on an Intel i7-11800H laptop with Go 1.27.5. Times are the median of 10 runs
(add `-count=10` to a command to repeat that). The raycaster runs on one thread.

| What | Pixels | Time | Heap allocations | Bytes to the terminal | Command |
|---|---|---|---|---|---|
| Lit raycast, a flat wall filling the view | 120×80 | 1.9 ms | 0 | | `go test ./internal/render -bench='^BenchmarkFrame$' -benchmem -run='^$'` |
| Lit raycast, the generated world from spawn | 120×80 | 2.7 ms | 0 | | `go test ./internal/game -bench='WorldFrame/120x80px' -benchmem -run='^$'` |
| Lit raycast, the generated world from spawn | 240×134 | 9.3 ms | 0 | | `go test ./internal/game -bench='WorldFrame/240x134px' -benchmem -run='^$'` |
| Whole frame, still view | 120×80 | 3.0 ms | 857 | 287 B | `go test ./internal/game -bench='RenderFull/idle' -benchmem -run='^$'` |
| Whole frame, turning one step a frame | 120×80 | 4.3 ms | about 19,300 | about 61 KB | `go test ./internal/game -bench='RenderFull/turning' -benchmem -run='^$'` |

"Whole frame" is everything the game loop does to draw: raycast, meshes, the selection
outline, Present, the HUD and tcell's Show. It writes into a fake terminal that counts
bytes (`internal/game/measure_test.go`), so the terminal's own drawing time isn't in
it. All of its allocations come from Present, the HUD and tcell; the passes before
Present allocate nothing. Every row fits in the 33 ms that a 30 FPS tick allows.
[Spec 003](specs/003-output-path-and-web/spec.md) plans a new output path.

## Quick start

```bash
git clone https://github.com/tyler-void/cellar.git
cd cellar
go run .          # or: make run, or make build && ./cellar
```

You need Go 1.24 or newer and a truecolor terminal. It is tested in
[kitty](https://sw.kovidgoyal.net/kitty/). Any terminal that sets `COLORTERM=truecolor`
should work. Other terminals get the nearest palette colours.

## Controls

| Keys | Action |
|------|--------|
| `W` `A` `S` `D` | move, relative to where you face |
| `Space` | jump (walking) or go up (flying) |
| `C` | go down (flying) |
| Arrow keys | look around |
| `F` / `Enter` | break the block you're aiming at |
| `R` | place the selected block |
| `Q` / `E` or `1`–`9` | choose a block type |
| `G` | switch between walking and flying |
| `L` | lighting on or off |
| `H` / `?` | help on or off |
| `Esc` / `Ctrl+C` | quit |

## Development

```bash
make test     # all tests; none of them need a terminal
make bench    # the benchmarks in the Performance table
make vet      # go vet
make fmt      # gofmt
```

The tests cover vector maths, DDA traversal, world edits, the camera, input mapping,
occlusion between the raycaster and the rasterizer, physics (resting, sliding, jumping,
hitting your head, getting unstuck, world bounds) and lighting (shadows, sun direction,
AO, identical output across runs) and mesh shading. CI runs the benchmarks too, but
it only prints the numbers and doesn't fail when they rise.

## Design docs

Each feature was built with [Spec Kit](https://github.com/github/spec-kit): spec, then
plan, then tasks, then code. [`specs/`](specs/) keeps the requirements, the research
behind each decision with its sources, the data models and the contracts.

## Limitations and ideas

A terminal has a low resolution, limited escape-sequence throughput and no key-release
events, so movement happens once per key press or key repeat rather than while a key is
held. cellar stays in the terminal anyway. That is the point of it, and no GPU or
windowed port is planned.

Ideas that would still fit in a terminal: hold-to-move through the kitty keyboard
protocol, a day and night cycle, saving and loading worlds, water with reflections, and
global illumination.

## References

- [Amanatides & Woo, *A Fast Voxel Traversal Algorithm*](http://www.cse.yorku.ca/~amana/research/grid.pdf) (the raycaster)
- [0fps, *Ambient occlusion for Minecraft-like worlds*](https://0fps.net/2013/07/03/ambient-occlusion-for-minecraft-like-worlds/) (the AO rule)
- [Gaffer on Games, *Fix Your Timestep*](https://gafferongames.com/post/fix_your_timestep/) (fixed-step physics)
- [`tcell`](https://github.com/gdamore/tcell), truecolor terminal I/O

## License

[MIT](LICENSE) © Tyler
