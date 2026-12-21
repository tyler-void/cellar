// cellar's page for the browser build (spec 003 FR-15, FR-16).
//
// The Go program is the same tcell program as in a terminal; tcell's web
// screen (wscreen.go) calls the functions below by name (resize, clearScreen,
// drawCell, show, showCursor, setCursorStyle, beep, setTitle), and this page
// calls back the ones it registers (onKeyEvent, onFocus, ...). It replaces
// tcell's own tcell.js (Apache-2.0, The TCell Authors), keeping that API:
//
// - It draws on a <canvas>, every cell a whole number of device pixels, block
//   characters as filled rectangles. tcell.js lays out text spans, and with a
//   monospace font whose advance is not a whole number of pixels the cell
//   edges fall between pixels and show as thin vertical ticks.
// - Keys go to the game only while the canvas has focus (tcell.js listens on
//   the whole document). Esc releases focus instead of quitting, and Ctrl,
//   Alt and Meta shortcuts stay with the browser.
// - Nothing loads until the visitor clicks; touch-only devices get the video.
"use strict";

// The demo video for touch-only devices. GitHub's attachment URL only plays
// inside github.com, so the page looks for cellar.mp4 beside it (make web
// copies media-src/cellar.mp4 when it exists; a published bundle needs it
// placed there) and otherwise links to the video in the README.
const VIDEO = "cellar.mp4";
const README_VIDEO = "https://github.com/tyler-void/cellar#readme";

const canvas = document.getElementById("screen");
const ctx = canvas.getContext("2d", { alpha: false });
const start = document.getElementById("start");
const label = document.getElementById("label");
const paused = document.getElementById("paused");
const video = document.getElementById("video");

let cols = 120;
let rows = 40;
let cell = 8; // device pixels per cell, across; a cell is cell x 2*cell
let fg = [], bg = [], ch = [], bold = [];

// Timings and frame rate for the measurements (spec 003 AC-6).
const stats = { clickAt: 0, wasmMs: 0, firstFrameMs: 0, frames: 0, fps: 0, wasmBytes: 0 };
window.cellarStats = stats;
let windowStart = 0, windowFrames = 0;

function hex(n) { return "#" + (n >>> 0).toString(16).padStart(6, "0"); }

// layout picks the largest whole number of device pixels per cell that fits
// the window, so every cell edge falls on a pixel.
function layout() {
  const dpr = window.devicePixelRatio || 1;
  const css = Math.min(window.innerWidth / cols, window.innerHeight / (rows * 2));
  cell = Math.max(2, Math.floor(css * dpr / 2) * 2); // even: octants split it in two
  canvas.width = cols * cell;
  canvas.height = rows * 2 * cell;
  canvas.style.width = canvas.width / dpr + "px";
  canvas.style.height = canvas.height / dpr + "px";
  for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) paint(x, y);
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
  // Block characters are rectangles, never font glyphs: octants (2x4) when
  // the Go side gave the page its table, and the half and full blocks.
  const m = typeof octantMasks === "object" ? octantMasks[s] : undefined;
  if (m !== undefined) {
    const ow = w / 2, oh = h / 4;
    for (let k = 0; k < 8; k++) {
      if (m & (1 << k)) ctx.fillRect(px + (k % 2) * ow, py + (k >> 1) * oh, ow, oh);
    }
    return;
  }
  switch (s) {
    case "▀": ctx.fillRect(px, py, w, cell); return;
    case "▄": ctx.fillRect(px, py + cell, w, cell); return;
    case "█": ctx.fillRect(px, py, w, h); return;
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

// Keys reach the game only while the canvas has focus.
canvas.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    e.preventDefault();
    canvas.blur();
    return;
  }
  if (e.ctrlKey || e.altKey || e.metaKey) return; // browser shortcuts stay
  e.preventDefault(); // arrows and space must not scroll the page
  if (typeof onKeyEvent === "function") onKeyEvent(e.key, e.shiftKey, false, false, false);
});
canvas.addEventListener("focus", () => {
  paused.hidden = true;
  if (typeof onFocus === "function") onFocus(true);
});
canvas.addEventListener("blur", () => {
  if (stats.frames > 0) paused.hidden = false;
  if (typeof onFocus === "function") onFocus(false);
});
paused.addEventListener("click", () => canvas.focus());

window.addEventListener("resize", layout);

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
    canvas.focus();
    go.run(instance); // returns when the game ends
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
    a.textContent = "cellar needs a keyboard. Watch the video on GitHub";
    a.className = "fallback";
    video.replaceWith(a);
  }, { once: true });
  video.src = VIDEO;
} else {
  resize(cols, rows);
  start.addEventListener("click", play);
}
