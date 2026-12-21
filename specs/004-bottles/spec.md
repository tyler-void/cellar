# cellar: spec 004 (Navier–Stokes in the voxel world)

Status: READY after spec 003 P2 · created 2026-12-21 · amended 2026-12-21 (§11), **re-scoped the same day (§12: a showpiece, not a game). §12 wins where they differ** · G-0 closed 2026-12-21 (D-001, §12.5)
Roles: Tyler decides · Claude Code CLI implements · Project Claude sessions research and audit
In the repo this is `specs/004-bottles/`. Append-only. Evidence tags as in spec 003. *Sandbox* = 2-core Xeon 2.3 GHz.

## 1. Vision

Two things nobody expects from a terminal block game:

1. **Singularity.** Press a key and a glowing vortex tightens, spins faster and collapses to a point: a playable picture of the 2026 Navier–Stokes blow-up claims.
2. **Living air.** Real 3D fluid on the same grid as the blocks. Light a fire in a house and it fills with smoke; break a hole in the roof and the smoke finds it. Nobody scripts that: a broken block changes the boundary condition.

## 2. What may be claimed (binding for README, CV and posts)

| Allowed | Not allowed |
|---|---|
| "Visualises the kinematic model of the blow-up core given in arXiv:2612.09131" | "Simulates the Navier–Stokes singularity", "solves Navier–Stokes blow-up" |
| "The proofs are claims awaiting independent verification" (re-check the status on release day) | "Navier–Stokes has been solved" |
| "Real-time 3D lattice Boltzmann, checked against the Taylor–Green solution" | "State of the art", "SOTA", "first ever" |
| "Moment-based collision after HOME-LBM (SIGGRAPH Asia 2023)", once T-1 confirms the formulas match | "Implements HOME-LBM" before T-1 |

*Rationale:* the paper says the model field is **not** a solution of the forced equations, and a 1-block grid cannot resolve a singularity at all. The honest version is still the best line in the project: *the maths goes to infinity, the grid gives up at one block, and the HUD tells you when.*

## 3. Requirements

### Part A. Singularity (closed form, cheap, runs in the browser)
- **FR-1** Velocity field with τ = remaining time, R = r/(L·τ^½), Z = z/(L·τ^(½−h)), G = exp(−(R²+Z²)), h = 0.008:
  `u_r = τ^(−½)·R·Z·G`, `u_θ = τ^(−½−h)·R·G`, `u_z = τ^(−½−h)·(1−R²)·G`.
- **FR-2** ~2,600 tracer particles moved by that field in fixed arrays, drawn into the shared colour + depth buffer as additive glow with a short trail. Blocks occlude them.
- **FR-3** The world dims while it runs. Particles that leave the core respawn at its edge.
- **FR-4** HUD line: τ, peak speed, core radius in blocks. When the core radius falls below 1 block it switches to `RESOLUTION LOST`, holds, then resets.
- **FR-5** Starts on a key at the aimed block. Deterministic: same seed, same frames, so the recording scripts can replay it.

### Part B. Living air
- **FR-6 Solver.** D3Q19 lattice Boltzmann in `float32`, one lattice cell per block, 64×32×64, one step per tick. Bounce-back at solid blocks and the ground, open boundaries elsewhere with an ambient wind setting. New package `internal/fluid`, importing `world` and `geom` only.
- **FR-7 Collision** rebuilt from density, velocity and second moments with third-order terms. Plain BGK stays in the tests for comparison.
- **FR-8 Block edits** flip solid flags at once. A cell that becomes air starts at local equilibrium from its neighbours, not from stale values.
- **FR-9 Smoke** is a scalar carried by a MacCormack step with a min/max limiter. Its density pushes the air up. *Rationale:* plain semi-Lagrangian smeared everything within a few blocks in the spike.
- **FR-10 Smoke rendering** inside the existing DDA: the ray already visits every air cell, so accumulate density there instead of walking twice.
- **FR-11 A fire block** as a heat and smoke source.
- **FR-12 Stability guard.** If any speed passes 0.3 lattice units or a NaN appears, reset the air and show it in the HUD. Never crash, never hide it.
- **FR-13** 0 allocations per frame with the fluid on; spec 003's gate covers it.

### Part C. Stretch: CFD goggles
- **FR-14** A horizontal slice at eye height coloured by vorticity (red/blue), with blocks above it cut away.

