<div align="center">

# cellar

A first-person voxel world you can walk, build and dig in, drawn in the terminal. Written in Go.

[![CI](https://github.com/tyler-void/cellar/actions/workflows/ci.yml/badge.svg)](https://github.com/tyler-void/cellar/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/tyler-void/cellar)](https://goreportcard.com/report/github.com/tyler-void/cellar)
![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**[Play it in your browser](https://tyler-void.github.io/cellar/)**: the same Go program, compiled to WebAssembly.

</div>

<p align="center">
  <img src="docs/cellar.png" alt="cellar from the air in octant pixels: blocky hills, pine trees and a stepped sand basin under a flat blue sky, the held stone block shaded by the sun, with the status line reading Stone, FLY, light:on">
</p>

https://github.com/user-attachments/assets/63112228-0930-47fa-bb74-bd1483e8f838

Recorded in kitty, in octants (480×268 pixels on 240×67 cells). The player jumps and
places stone under their feet three times to build a pillar, digs back down through it
into a cellar and looks up the shaft. Then they fly out and switch the sun off and on.

No engine, no graphics library. A software raycaster draws every frame into truecolor
text: half-block characters, or Unicode 16 octants (2×4 pixels per cell) where the
terminal draws them. The only dependency is
[`tcell/v2`](https://github.com/gdamore/tcell) for terminal input and output.

Built spec-first with Claude Code. Tyler sets the design and approves each phase; every number below comes from a benchmark in this repo.

## How sharp can it go

The same view at 430×90 cells (a full-screen kitty at 3440×1440), the same detail
magnified 2×:

| Half-blocks: 430×180 pixels | Octants: 860×360 pixels |
|---|---|
| ![Half-block detail: grass, a pine's shadow and sand, edges stepping in tall pixels](docs/sharp-half.png) | ![Octant detail of the same view: the same edges stepping at half the width and height](docs/sharp-octant.png) |

## Features

- First-person view of a block world, in any truecolor terminal.
- Break and place blocks. A cursor shows which block you're aiming at, and a hotbar picks what to place.
- Gravity and collision: you stand on the ground, slide along walls and jump. `G` switches to free flight.
- Sunlight with hard shadows and ambient occlusion, computed every frame. `L` turns it off.
- Octants: 2×4 pixels per cell instead of 1×2, four times the pixels, still text. Used by default in kitty 0.40.0 or newer, which cellar asks the terminal about; `O` switches live.
- Follows the window: blocks stay square whatever the font, and when frames run long the scene renders at 3/4 or 1/2 size and scales up, then goes back to full size when it fits again.
- With cellar's own encoder (the default on a true-colour terminal), a frame allocates no heap memory, terminal output included, and a test fails if one does; a still view writes nothing to the terminal. Through tcell (the fallback), changed cells still allocate inside tcell and each frame writes a few bytes.

## How it works

| Technique | What it does |
|---|---|
| Voxel raycaster (Amanatides & Woo DDA) | Each pixel casts one ray through the grid until it hits a solid block. The world is a flat slice of one-byte blocks, with no meshes, so the cost depends on screen size, not world size. |
| Half-blocks and octants | A half-block cell (`▀`) holds two pixels: the foreground colour is the top one, the background colour the bottom one. An octant cell holds 2×4 pixels in a pattern of two colours: the cell's 8 pixels are split around the two most different ones and each group becomes its average. Flat block faces make most cells two colours already, so the fit is usually exact. The 256 patterns come from Unicode 16's names, and a test checks every one. |
| Square pixels, render scale | The cell's size in pixels comes from the terminal, so the view is widened or narrowed to keep blocks square. When a frame runs long, the scene renders at 3/4 or 1/2 size and is scaled up; the median of the last 15 frames decides, a step up waits until the larger size is predicted to fit, and a slow terminal does not lower the scale, because a smaller scene would not make the output smaller. |
| Shared depth buffer | The raycast world and the rasterized triangles (the cube entity, the held block and the selection outline) write to one colour and depth buffer. Occlusion between them comes out right: the cube near spawn disappears behind a wall. |
| Lighting | At each hit point: ambient light that differs by face direction, Lambert shading for the sun, one shadow ray toward it (the same DDA again), and voxel ambient occlusion using the 0fps `vertexAO` rule, interpolated across each face. There is no random sampling, so the image doesn't flicker. The cube and the held block get the same sun by face direction, without shadows or AO. |
| AABB physics | The player is a box. Collision is resolved one axis at a time against solid blocks: clamp the position, zero that axis's velocity. That gives wall sliding. Gravity and jumps run on a fixed 30 Hz step. |
| Parallel raycast | The rows of each frame are split into 4-row bands that worker goroutines (one per logical CPU, `GOMAXPROCS`, started once) claim from a shared counter. Every pixel runs the same code as on one thread, so the frame is bit for bit the same; a test checks that over 200 frames. |
| Own terminal output | The HUD goes into an overlay layer of the framebuffer, and each frame is compared with what the terminal already shows, cell by cell. Changed cells are encoded into one preallocated buffer and written in one call, wrapped in synchronized output: only the colour that changed is sent, the cursor skips forward instead of jumping, and each cell uses whichever glyph needs the fewest colour changes: its pattern, or the inverse pattern with the two colours swapped (`▀` or `▄` in half-blocks, any of the 256 octants in octant mode), a space or `█`. A test replays the bytes through a strict decoder and checks the picture. |

## Architecture

```
main.go            terminal setup and restore on exit
internal/
├── geom/          Vec3, RGB, Triangle (value types)
├── glyph/         the 256 octant patterns and their characters (generated)
├── world/         block grid, terrain, DDA Cast, break and place
├── camera/        first-person camera, basis vectors, per-pixel rays
├── physics/       AABB body, gravity, per-axis collision, jump, fly
├── render/        framebuffer, raycaster and worker pool, rasterizer, lighting,
│                  HUD overlay, presenters (ANSI encoder, tcell fallback)
├── entity/        non-block meshes, including the held block
├── input/         key-to-action mapping
├── game/          state and the fixed-step loop (input on its own goroutine)
└── termtest/      test-only ANSI decoder that checks what the encoder draws
```

`geom` imports nothing. `world`, `camera` and `entity` import only `geom`, `physics` adds
`world`, and `game` wires everything together. There are no cycles. Only `main`, `game`,
`render` and `input` import tcell, so `world`, `physics`, `camera` and `geom` are tested
without a terminal.

## Performance

A half-block cell holds 1×2 pixels and an octant cell 2×4, so 120×40 cells is 120×80
pixels in half-blocks, and a full-screen kitty on a 3440×1440 display (430×90 cells of
8×16 px) is 860×360 pixels in octants. The README video's 240×67 cells is 240×134
half-block pixels.

Measured on an Intel i7-11800H laptop (8 cores, 16 threads) with Go 1.27.5. Times are
the median of 10 runs (add `-count=10` to a command to repeat that); other programs
were running on the machine, so expect some spread.

| What | Pixels | Time | Heap allocations | Bytes to the terminal | Command |
|---|---|---|---|---|---|
| Lit raycast, a flat wall filling the view, one thread | 120×80 | 1.9 ms | 0 | | `go test ./internal/render -bench='^BenchmarkWallFrame$' -benchmem -run='^$'` |
| Lit raycast, the generated world from spawn, one thread | 120×80 | 2.8 ms | 0 | | `go test ./internal/game -bench='Frame/120x80px/serial' -benchmem -run='^$'` |
| The same, 16 workers | 120×80 | 0.48 ms | 0 | | `go test ./internal/game -bench='Frame/120x80px/parallel' -benchmem -run='^$'` |
| Lit raycast, the generated world from spawn, one thread | 240×134 | 9.6 ms | 0 | | `go test ./internal/game -bench='Frame/240x134px/serial' -benchmem -run='^$'` |
| The same, 16 workers | 240×134 | 1.5 ms | 0 | | `go test ./internal/game -bench='Frame/240x134px/parallel' -benchmem -run='^$'` |
| Whole frame, still view, cellar's encoder, half-blocks | 120×80 | 0.54 ms | 0 | 0 B | `go test ./internal/game -bench='RenderFull/ansi/idle/120x80px' -benchmem -run='^$'` |
| Whole frame, turning one step a frame, cellar's encoder, half-blocks | 120×80 | 0.64 ms | 0 | about 38 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/120x80px' -benchmem -run='^$'` |
| Whole frame, still view, through tcell, half-blocks | 120×80 | 0.64 ms | 1 | 28 B | `go test ./internal/game -bench='RenderFull/tcell/idle' -benchmem -run='^$'` |
| Whole frame, turning, through tcell, half-blocks | 120×80 | 1.9 ms | about 18,500 | about 61 KB | `go test ./internal/game -bench='RenderFull/tcell/turning' -benchmem -run='^$'` |
| Whole frame, turning, cellar's encoder, octants, 120×40 cells | 240×160 | 1.8 ms | 0 | about 43 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/240x160px' -benchmem -run='^$'` |
| Whole frame, turning, half-blocks, full screen (430×90 cells) | 430×180 | 4.0 ms | 0 | about 222 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/430x180px' -benchmem -run='^$'` |
| Whole frame, still view, octants, full screen | 860×360 | 12.3 ms | 0 | 0 B | `go test ./internal/game -bench='RenderFull/ansi/idle/860x360px$' -benchmem -run='^$'` |
| Whole frame, turning, octants, full screen | 860×360 | 12.3 ms | 0 | about 242 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/860x360px$' -benchmem -run='^$'` |
| The same, scene rendered at 3/4 and scaled up | 860×360 | 8.3 ms | 0 | about 240 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/860x360px@75%' -benchmem -run='^$'` |
| The same, scene rendered at 1/2 and scaled up | 860×360 | 5.1 ms | 0 | about 222 KB | `go test ./internal/game -bench='RenderFull/ansi/turning/860x360px@50%' -benchmem -run='^$'` |

"Whole frame" is everything the game loop does to draw: the raycast on the worker pool,
meshes, the selection outline, the HUD, fitting each octant cell to two colours, and the
presenter writing to the terminal. It writes into a fake terminal that counts bytes
(`internal/game/measure_test.go`), so the terminal's own drawing time isn't in it. A
still view is still rendered every frame; only its output is skipped, which is why the
still and turning octant rows take the same time. Every row fits in the 33 ms that a
30 FPS tick allows. cellar's encoder is the default on a true-colour terminal; elsewhere tcell
draws and maps the colours down (`-present ansi|tcell` overrides the choice).

## Quick start

```bash
git clone https://github.com/tyler-void/cellar.git
cd cellar
go run .          # or: make run, or make build && ./cellar
make play         # the browser version, on http://localhost:8080/
```

You need Go 1.24 or newer and a truecolor terminal. It is tested in
[kitty](https://sw.kovidgoyal.net/kitty/). Any terminal that sets `COLORTERM=truecolor`
should work. Other terminals get the nearest palette colours. The HUD uses your
terminal theme's colours.

Flags: `-glyph auto|half|octant` (default: ask the terminal; octants for kitty 0.40.0 or
newer), `-scale auto|1|0.75|0.5` (default: lower the render scale when frames run long),
`-present ansi|tcell` picks the output path (default: cellar's own encoder
on a true-colour terminal, tcell otherwise, which also handles 256-colour terminals), and `-tol N` lets the encoder skip a cell while
every colour channel is within N of what the terminal shows (default 0, lossless).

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
| `O` | half-blocks or octants |
| `I` | info line: cells, glyph, pixels, scale, ms per frame |
| `Esc` / `Ctrl+C` | quit |

## Development

```bash
make test     # all tests; none of them need a terminal
make bench    # the benchmarks in the Performance table
make vet      # go vet
make fmt      # gofmt
make web      # the browser build in web/dist (GOOS=js GOARCH=wasm)
```

The tests cover vector maths, DDA traversal, world edits, the camera, input mapping,
occlusion between the raycaster and the rasterizer, physics (resting, sliding, jumping,
hitting your head, getting unstuck, world bounds), lighting (shadows, sun direction,
AO, identical output across runs) and mesh shading. Three of them are gates for the
output path: a whole frame through cellar's encoder must allocate nothing, its bytes must decode to
exactly the framebuffer over a 200-frame path with edits, HUD toggles and a resize,
and the parallel raycast must equal the serial one. CI runs them, runs the renderer
under the race detector, and prints the benchmarks.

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
