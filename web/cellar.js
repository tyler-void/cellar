// cellar's page for the browser build (spec 003 FR-15, FR-16).
//
// The Go program is the same tcell program as in a terminal; tcell's web
// screen (wscreen.go) calls the functions below by name (resize, clearScreen,
// drawCell, show, showCursor, setCursorStyle, beep, setTitle), and this page
// calls back the ones it registers (onKeyEvent, onFocus). It replaces tcell's
// own tcell.js (Apache-2.0, The TCell Authors), keeping that API:
//
// - It draws on a <canvas>, every cell a whole number of device pixels, block
//   characters as filled rectangles. tcell.js lays out text spans, and with a
//   monospace font whose advance is not a whole number of pixels the cell
//   edges fall between pixels and show as thin vertical ticks.
// - Keys go to the game only while the canvas has focus (tcell.js listens on
//   the whole document). Esc releases focus instead of quitting, and Ctrl,
//   Alt and Meta shortcuts stay with the browser. Movement and look keys are
//   held: sent at the game's 30 Hz while down, several at once (D-015).
// - The game runs only while it has focus, is in view and its tab is visible;
//   otherwise the page tells it so and it pauses (D-014).
// - Nothing loads until the visitor clicks; touch-only devices get the video.
"use strict";

// The demo video for touch-only devices. GitHub's attachment URL only plays
// inside github.com, so the page looks for cellar.mp4 beside it (make web
// copies media-src/cellar.mp4 when it exists; a published bundle needs it
// placed there) and otherwise links to the video in the README.
const VIDEO = "cellar.mp4";
const README_VIDEO = "https://github.com/tyler-void/cellar#readme";

const stage = document.getElementById("stage");
const canvas = document.getElementById("screen");
const ctx = canvas.getContext("2d", { alpha: false });
const start = document.getElementById("start");
const label = document.getElementById("label");
const paused = document.getElementById("paused");
const video = document.getElementById("video");

let cols = 120;
let rows = 40;
let glyphMode = "half"; // the Go side calls setGlyphMode when O switches
let cell = 8; // device pixels per cell across; a cell is cell x 2*cell
let fg = [], bg = [], ch = [], bold = [];

// Timings and frame rate for the measurements (spec 003 AC-6).
const stats = { clickAt: 0, wasmMs: 0, firstFrameMs: 0, frames: 0, fps: 0, wasmBytes: 0 };
window.cellarStats = stats;
// For tests: what each cell holds, and the device pixels per cell.
window.cellarCells = () => ({ cols, rows, cell, ch, fg, bg });
let windowStart = 0, windowFrames = 0;

function hex(n) { return "#" + (n >>> 0).toString(16).padStart(6, "0"); }

// layout picks the largest cell that fits the window in whole device pixels,
// the same in both glyph modes, so switching to octants never shrinks the
// view. The stage is placed on whole device pixels too, so no cell straddles
// a pixel edge.
function layout() {
  const dpr = window.devicePixelRatio || 1;
  const fit = Math.min(window.innerWidth / cols, window.innerHeight / (rows * 2)) * dpr;
  cell = Math.max(1, Math.floor(fit));
  canvas.width = cols * cell;
  canvas.height = rows * 2 * cell;
  const w = canvas.width / dpr, h = canvas.height / dpr;
  canvas.style.width = w + "px";
  canvas.style.height = h + "px";
  stage.style.left = snap(((window.innerWidth - w) / 2) * dpr, dpr) + "px";
  stage.style.top = snap(((window.innerHeight - h) / 2) * dpr, dpr) + "px";
  for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) paint(x, y);
}