## 4. Physics tests (CI)
- **PT-1** Taylor–Green decay after one half-life: relative L2 error ≤ 4% at N=16, ≤ 1% at N=32, falling ~4× per doubling.
- **PT-2** Mass drift ≤ 0.1% over 1,000 steps in a sealed box.
- **PT-3** Stack effect: with a door open, breaking the roof raises outflow through the hole above a set threshold; with no fire it stays near zero.
- **PT-4** Part A field: numerical divergence ≤ 1e-6 at 1,000 random points.
- **PT-5** (Part C) Vortex shedding behind a square pillar in a quasi-2D tunnel: Strouhal number within a published range for that Reynolds number and blockage. T-2 finds the range first.

## 5. Budget (33 ms per tick)
| Item | Sandbox | Note |
|---|---|---|
| Raycast 240×134 px | 10.1 ms, 1 thread | spec 003 FR-13 parallelises it |
| LBM step, moment collision | 16.9 ms on 1 thread, 10.1 ms on 2 | parallel by z-slab |
| Smoke advection (MacCormack) | 2.5–5 ms on 2 threads | |
| Smoke march, separate pass | ~9 ms at 120×80 px, 1 thread | FR-10 should remove most of it; GUESS |

In the browser everything runs on one thread, so Part B is off there by default. **Part A is the web demo.**

## 6. Tasks before code
- **T-1** Read the HOME-LBM paper (E-6) and check FR-7's formulas against it, term by term. Note differences in `research.md`.
- **T-2** Find a published Strouhal range for square cylinders at Re 100–200 with ~12% blockage.
- **T-3** Re-check the status of both blow-up claims and quote it with a date.
- **T-4** Re-run the budget table on Tyler's machine.

## 7. Gate G-0 (Tyler)
Pick the scope. Recommended: **A first, then B, C only if both land.** A is small, looks the best and is topical now. B is the engineering depth an interviewer can dig into.

## 8. Acceptance criteria
- **AC-1** A stranger understands the singularity demo from a 10-second clip with no caption.
- **AC-2** PT-1 to PT-4 pass in CI.
- **AC-3** 30 ticks/s at 240×134 px with fire, smoke and an open roof on Tyler's machine.
- **AC-4** Part A holds ≥ 25 frames/s in the browser at 120×40.
- **AC-5** README and CV text pass §2 line by line.
- **AC-6** Tyler can explain, without notes: why bounce-back makes a wall, what the relaxation rate does to viscosity, why the grid cannot follow the singularity.

## 9. Evidence (2026-12-21)
- **E-1** arXiv:2612.09131, §5.4 (formulas; "not a solution"), acknowledgments (no independent human validation, Clay still lists the problem as unsolved). VERIFIED (via fetched text)
- **E-2** OpenAI, 8 Sep 2026: blow-up with a smooth external force. Alpöge and Buckmaster, 20 Nov 2026: a claim with no force; its numerical certificate was not public when E-1 was written. https://github.com/tristanbuckmaster/navier-stokes. VERIFIED (as claims)
- **E-3** Hand check: the FR-1 field is exactly divergence-free. Numerically −1.3e-11 at one point. VERIFIED
- **E-4** Spike of Part A in a scratch copy of cellar at 120×80 px: 210 frames, core radius 7.0 → 0.8 blocks or less. The look works. VERIFIED
- **E-5** Spike of Part B: Taylor–Green error 3.10% / 0.78% / 0.20% at N = 16 / 32 / 64 with BGK. Smoke filled a sealed house; with a door open, it rose out of a hole broken in the roof, but thin and pale against the sky. VERIFIED
- **E-6** HOME-LBM, SIGGRAPH Asia 2023: https://geometry.caltech.edu/pubs/LWPG+23.pdf. Follow-up with 4.3× speedup on GPU: arXiv:2602.05295. VERIFIED (abstracts only)
- **E-7** Quasi-2D tunnel, 9,000 steps: at Re 108 all three operators shed (St 0.175–0.177). At Re 270 the third-order version stayed clean (St 0.193), the second-order one blew up at step 2,083, and BGK gave a noisy signal. At Re 1,080 all blew up. VERIFIED
- **E-8** In the full 3D world the wake behind a 6-block pillar only wobbles before it leaves the 64-block map, and a pillar with a free top does not shed. Part C needs a thinner pillar or a longer map. VERIFIED
- **E-9** Output cost of a moving vorticity slice with a still camera at 120×40: tcell 65 KB/frame, encoder 38.9 (lossless), 5.1 (tol 3). VERIFIED as byte counts
- **E-10** Prior art, one search: 2D fluids in a terminal exist in Go + tcell (esimov/ascii-fluid, null-enjoyer/terminal-fluid-simulation). None found that combines 3D flow with an editable voxel world. Absence is weak evidence, hence no "first" claim.

