// Live-reloading mermaid diagram viewer.
//
// Usage: go run mermaid-preview.go [-port 8844] [diagram.mmd]
//
// Serves the diagram at http://localhost:8844 and re-renders it in the
// browser within ~300ms of the file being saved. Stdlib only; the page
// loads mermaid.js from the jsdelivr CDN, so the browser needs internet.
//
// In the browser: drag to pan, wheel to zoom at the pointer, arrow keys to
// pan, + and - to zoom, 0 to fit the window, 1 for actual size. The zoom and
// position survive a re-render, so saving the file does not lose your place.
//
// Press s to show or hide the source panel, which displays the .mmd text
// side by side with the picture and follows the file as you edit it.
//
// The Export menu saves the diagram as SVG, PNG, JPG, or PDF. PDF goes
// through the browser print dialog, so pick "Save as PDF" as the printer;
// that keeps the output as vector graphics with selectable text. Ctrl+P
// does the same thing.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const page = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>Mermaid Preview &mdash; {{NAME}}</title>
<style>
  /* lets the browser draw checkboxes and drop-down lists to match */
  html { color-scheme: light dark; }
  html, body { height: 100%; }
  body { margin: 0; overflow: hidden; font-family: sans-serif;
         background: #fff; color: #111; }
  @media (prefers-color-scheme: dark) { body { background: #1e1e1e; color: #ddd; } }

  #app { display: flex; height: 100%; }

  #err { position: absolute; top: 0; left: 0; right: 0; z-index: 4; display: none;
         padding: 10px 16px; background: #b91c1c; color: #fff;
         white-space: pre-wrap; font-family: monospace; }
  #err.show { display: block; }

  #viewport { position: relative; flex: 1 1 auto; overflow: hidden;
              cursor: grab; touch-action: none; }
  #viewport.drag { cursor: grabbing; }
  #view { position: absolute; top: 0; left: 0; transform-origin: 0 0;
          will-change: transform; }
  #out svg { display: block; max-width: none !important; }

  /* ---- source panel ---- */
  #panel { flex: 0 0 440px; display: none; min-width: 0; background: #fff;
           flex-direction: column; border-right: 1px solid rgba(128,128,128,0.3); }
  body.src #panel { display: flex; }
  #panelhead { display: flex; align-items: center; gap: 8px; padding: 7px 10px;
               border-bottom: 1px solid rgba(128,128,128,0.25);
               font: 12px sans-serif; }
  #panelname { flex: 1; opacity: 0.75; overflow: hidden;
               text-overflow: ellipsis; white-space: nowrap; }
  #code { flex: 1; overflow: auto; display: flex;
          font: 12px/1.5 ui-monospace, "JetBrains Mono", Menlo, Consolas, monospace; }
  /* sticky so the numbers stay put when a long line scrolls sideways */
  #gutter { flex: 0 0 auto; padding: 10px 8px 10px 10px; text-align: right;
            position: sticky; left: 0; z-index: 1; background: #fff;
            user-select: none; opacity: 0.55;
            border-right: 1px solid rgba(128,128,128,0.2);
            font-variant-numeric: tabular-nums; }
  #text { flex: 1; padding: 10px 12px; white-space: pre; }
  #gutter div, #text div { min-height: 1.5em; }
  #text div:hover { background: rgba(128,128,128,0.12); }

  .t-cmt  { color: #6b7a89; font-style: italic; }
  .t-str  { color: #0a7d55; }
  .t-lbl  { color: #b26100; }
  .t-arr  { color: #b4318a; }
  .t-kw   { color: #2563eb; font-weight: 600; }
  @media (prefers-color-scheme: dark) {
    .t-cmt { color: #7f8c99; }
    .t-str { color: #6ecf9f; }
    .t-lbl { color: #e0a35c; }
    .t-arr { color: #e07ac2; }
    .t-kw  { color: #7aa7ff; }
    #panel, #gutter { background: #1e1e1e; }
  }

  #grip { flex: 0 0 5px; cursor: col-resize; background: transparent; display: none; }
  body.src #grip { display: block; }
  #grip:hover { background: rgba(128,128,128,0.35); }

  /* ---- toolbar ---- */
  #bar { position: absolute; top: 10px; right: 12px; z-index: 3;
         display: flex; gap: 4px; align-items: center; font: 12px sans-serif;
         opacity: 0.55; transition: opacity 0.15s; }
  #bar:hover, #bar.open { opacity: 1; }
  button, select { font: 12px sans-serif; color: inherit; cursor: pointer;
                   background: rgba(128,128,128,0.18);
                   border: 1px solid rgba(128,128,128,0.35);
                   border-radius: 4px; padding: 4px 9px; }
  button:hover { background: rgba(128,128,128,0.32); }
  /* the drop-down list is drawn by the browser, so it needs solid colours of
     its own — a see-through background leaves the open list unreadable */
  select, select option { background: #fff; color: #111; }
  @media (prefers-color-scheme: dark) {
    select, select option { background: #3a3a3a; color: #eee; }
  }
  button.on { background: rgba(128,128,128,0.42); }
  #zoom { min-width: 46px; text-align: center; opacity: 0.8;
          font-variant-numeric: tabular-nums; }
  #sep { width: 1px; height: 18px; background: rgba(128,128,128,0.4); margin: 0 3px; }

  #menuwrap { position: relative; }
  #menu { position: absolute; top: 28px; right: 0; display: none; z-index: 4;
          min-width: 210px; padding: 10px; border-radius: 6px;
          background: #fff; color: #111;
          border: 1px solid rgba(128,128,128,0.4);
          box-shadow: 0 8px 26px rgba(0,0,0,0.22); }
  @media (prefers-color-scheme: dark) { #menu { background: #2a2a2a; color: #ddd; } }
  #menu.show { display: block; }
  #menu label { display: flex; align-items: center; justify-content: space-between;
                gap: 10px; margin-bottom: 7px; }
  #menu select { padding: 3px 6px; }
  #menu hr { border: 0; border-top: 1px solid rgba(128,128,128,0.3); margin: 9px 0; }
  #menu .row { display: flex; gap: 6px; }
  #menu .row button { flex: 1; padding: 6px 0; }
  #menu .note { margin-top: 8px; font-size: 11px; opacity: 0.6; line-height: 1.4; }
  #status { margin-top: 8px; font-size: 11px; opacity: 0.85; min-height: 1.2em; }

  /* ---- offscreen render target + print target ---- */
  #hidden { position: absolute; left: -99999px; top: 0;
            width: 1px; height: 1px; overflow: hidden; }
  #print { display: none; }

  @media print {
    #bar, #panel, #grip, #viewport, #err, #hidden { display: none !important; }
    html, body { height: auto; overflow: visible; background: #fff; color: #000; }
    #app { display: block; }
    /* centre a wide, short diagram on the page instead of pinning it to the top */
    #print { display: flex; align-items: center; justify-content: center;
             min-height: 100vh; }
    #print svg { display: block; width: 100%; height: auto; max-width: 100%; }
  }
</style>
</head>
<body>
<div id="err"></div>

<div id="bar">
  <button id="zout" title="Zoom out (-)">&minus;</button>
  <span id="zoom">100%</span>
  <button id="zin" title="Zoom in (+)">+</button>
  <button id="zfit" title="Fit window (0)">Fit</button>
  <button id="zone" title="Actual size (1)">1:1</button>
  <span id="sep"></span>
  <button id="tsrc" title="Show or hide the source (s)">Source</button>
  <span id="menuwrap">
    <button id="texp" title="Save the diagram to a file">Export &#9662;</button>
    <div id="menu">
      <label>Colours
        <select id="etheme">
          <option value="light">Light</option>
          <option value="neutral">Neutral</option>
          <option value="dark">Dark</option>
          <option value="match">Match window</option>
        </select>
      </label>
      <label>Image size
        <select id="escale">
          <option value="1">1x</option>
          <option value="2" selected>2x</option>
          <option value="3">3x</option>
          <option value="4">4x</option>
        </select>
      </label>
      <label>Clear background
        <input type="checkbox" id="etrans">
      </label>
      <hr>
      <div class="row">
        <button id="esvg">SVG</button>
        <button id="epng">PNG</button>
        <button id="ejpg">JPG</button>
      </div>
      <div class="row" style="margin-top:6px">
        <button id="epdf">PDF</button>
      </div>
      <div class="note">PDF opens the print dialog &mdash; choose
        "Save as PDF". The text stays sharp at any size.</div>
      <div id="status"></div>
    </div>
  </span>
</div>

<div id="app">
  <div id="panel">
    <div id="panelhead">
      <span id="panelname">{{NAME}}</span>
      <button id="copy" title="Copy the source to the clipboard">Copy</button>
    </div>
    <div id="code"><div id="gutter"></div><div id="text"></div></div>
  </div>
  <div id="grip"></div>
  <div id="viewport">
    <div id="view"><div id="out"></div></div>
  </div>
</div>

<div id="hidden"></div>
<div id="print"></div>

<script type="module">
import mermaid from "https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs";
try {
  const elk = await import("https://cdn.jsdelivr.net/npm/@mermaid-js/layout-elk@0/+esm");
  mermaid.registerLayoutLoaders(elk.default);
} catch (e) {
  console.warn("ELK layout not available, falling back to dagre:", e);
}
const dark = matchMedia("(prefers-color-scheme: dark)").matches;
const baseConfig = { startOnLoad: false, theme: dark ? "dark" : "default" };
mermaid.initialize(baseConfig);
// exportSvg swaps the global mermaid config for a moment; hold off the live
// re-render while it does, so a file save mid-export cannot pick it up.
let exporting = false;

const NAME = "{{NAME}}";
const BASE = NAME.replace(/\.[^.]+$/, "") || "diagram";

const viewport = document.getElementById("viewport");
const view = document.getElementById("view");
const out = document.getElementById("out");
const err = document.getElementById("err");
const hidden = document.getElementById("hidden");
const printBox = document.getElementById("print");
const zoomLabel = document.getElementById("zoom");
const menu = document.getElementById("menu");
const bar = document.getElementById("bar");
const status = document.getElementById("status");
let n = 0, x = 0, y = 0, k = 1, fitted = false, size = { w: 0, h: 0 };
let source = "";

const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));

function apply() {
  view.style.transform = "translate(" + x + "px," + y + "px) scale(" + k + ")";
  zoomLabel.textContent = Math.round(k * 100) + "%";
}

// Zoom by factor f, holding the point (mx,my) — in viewport pixels — still.
function zoomAt(f, mx, my) {
  const nk = clamp(k * f, 0.05, 20);
  x = mx - (mx - x) * (nk / k);
  y = my - (my - y) * (nk / k);
  k = nk;
  apply();
}

function zoomCenter(f) {
  const r = viewport.getBoundingClientRect();
  zoomAt(f, r.width / 2, r.height / 2);
}

function fit() {
  if (!size.w || !size.h) return;
  const r = viewport.getBoundingClientRect();
  const pad = 24;
  k = clamp(Math.min((r.width - pad * 2) / size.w, (r.height - pad * 2) / size.h), 0.05, 20);
  x = (r.width - size.w * k) / 2;
  y = (r.height - size.h * k) / 2;
  apply();
}

function actualSize() {
  const r = viewport.getBoundingClientRect();
  k = 1;
  x = (r.width - size.w) / 2;
  y = (r.height - size.h) / 2;
  apply();
}

// Mermaid ships the svg with a max-width that fights zooming. Pin it to its
// own viewBox instead so the wrapper transform is the only thing scaling it.
function measure() {
  const svg = out.querySelector("svg");
  if (!svg) return { w: 0, h: 0 };
  svg.style.maxWidth = "none";
  const d = dims(svg);
  svg.setAttribute("width", d.w);
  svg.setAttribute("height", d.h);
  return { w: d.w, h: d.h };
}

function dims(svg) {
  const vb = (svg.getAttribute("viewBox") || "").trim().split(/[ ,]+/).map(Number);
  if (vb.length === 4 && vb[2] > 0 && vb[3] > 0) {
    return { x: vb[0], y: vb[1], w: vb[2], h: vb[3] };
  }
  try {
    const b = svg.getBBox();
    return { x: b.x, y: b.y, w: b.width, h: b.height };
  } catch (e) {
    return { x: 0, y: 0, w: 0, h: 0 };
  }
}

/* ------------------------------------------------------------------ *
 * source panel
 * ------------------------------------------------------------------ */

const gutter = document.getElementById("gutter");
const textBox = document.getElementById("text");

const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

// Ordered longest-first: comment, quoted string, bracketed node label,
// piped edge label, arrow, keyword. Labels are matched before arrows so a
// <br/> inside a label is never mistaken for one.
const TOK = new RegExp([
  "(%%.*$)",
  "(\"(?:[^\"\\\\]|\\\\.)*\")",
  "(\\[\\[[^\\]]*\\]\\]|\\[\\([^)]*\\)\\]|\\(\\([^)]*\\)\\)|\\{\\{[^}]*\\}\\}" +
    "|\\[[^\\]]*\\]|\\([^)]*\\)|\\{[^}]*\\})",
  "(\\|[^|]*\\|)",
  "(<?[-=.]{2,}[->ox]?)",
  "\\b(flowchart|graph|subgraph|end|direction|classDef|class|style|linkStyle|click" +
    "|sequenceDiagram|classDiagram|stateDiagram-v2|stateDiagram|erDiagram|journey" +
    "|gantt|pie|mindmap|timeline|gitGraph|quadrantChart|block-beta)\\b",
].join("|"), "g");

const CLASSES = ["t-cmt", "t-str", "t-lbl", "t-lbl", "t-arr", "t-kw"];

function highlight(line) {
  let html = "", at = 0, m;
  TOK.lastIndex = 0;
  while ((m = TOK.exec(line)) !== null) {
    if (m.index > at) html += esc(line.slice(at, m.index));
    let cls = "";
    for (let i = 1; i <= CLASSES.length; i++) {
      if (m[i] !== undefined) { cls = CLASSES[i - 1]; break; }
    }
    html += '<span class="' + cls + '">' + esc(m[0]) + "</span>";
    at = m.index + m[0].length;
    if (m[0].length === 0) TOK.lastIndex++;
  }
  html += esc(line.slice(at));
  return html;
}

function paintSource(txt) {
  const lines = txt.replace(/\n$/, "").split("\n");
  gutter.innerHTML = lines.map((_, i) => "<div>" + (i + 1) + "</div>").join("");
  textBox.innerHTML = lines.map((l) => "<div>" + (highlight(l) || "&nbsp;") + "</div>").join("");
}

document.getElementById("copy").onclick = async (e) => {
  try {
    await navigator.clipboard.writeText(source);
    e.target.textContent = "Copied";
  } catch (_) {
    e.target.textContent = "Blocked";
  }
  setTimeout(() => { e.target.textContent = "Copy"; }, 1200);
};

const srcBtn = document.getElementById("tsrc");
function toggleSource() {
  document.body.classList.toggle("src");
  srcBtn.classList.toggle("on", document.body.classList.contains("src"));
}
srcBtn.onclick = toggleSource;

// panel resize
const grip = document.getElementById("grip");
const panel = document.getElementById("panel");
let gripping = false;
grip.addEventListener("pointerdown", (e) => {
  gripping = true;
  grip.setPointerCapture(e.pointerId);
  e.preventDefault();
});
grip.addEventListener("pointermove", (e) => {
  if (!gripping) return;
  panel.style.flexBasis = clamp(e.clientX, 220, innerWidth - 260) + "px";
});
grip.addEventListener("pointerup", () => { gripping = false; });

/* ------------------------------------------------------------------ *
 * export
 * ------------------------------------------------------------------ */

const themeSel = document.getElementById("etheme");
const scaleSel = document.getElementById("escale");
const transBox = document.getElementById("etrans");

function say(msg) { status.textContent = msg; }

function chosenTheme() {
  const v = themeSel.value;
  if (v === "match") return dark ? "dark" : "default";
  if (v === "dark") return "dark";
  if (v === "neutral") return "neutral";
  return "default";
}

function bgFor(theme) { return theme === "dark" ? "#1e1e1e" : "#ffffff"; }

// Re-render off screen in the chosen colours with html labels turned off.
// Labels drawn as real SVG text survive the trip through a canvas and into a
// file; foreignObject labels are not reliable there. The settings go through
// initialize rather than an init directive, because a directive already at the
// top of the .mmd file would override a second one. Falls back to the
// on-screen picture if that render fails.
async function exportSvg(theme) {
  exporting = true;
  try {
    mermaid.initialize({
      startOnLoad: false, theme: theme,
      flowchart: { htmlLabels: false },
      class: { htmlLabels: false },
    });
    const { svg } = await mermaid.render("e" + (++n), source);
    hidden.innerHTML = svg;
    const el = hidden.querySelector("svg");
    if (el) {
      if (el.querySelector("foreignObject")) {
        console.warn("some labels are still html; they may not survive export");
      }
      return el;
    }
  } catch (e) {
    console.warn("export render failed, using the on-screen diagram:", e);
  } finally {
    mermaid.initialize(baseConfig);
    exporting = false;
  }
  return out.querySelector("svg");
}

function serialize(svg, bg) {
  const c = svg.cloneNode(true);
  const d = dims(svg);
  c.setAttribute("xmlns", "http://www.w3.org/2000/svg");
  c.setAttribute("xmlns:xlink", "http://www.w3.org/1999/xlink");
  c.setAttribute("viewBox", d.x + " " + d.y + " " + d.w + " " + d.h);
  c.setAttribute("width", d.w);
  c.setAttribute("height", d.h);
  c.style.maxWidth = "none";
  if (bg) {
    const r = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    r.setAttribute("x", d.x);
    r.setAttribute("y", d.y);
    r.setAttribute("width", d.w);
    r.setAttribute("height", d.h);
    r.setAttribute("fill", bg);
    c.insertBefore(r, c.firstChild);
  }
  return {
    text: '<?xml version="1.0" encoding="UTF-8"?>\n' + new XMLSerializer().serializeToString(c),
    w: d.w, h: d.h,
  };
}

function save(blob, ext) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = BASE + "." + ext;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 5000);
  say("Saved " + BASE + "." + ext);
}

async function saveSvg() {
  say("Rendering...");
  const theme = chosenTheme();
  const svg = await exportSvg(theme);
  if (!svg) return say("Nothing to export yet.");
  const s = serialize(svg, transBox.checked ? null : bgFor(theme));
  save(new Blob([s.text], { type: "image/svg+xml;charset=utf-8" }), "svg");
}

async function saveRaster(mime, ext) {
  say("Rendering...");
  const theme = chosenTheme();
  const svg = await exportSvg(theme);
  if (!svg) return say("Nothing to export yet.");
  // JPG has no clear background, so it always gets a solid one.
  const clear = transBox.checked && mime === "image/png";
  const bg = clear ? null : bgFor(theme);
  const s = serialize(svg, bg);
  if (!s.w || !s.h) return say("Could not measure the diagram.");

  let scale = Number(scaleSel.value) || 2;
  scale = Math.min(scale, 12000 / Math.max(s.w, s.h)); // stay inside canvas limits
  const cw = Math.max(1, Math.round(s.w * scale));
  const ch = Math.max(1, Math.round(s.h * scale));

  const img = new Image();
  try {
    await new Promise((res, rej) => {
      img.onload = res;
      img.onerror = () => rej(new Error("the browser could not draw the diagram"));
      img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(s.text);
    });
  } catch (e) {
    return say(e.message);
  }

  const cv = document.createElement("canvas");
  cv.width = cw; cv.height = ch;
  const ctx = cv.getContext("2d");
  if (bg) { ctx.fillStyle = bg; ctx.fillRect(0, 0, cw, ch); }
  ctx.drawImage(img, 0, 0, cw, ch);
  cv.toBlob((b) => {
    if (!b) return say("The image was too large to save.");
    save(b, ext);
  }, mime, 0.92);
}

// PDF goes through the print dialog. That keeps the output as vector
// graphics, so it stays sharp on a web page or in print at any size.
async function savePdf() {
  say("Preparing the page...");
  const theme = chosenTheme();
  const svg = await exportSvg(theme);
  if (!svg) return say("Nothing to export yet.");
  const s = serialize(svg, bgFor(theme));
  const holder = document.createElement("div");
  holder.innerHTML = s.text.replace(/^<\?xml[^>]*\?>\s*/, "");
  const el = holder.querySelector("svg");
  el.removeAttribute("width");
  el.removeAttribute("height");
  printBox.innerHTML = "";
  printBox.appendChild(el);

  const landscape = s.w >= s.h ? "landscape" : "portrait";
  let ps = document.getElementById("pagestyle");
  if (!ps) {
    ps = document.createElement("style");
    ps.id = "pagestyle";
    document.head.appendChild(ps);
  }
  ps.textContent = "@page { size: A4 " + landscape + "; margin: 8mm; }";

  menu.classList.remove("show");
  bar.classList.remove("open");
  say("");
  setTimeout(() => window.print(), 50);
}

addEventListener("afterprint", () => { printBox.innerHTML = ""; });

document.getElementById("esvg").onclick = saveSvg;
document.getElementById("epng").onclick = () => saveRaster("image/png", "png");
document.getElementById("ejpg").onclick = () => saveRaster("image/jpeg", "jpg");
document.getElementById("epdf").onclick = savePdf;

const expBtn = document.getElementById("texp");
expBtn.onclick = (e) => {
  e.stopPropagation();
  const open = menu.classList.toggle("show");
  bar.classList.toggle("open", open);
  if (open) say("");
};
menu.addEventListener("click", (e) => e.stopPropagation());
addEventListener("click", () => {
  menu.classList.remove("show");
  bar.classList.remove("open");
});

/* ------------------------------------------------------------------ *
 * render loop
 * ------------------------------------------------------------------ */

async function render() {
  while (exporting) await new Promise((r) => setTimeout(r, 100));
  const txt = await (await fetch("/src?ts=" + Date.now())).text();
  source = txt;
  paintSource(txt);
  const id = "d" + (++n);
  try {
    const { svg } = await mermaid.render(id, txt);
    out.innerHTML = svg;
    size = measure();
    err.textContent = "";
    err.classList.remove("show");
    if (!fitted) { fitted = true; fit(); }
  } catch (e) {
    // keep the last good diagram on screen, show the error above it
    document.getElementById(id)?.remove();
    err.textContent = e.message || String(e);
    err.classList.add("show");
  }
}

viewport.addEventListener("wheel", (e) => {
  e.preventDefault();
  const r = viewport.getBoundingClientRect();
  zoomAt(Math.exp(-e.deltaY * 0.0015), e.clientX - r.left, e.clientY - r.top);
}, { passive: false });

let dragging = false, px = 0, py = 0;
viewport.addEventListener("pointerdown", (e) => {
  dragging = true;
  px = e.clientX; py = e.clientY;
  viewport.classList.add("drag");
  viewport.setPointerCapture(e.pointerId);
});
viewport.addEventListener("pointermove", (e) => {
  if (!dragging) return;
  x += e.clientX - px; y += e.clientY - py;
  px = e.clientX; py = e.clientY;
  apply();
});
function endDrag(e) {
  if (!dragging) return;
  dragging = false;
  viewport.classList.remove("drag");
  try { viewport.releasePointerCapture(e.pointerId); } catch (_) {}
}
viewport.addEventListener("pointerup", endDrag);
viewport.addEventListener("pointercancel", endDrag);
viewport.addEventListener("dblclick", fit);

document.getElementById("zin").onclick = () => zoomCenter(1.25);
document.getElementById("zout").onclick = () => zoomCenter(0.8);
document.getElementById("zfit").onclick = fit;
document.getElementById("zone").onclick = actualSize;

addEventListener("keydown", (e) => {
  if (e.ctrlKey && (e.key === "p" || e.key === "P")) {
    e.preventDefault();
    savePdf();
    return;
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  const step = e.shiftKey ? 200 : 60;
  switch (e.key) {
    case "+": case "=": zoomCenter(1.25); break;
    case "-": case "_": zoomCenter(0.8); break;
    case "0": fit(); break;
    case "1": actualSize(); break;
    case "s": case "S": toggleSource(); break;
    case "ArrowLeft":  x += step; apply(); break;
    case "ArrowRight": x -= step; apply(); break;
    case "ArrowUp":    y += step; apply(); break;
    case "ArrowDown":  y -= step; apply(); break;
    default: return;
  }
  e.preventDefault();
});

apply();
render();
const es = new EventSource("/events");
es.onmessage = render;
es.onerror = () => setTimeout(render, 1000); // catch up after server restarts
</script>
</body>
</html>`

func mtime(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// escape keeps a stray quote or angle bracket in the file name from
// breaking out of the html attribute or the javascript string it lands in.
func escape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;",
		"\\", "&#92;",
	)
	return r.Replace(s)
}

func main() {
	port := flag.Int("port", 8844, "port to listen on")
	flag.Parse()

	file := "diagram.mmd"
	if flag.NArg() > 0 {
		file = flag.Arg(0)
	}
	if _, err := os.Stat(file); err != nil {
		log.Fatalf("cannot read %s: %v", file, err)
	}

	html := strings.ReplaceAll(page, "{{NAME}}", escape(filepath.Base(file)))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, html)
	})

	http.HandleFunc("/src", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		data, err := os.ReadFile(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write(data)
	})

	http.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")

		last := mtime(file)
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
				if m := mtime(file); !m.Equal(last) {
					last = m
					fmt.Fprint(w, "data: changed\n\n")
					fl.Flush()
				}
			}
		}
	})

	addr := fmt.Sprintf("localhost:%d", *port)
	log.Printf("watching %s — open http://%s", file, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