// snap turns a position in device pixels into CSS pixels that land exactly
// on a device pixel. Browsers keep layout positions in 1/64 CSS px, so at a
// scale factor like 1.5 a device pixel such as 31 (20.667 CSS px) is stored as
// 20.656 and the whole canvas is resampled. snap picks the nearest device
// pixel whose CSS position is a whole number of 1/64 px.
function snap(device, dpr) {
  const d0 = Math.max(0, Math.round(device));
  for (let k = 0; k <= 64; k++) {
    for (const d of [d0 - k, d0 + k]) {
      if (d < 0) continue;
      const units = (d * 64) / dpr;
      if (Math.abs(units - Math.round(units)) < 1e-6) return Math.round(units) / 64;
    }
  }
  return d0 / dpr;
}

function setGlyphMode(mode) {
  if (mode === glyphMode) return;
  glyphMode = mode;
  layout();
}

function resize(w, h) {
  cols = w; rows = h;
  const n = w * h;
  fg = new Array(n).fill("#e5e5e5");
  bg = new Array(n).fill("#000000");
  ch = new Array(n).fill(" ");
  bold = new Array(n).fill(false);
  layout();
}

function clearScreen(f, b) {
  const F = f >= 0 ? hex(f) : "#e5e5e5", B = b >= 0 ? hex(b) : "#000000";
  fg.fill(F); bg.fill(B); ch.fill(" "); bold.fill(false);
  ctx.fillStyle = B;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
}

function drawCell(x, y, s, f, b, attrs) {
  if (x < 0 || y < 0 || x >= cols || y >= rows) return;
  let F = hex(f), B = hex(b);
  if (attrs & (1 << 2)) { const t = F; F = B; B = t; } // reverse video
  const i = y * cols + x;
  fg[i] = F; bg[i] = B; ch[i] = s; bold[i] = (attrs & 1) !== 0;
  paint(x, y);
}

// paint draws cell (x, y) from the stored state.
function paint(x, y) {
  const i = y * cols + x, w = cell, h = 2 * cell, px = x * w, py = y * h;
  ctx.fillStyle = bg[i];
  ctx.fillRect(px, py, w, h);
  const s = ch[i];
  if (s === " " || s === "") return;
  ctx.fillStyle = fg[i];
  // Block characters are rectangles, never font glyphs. The half and full
  // blocks come first: the octant table holds them too, and drawn as 2x4
  // octants a cell of odd width splits at half a pixel and its edges blend.
  switch (s) {
    case "▀": ctx.fillRect(px, py, w, cell); return;
    case "▄": ctx.fillRect(px, py + cell, w, cell); return;
    case "█": ctx.fillRect(px, py, w, h); return;
  }
  const m = typeof octantMasks === "object" ? octantMasks[s] : undefined;
  if (m !== undefined) {
    // An octant cell splits at whole pixels, so its edges stay crisp at any
    // cell size: two columns (3 + 4 when the cell is 7 wide) and four rows
    // (3, 4, 3, 4 when it is 14 tall).
    const xs = [0, Math.floor(w / 2), w];
    const ys = [0, Math.round(h / 4), cell, cell + Math.round(h / 4), h];
    for (let k = 0; k < 8; k++) {
      if (!(m & (1 << k))) continue;
      const c = k % 2, r = k >> 1;
      ctx.fillRect(px + xs[c], py + ys[r], xs[c + 1] - xs[c], ys[r + 1] - ys[r]);
    }
    return;
  }
  const size = Math.max(6, Math.min(h * 0.82, w / 0.6));
  ctx.font = (bold[i] ? "bold " : "") + size + 'px "Menlo", "DejaVu Sans Mono", monospace';
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText(s, px + w / 2, py + h / 2 + h * 0.04);
}

function show() {
  const now = performance.now();
  if (stats.frames === 0 && stats.clickAt) stats.firstFrameMs = now - stats.clickAt;
  stats.frames++;
  windowFrames++;
  if (now - windowStart >= 1000) {
    stats.fps = (windowFrames * 1000) / (now - windowStart);
    windowStart = now;
    windowFrames = 0;
  }
}

function showCursor() {}
function setCursorStyle() {}
function beep() {}
function setTitle(t) { document.title = t; }