## 10. Backlog
- **B-1** Dream mode: a tiny world model trained on cellar's own frames. Open Dreamer already ships a Game ⟷ Dream toggle on Minecraft, on a cloud GPU; the angle here would be CPU-only at 120×80. Its own repo and spec.
- **B-2** Radiance cascades for noise-free bounce light.

## 11. Amendment 1 (2026-12-21): a reason to exist

Tyler: this is a game. Navier–Stokes, or anything else, needs a reason to be here ("lí do sinh"); the singularity should be a wand you throw, or a zone whose pull on blocks you can watch.

**11.1 Pillar.** *You are digging in the dark, and the air is the only thing that tells the truth.* Every part below reads or bends the same air. A part that does neither is cut.

**11.2 Wand (replaces FR-3 and FR-5; FR-1, FR-2, FR-4 stay).** Throw it, it opens where it lands.
- **FR-15** A block comes loose when the local speed beats its hardness. Speed grows like τ^(−½) while the radius shrinks like τ^½, so soft blocks go early and wide, hard ones late and close. That is the paper's field, not a script.
- **FR-16** Loose blocks fly with the field. One invented rule, documented as such: they cannot leave the shrinking core.
- **FR-17** When the core gets thinner than one block, the grid cannot follow (`RESOLUTION LOST`), so everything caught packs into **one block** you can carry. Nothing is deleted: the count in equals the count packed.
- **FR-18** Place the packed block and it unpacks where you stand, block for block, by replaying the recorded paths backwards.
- **Emergent rule, found in the spike, keep it:** with hard walls the wand fails when thrown into the middle of a room. By the time the flow beats stone, the core is narrower than the room. Throw it *at the wall*.
- *Why it earns its place:* moving a whole house as one block answers a real Minecraft chore, and mastering it means feeling the formula.

**11.3 Air (gives FR-6 to FR-12 their job).**
- **FR-19 Drafts are the map.** No minimap. Torch smoke leans toward a hidden passage. World generation makes some walls thin, with a real passage and an opening to the surface behind.
- **FR-20 Scent.** The player gives off a second scalar in the same air. Mobs climb its gradient, so standing downwind of them, sealing a door or lighting a fire all matter.
- The wand pulls smoke and scent too: a decoy.

**11.4 Mob, small neural net (Part D, own spec once Air works).** A creature made of blocks, grown from one seed cell by a neural cellular automaton. No health bar: you cut cells off, it grows back. It dies when the seed is gone. *Why a net:* regrowth from any wound is what these are trained for and what hand-written rules are bad at.

**11.5 Demoted.** Part C (CFD goggles) becomes a debug view. It fails the test: nobody plays differently because of it.

**11.6 Gate G-0, restated.** Recommended order: wand → drafts → scent → mob. Each one ships alone.

**11.7 Extra acceptance criteria**
- **AC-7** Swap test: replace the real simulation with a canned effect. If a player would act the same, the feature is cut.
- **AC-8** Someone new finds a hidden room from smoke alone, without being told how.
- **AC-9** Blocks caught = blocks packed = blocks unpacked, for 100 random throws.

**11.8 Evidence**
- **E-11** Wand spike at 120×80 px on a small house: 230 blocks torn, 230 packed. Widest radius by hardness: sand 7.1, wood 4.2, stone 3.6. With harder materials (wood 1.05, stone 1.45 instead of 0.72 and 0.93) the stone walls held and no stone came loose. VERIFIED (one scene; the look needed the FR-16 rule)
- **E-12** Draft test, one layout: flow toward the wall at the torch is −0.0010 with a solid wall, −0.0013 with a crack and a dead end, **+0.0093** with a crack and a real passage (cells/step; about 0.28 blocks/s). The far shaft had its own warm source, so worlds need a temperature difference. VERIFIED (numbers), GUESS (that players will notice it)
- **E-13** Cavers do this: "If it blows, it goes!" https://nckri.org/about-caves/cave-environment/. VERIFIED
- **E-14** 3D neural cellular automata grew Minecraft structures and regrew parts of simple machines: arXiv:2103.08737. VERIFIED (abstract). A creature that also walks, at a size that runs on a CPU: GUESS
- **E-15** Prior art for scent: Brogue uses scent maps; the Alder's Blood developers wrote that they left out localised wind effects. Scent on a real 3D flow is the difference. VERIFIED (as described by those pages)

## 12. Amendment 2 (2026-12-21): a showpiece

Tyler: cellar is not a game for the long run. It is open source, lives in a terminal and is limited, so the goal is to pack technology in until it is beautiful, with a great README and something to show on the portfolio. Playable mechanics are saved for MỰC.

**Withdrawn:** the pillar in §11.1, FR-19 and FR-20 (drafts as map, scent), §11.4 (mob), AC-7, AC-8. They are good ideas for another game.
**Kept:** the wand (FR-15 to FR-18), Part B's solver, the claims table in §2, every physics test.

### 12.1 Frame: a cellar of bottled phenomena (confirmed, D-001)
A cellar keeps bottles. Each bottle holds one real phenomenon. Pick one from the shelf, throw it, watch what comes out. One verb, no progression, no inventory. The world of blocks is there to be bent, burned and swallowed.

- **FR-21 One interface.** Every bottle is one package, `internal/bottles/<name>`, with a step, a draw into the shared colour + depth buffer, and a reset. Removing a bottle is deleting a folder.
- **FR-22 One card each**, shown in the README and on the HUD while it runs: name, one sentence, the paper or equation, what is real, what is invented, cost per frame.
- **FR-23 One clip each**, recorded by the existing scripts.

### 12.2 First four
| Bottle | What you see | Real part | State |
|---|---|---|---|
| Singularity | a vortex swallows a house and packs it into one block | the blow-up core's velocity field, arXiv:2612.09131 | spike done |
| Black hole | the block world bent into a ring around a shadow, with a glowing disk | light paths in Schwarzschild spacetime | spike done, far from real time |
| Smoke | fire fills a house; break the roof and it finds the hole | 3D lattice Boltzmann on the block grid | spike done, needs a better look |
| Chladni | sand jumps on a plate and settles into figures; change the note, the figure reforms | plate modes | not started |

**Black hole requirements**
- **FR-24** Each ray inside the hole's sphere of influence follows a = −(3/2)·r_s·h²·x/r⁵ (h = angular momentum per ray); outside it, the ordinary DDA. Each step casts into the block world, so blocks are lensed too. A rasteriser cannot do this by moving triangles; a raycaster only has to bend its rays.
- **FR-25** Test: the shadow's edge sits at an impact parameter of 2.598 r_s, within 1%.
- **FR-26** The card says what is invented: the disk's inner edge, its colours and its pattern.

### 12.3 Next on the shelf
From Tyler's Blackbody sheet: caustics, wave crests, chaotic pendulum ensemble, Hopf fibration, field lines. Add one only when the last one has its card and clip.

### 12.4 README and portfolio
- README opens with a 2×2 grid of clips, one line each. The engineering story (allocations, encoder, octants) comes after.
- Portfolio: choose a bottle, press play. Singularity first; it is the lightest.

### 12.5 Gate G-0, closed
- **D-001 (Tyler, 2026-12-21)** The frame is the cellar of bottled phenomena (12.1), with the four bottles in 12.2 as listed. This replaces the scope choices in §7 and §11.6.
- Order: Singularity → Black hole → Smoke → Chladni, each shipped alone, all after spec 003 P2.
- T-1 to T-4 (§6) still come before the code of the bottle that needs them.

### 12.6 Evidence
- **E-16** Black hole spike at 480×320 px (240×80 cells of octants): 222 ms per frame on 2 sandbox threads. Real time needs coarser steps, half-resolution bending or both; whether that is enough is a GUESS.
- **E-17** The spike's integrator puts the shadow's edge at 2.510 r_s, 3.4% low; with ten times finer steps 2.585 (exact: 2.598). VERIFIED