// --- Running and pausing (D-014) ---------------------------------------
// The game runs only while the canvas has focus, is at least partly in view
// and its tab is visible. Whenever that changes, the page tells the game
// (tcell.EventFocus), which then stops its physics, raycast and drawing.

let started = false, focused = false, inView = true, active = false;
let sent = true; // what the game was last told; it starts running

function update() {
  active = started && focused && inView && !document.hidden;
  paused.hidden = active || !started;
  if (started && active !== sent && typeof onFocus === "function") {
    onFocus(active);
    sent = active;
  }
}

new IntersectionObserver((entries) => {
  inView = entries[entries.length - 1].isIntersecting;
  update();
}).observe(canvas);
document.addEventListener("visibilitychange", update);

// --- Keys (D-015) ---------------------------------------------------------
// Movement and look keys are held: while down, each is sent at the game's
// 30 Hz, several at once, so the player can walk and turn together. Other
// keys fire once per press. Keys reach the game only from the canvas.

const HELD = new Set(["w", "a", "s", "d", "c", " ", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"]);
const held = new Set();

function send(key) {
  if (active && typeof onKeyEvent === "function") onKeyEvent(key, false, false, false, false);
}

function keyName(e) { return e.key.length === 1 ? e.key.toLowerCase() : e.key; }

canvas.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    e.preventDefault();
    canvas.blur();
    return;
  }
  if (e.ctrlKey || e.altKey || e.metaKey) return; // browser shortcuts stay
  e.preventDefault(); // arrows and space must not scroll the page
  const k = keyName(e);
  if (HELD.has(k)) {
    if (!held.has(k)) { held.add(k); send(k); }
    return;
  }
  if (!e.repeat) send(e.key);
});
canvas.addEventListener("keyup", (e) => held.delete(keyName(e)));
setInterval(() => { for (const k of held) send(k); }, 1000 / 30);

canvas.addEventListener("focus", () => { focused = true; update(); });
canvas.addEventListener("blur", () => { focused = false; held.clear(); update(); });
paused.addEventListener("click", () => canvas.focus());

window.addEventListener("resize", layout);

// --- Loading ---------------------------------------------------------------

function loadScript(src) {
  return new Promise((ok, fail) => {
    const s = document.createElement("script");
    s.src = src;
    s.onload = ok;
    s.onerror = () => fail(new Error("could not load " + src));
    document.head.appendChild(s);
  });
}

async function play() {
  stats.clickAt = performance.now();
  windowStart = stats.clickAt;
  label.textContent = "Loading…";
  start.disabled = true;
  try {
    await loadScript("wasm_exec.js");
    const go = new Go();
    const resp = await fetch("cellar.wasm");
    const { instance } = await WebAssembly.instantiateStreaming(resp, go.importObject);
    stats.wasmMs = performance.now() - stats.clickAt;
    const entry = performance.getEntriesByName(new URL("cellar.wasm", location.href).href)[0];
    if (entry) stats.wasmBytes = entry.encodedBodySize || entry.transferSize || 0;
    start.hidden = true;
    started = true;
    canvas.focus();
    go.run(instance); // runs until the Go program first waits, then returns
    update(); // the Go side has registered onFocus by now
  } catch (err) {
    label.textContent = "Could not start: " + err.message;
    start.disabled = false;
  }
}

// Touch-only devices have no keyboard to play with: show the video instead.
if (window.matchMedia("(hover: none) and (pointer: coarse)").matches) {
  start.hidden = true;
  canvas.hidden = true;
  video.hidden = false;
  video.addEventListener("error", () => {
    const a = document.createElement("a");
    a.href = README_VIDEO;
    a.target = "_blank";
    a.rel = "noopener";
    a.textContent = "cellar needs a keyboard. Watch the video on GitHub";
    a.className = "fallback";
    video.replaceWith(a);
  }, { once: true });
  video.src = VIDEO;
} else {
  resize(cols, rows);
  start.addEventListener("click", play);
}
