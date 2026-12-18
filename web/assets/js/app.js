import * as THREE from "../vendor/three.module.min.js";

const HOT = new Set([
  "rapid_into_stock", "fixture_collision", "holder_collision", "shank_collision", "overtravel",
]);
const WARN_HOT = new Set(["excessive_deflection", "overload_force", "overload_power", "heavy_engagement", "chatter_risk"]);
const STOCK_COLOR = {
  "6061-T6": 0xb7c3ce,
  "1018": 0x9aa3ad,
  "304": 0xaeb8c4,
  "Ti-6Al-4V": 0x8d8984,
};

const el = {
  status: document.getElementById("status"),
  sample: document.getElementById("sample"),
  material: document.getElementById("material"),
  summary: document.getElementById("summary"),
  tools: document.getElementById("tools"),
  hint: document.getElementById("hint"),
  simulate: document.getElementById("simulate"),
  edit: document.getElementById("edit"),
  source: document.getElementById("source"),
  apply: document.getElementById("apply"),
  play: document.getElementById("play"),
  prev: document.getElementById("prev"),
  next: document.getElementById("next"),
  fault: document.getElementById("fault"),
  speed: document.getElementById("speed"),
  speedLabel: document.getElementById("speed-label"),
  scrub: document.getElementById("scrub"),
  scrubLabel: document.getElementById("scrub-label"),
  wire: document.getElementById("wire"),
  frame: document.getElementById("frame"),
  pill: document.getElementById("pill"),
  stats: document.getElementById("stats"),
  alerts: document.getElementById("alerts"),
  gcode: document.getElementById("gcode"),
  notes: document.getElementById("notes"),
  hud: document.getElementById("hud"),
  busy: document.getElementById("busy"),
  view: document.getElementById("view"),
  canvas: document.getElementById("c"),
};

const state = {
  samples: [],
  materials: [],
  request: null,
  sampleId: "bracket",
  result: null,
  t: 0,
  block: 0,
  painted: -2,
  playing: false,
  speed: 8,
  wire: false,
  fitted: "",
  frameObj: null,
  toolKey: "",
  lastTip: { x: 0, y: 0, z: 40 },
};

const scene = new THREE.Scene();
scene.background = new THREE.Color(0x121614);
const camera = new THREE.PerspectiveCamera(42, 1, 0.1, 8000);
const renderer = new THREE.WebGLRenderer({ canvas: el.canvas, antialias: true });
renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.75));
const hemi = new THREE.HemisphereLight(0xf4f7fb, 0x3a3328, 0.85);
const key = new THREE.DirectionalLight(0xffffff, 1.35);
key.position.set(80, -90, 160);
scene.add(hemi, key, key.target);
const stockMat = new THREE.MeshStandardMaterial({
  color: 0xb7c3ce,
  metalness: 0.32,
  roughness: 0.46,
  flatShading: true,
  side: THREE.DoubleSide,
  polygonOffset: true,
  polygonOffsetFactor: 1,
  polygonOffsetUnits: 1,
});
const stockMesh = new THREE.Mesh(new THREE.BufferGeometry(), stockMat);
const pathMat = new THREE.LineBasicMaterial({ vertexColors: true });
const pathLines = new THREE.LineSegments(new THREE.BufferGeometry(), pathMat);
const curMat = new THREE.LineBasicMaterial({ color: 0xfff6dc, depthTest: false, transparent: true, opacity: 0.95 });
const curLines = new THREE.LineSegments(new THREE.BufferGeometry(), curMat);
curLines.renderOrder = 2;
const fixtures = new THREE.Group();
const toolGroup = new THREE.Group();
scene.add(stockMesh, pathLines, curLines, fixtures, toolGroup);

const orbit = new Orbit(camera, el.canvas);
orbit.update();

el.sample.addEventListener("change", () => {
  loadSample(el.sample.value);
  runSim();
});
el.material.addEventListener("change", () => {
  if (!state.request) return;
  state.request.material = el.material.value;
  markDirty();
});
el.simulate.addEventListener("click", () => runSim());
el.edit.addEventListener("click", () => {
  const open = el.source.hidden;
  el.source.hidden = !open;
  el.apply.hidden = !open;
  if (open && state.request) el.source.value = state.request.gcode || "";
});
el.apply.addEventListener("click", () => {
  if (!state.request) return;
  state.request.gcode = el.source.value;
  el.source.hidden = true;
  el.apply.hidden = true;
  renderGcode();
  markDirty();
});
el.play.addEventListener("click", togglePlay);
el.prev.addEventListener("click", () => step(-1));
el.next.addEventListener("click", () => step(1));
el.fault.addEventListener("click", nextFault);
el.speed.addEventListener("input", () => {
  state.speed = Number(el.speed.value);
  el.speedLabel.textContent = state.speed + "×";
});
el.scrub.addEventListener("input", () => {
  if (!state.result) return;
  state.playing = false;
  el.play.textContent = "Play";
  const b = state.result.report.blocks[Number(el.scrub.value)];
  state.t = b ? b.t0 : 0;
  sync(true);
});
el.wire.addEventListener("click", () => {
  state.wire = !state.wire;
  stockMat.wireframe = state.wire;
  stockMat.needsUpdate = true;
  el.wire.textContent = state.wire ? "Shaded" : "Wireframe";
});
el.frame.addEventListener("click", () => fitCamera());
window.addEventListener("keydown", (e) => {
  const tag = document.activeElement && document.activeElement.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if (e.key === " ") {
    e.preventDefault();
    togglePlay();
  } else if (e.key === "ArrowRight") {
    e.preventDefault();
    step(1);
  } else if (e.key === "ArrowLeft") {
    e.preventDefault();
    step(-1);
  }
});
new ResizeObserver(() => resize()).observe(el.view);
resize();

let lastNow = performance.now();
function loop(now) {
  const dt = Math.min(0.05, (now - lastNow) / 1000);
  lastNow = now;
  if (state.playing && state.result) {
    const end = state.result.report.cycleTimeSec || 0;
    state.t += dt * state.speed;
    if (state.t >= end) {
      state.t = end;
      state.playing = false;
      el.play.textContent = "Play";
    }
    sync(false);
  }
  if (toolGroup.userData.spinner && state.playing) {
    toolGroup.userData.spinner.rotation.z += dt * 8;
  }
  renderer.render(scene, camera);
  requestAnimationFrame(loop);
}
requestAnimationFrame(loop);

boot();

async function boot() {
  try {
    await loadWasm();
    state.samples = JSON.parse(globalThis.cncsimSamples());
    state.materials = JSON.parse(globalThis.cncsimMaterials());
    fillSelect(el.sample, state.samples.map((s) => ({ value: s.id, label: s.name })));
    fillSelect(el.material, state.materials.map((m) => ({ value: m.id, label: m.name })));
    loadSample("bracket");
    await runSim();
  } catch (err) {
    el.status.textContent = "Verifier failed to start";
    el.hint.textContent = String(err && err.message ? err.message : err);
    el.hint.classList.add("bad");
  }
}

async function loadWasm() {
  if (typeof globalThis.Go !== "function") throw new Error("wasm_exec.js did not load");
  const go = new globalThis.Go();
  const url = new URL("../cncsim.wasm", import.meta.url);
  const resp = await fetch(url);
  if (!resp.ok) throw new Error("Could not load cncsim.wasm (" + resp.status + ")");
  const bytes = await resp.arrayBuffer();
  const compiled = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(compiled.instance);
  if (typeof globalThis.cncsimSimulate !== "function") throw new Error("Simulator did not register");
}

function fillSelect(node, options) {
  node.replaceChildren();
  for (const opt of options) {
    const o = document.createElement("option");
    o.value = opt.value;
    o.textContent = opt.label;
    node.append(o);
  }
}

function loadSample(id) {
  const sample = state.samples.find((s) => s.id === id) || state.samples[0];
  if (!sample) return;
  state.sampleId = sample.id;
  state.request = JSON.parse(JSON.stringify(sample.request));
  el.sample.value = sample.id;
  el.material.value = state.request.material || "6061-T6";
  el.summary.textContent = sample.summary || "";
  el.source.hidden = true;
  el.apply.hidden = true;
  el.hint.textContent = "";
  el.hint.classList.remove("bad");
  renderTools();
  renderGcode();
}

function renderTools() {
  el.tools.replaceChildren();
  for (const tool of state.request.tools || []) {
    const row = document.createElement("div");
    row.className = "tool";
    const name = document.createElement("div");
    name.className = "tool-name";
    name.textContent = "T" + tool.number + "  " + (tool.name || tool.kind || "tool");
    row.append(name);
    row.append(numField("Dia", tool.diameter, 0.1, (v) => { tool.diameter = v; }));
    row.append(numField("Flutes", tool.flutes, 1, (v) => { tool.flutes = Math.round(v); }));
    row.append(numField("Stick", tool.stickOut, 1, (v) => { tool.stickOut = v; }));
    el.tools.append(row);
  }
}

function numField(label, value, step, on) {
  const wrap = document.createElement("label");
  wrap.textContent = label;
  const input = document.createElement("input");
  input.type = "number";
  input.min = "0.2";
  input.step = String(step);
  input.value = String(value);
  input.addEventListener("change", () => {
    const n = Number(input.value);
    if (Number.isFinite(n) && n > 0) {
      on(n);
      markDirty();
    }
  });
  wrap.append(input);
  return wrap;
}

function markDirty() {
  el.hint.textContent = "Setup changed. Simulate to update the cut.";
  el.hint.classList.remove("bad");
}

async function runSim() {
  if (!state.request || typeof globalThis.cncsimSimulate !== "function") return;
  state.playing = false;
  el.play.textContent = "Play";
  el.busy.hidden = false;
  el.status.textContent = "Simulating…";
  await paint();
  try {
    const req = JSON.parse(JSON.stringify(state.request));
    req.frames = 8;
    const raw = globalThis.cncsimSimulate(JSON.stringify(req));
    const data = JSON.parse(raw);
    if (data.error && !data.report) throw new Error(data.error);
    state.result = data;
    state.t = 0;
    state.painted = -2;
    state.frameObj = null;
    state.toolKey = "";
    state.curBlock = -1;
    el.hint.textContent = "";
    applyResult();
  } catch (err) {
    el.status.textContent = "Simulation failed";
    el.hint.textContent = String(err && err.message ? err.message : err);
    el.hint.classList.add("bad");
  } finally {
    el.busy.hidden = true;
  }
}

function applyResult() {
  const report = state.result.report;
  const name = (state.samples.find((s) => s.id === state.sampleId) || {}).name || "Program";
  el.status.textContent = name + " · " + report.blocks.length + " blocks · " + clock(report.cycleTimeSec);
  el.pill.textContent = report.ok ? "PASS" : "FAIL";
  el.pill.className = "pill " + (report.ok ? "pass" : "fail");
  renderStats(report);
  renderAlerts();
  renderGcode();
  renderNotes();
  stockMat.color.setHex(STOCK_COLOR[report.material] || 0xb7c3ce);
  rebuildPath();
  rebuildFixtures();
  if (state.fitted !== state.sampleId) {
    fitCamera();
    state.fitted = state.sampleId;
  }
  el.scrub.disabled = report.blocks.length === 0;
  el.scrub.max = String(Math.max(0, report.blocks.length - 1));
  if (report.blocks.length) state.t = report.blocks[report.blocks.length - 1].t1;
  sync(true);
}

function renderStats(report) {
  el.stats.replaceChildren();
  const rows = [
    ["Engine", report.engine === "simcore" ? "simcore" : "go (fallback)"],
    ["Cycle", clock(report.cycleTimeSec)],
    ["Removed", volume(report.volumeRemovedMM3)],
    ["Max force", report.maxForceN.toFixed(0) + " N"],
    ["Max deflection", report.maxDeflectionUM.toFixed(0) + " µm"],
    ["Max power", report.maxPowerKW.toFixed(2) + " kW"],
    ["Max MRR", report.maxMRRMm3s.toFixed(0) + " mm³/s"],
  ];
  for (const [k, v] of rows) {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    el.stats.append(dt, dd);
  }
}

function renderAlerts() {
  el.alerts.replaceChildren();
  const alerts = state.result.report.alerts || [];
  if (!alerts.length) {
    const p = document.createElement("p");
    p.className = "empty";
    p.textContent = "No collisions, overloads, or process warnings.";
    el.alerts.append(p);
    return;
  }
  for (const a of alerts) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "alert " + (a.severity === "error" ? "error" : "warning");
    const k = document.createElement("strong");
    k.textContent = "L" + a.line + "  " + a.kind;
    const m = document.createElement("span");
    m.textContent = a.message;
    btn.append(k, m);
    btn.addEventListener("click", () => {
      if (a.block >= 0) seekBlock(a.block);
      else seekLine(a.line);
    });
    el.alerts.append(btn);
  }
}

function renderGcode() {
  el.gcode.replaceChildren();
  const text = (state.request && state.request.gcode) || "";
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  const bad = new Set();
  const warn = new Set();
  for (const a of (state.result && state.result.report.alerts) || []) {
    if (a.severity === "error") bad.add(a.line);
    else warn.add(a.line);
  }
  lines.forEach((textLine, i) => {
    const line = i + 1;
    const row = document.createElement("div");
    row.className = "row";
    if (bad.has(line)) row.classList.add("bad");
    else if (warn.has(line)) row.classList.add("warn");
    row.dataset.line = String(line);
    const ln = document.createElement("span");
    ln.className = "ln";
    ln.textContent = String(line);
    const src = document.createElement("span");
    src.className = "src";
    src.textContent = textLine;
    row.append(ln, src);
    row.addEventListener("click", () => seekLine(line));
    el.gcode.append(row);
  });
}

function renderNotes() {
  el.notes.replaceChildren();
  for (const note of state.result.report.notes || []) {
    const p = document.createElement("p");
    p.textContent = note;
    el.notes.append(p);
  }
}

function seekLine(line) {
  const blocks = (state.result && state.result.report.blocks) || [];
  const found = blocks.find((b) => b.line === line);
  if (!found) {
    highlight(line);
    return;
  }
  seekBlock(found.index);
}

function seekBlock(i) {
  const blocks = state.result.report.blocks;
  i = Math.max(0, Math.min(blocks.length - 1, i));
  state.playing = false;
  el.play.textContent = "Play";
  state.t = blocks[i].t0;
  sync(true);
}

function step(d) {
  if (!state.result) return;
  state.playing = false;
  el.play.textContent = "Play";
  const blocks = state.result.report.blocks;
  const i = Math.max(0, Math.min(blocks.length - 1, state.block + d));
  state.t = blocks[i].t0;
  sync(true);
}

function nextFault() {
  const alerts = ((state.result && state.result.report.alerts) || []).filter((a) => a.block >= 0);
  if (!alerts.length) return;
  const nxt = alerts.find((a) => a.block > state.block) || alerts[0];
  seekBlock(nxt.block);
}

function togglePlay() {
  if (!state.result) return;
  const end = state.result.report.cycleTimeSec || 0;
  if (!state.playing && state.t >= end - 1e-4) state.t = 0;
  state.playing = !state.playing;
  el.play.textContent = state.playing ? "Pause" : "Play";
  if (state.playing) sync(true);
}

function sync(force) {
  const blocks = state.result.report.blocks;
  if (!blocks.length) return;
  let i = 0;
  for (let k = 0; k < blocks.length; k++) {
    if (blocks[k].t0 <= state.t + 1e-9) i = k;
  }
  state.block = i;
  updateTool();
  if (force || state.painted !== i) {
    state.painted = i;
    updateStock();
    updateChrome();
  }
}

function updateChrome() {
  const b = state.result.report.blocks[state.block];
  el.scrub.value = String(state.block);
  el.scrubLabel.textContent = "L" + b.line + "  " + (b.kind || "");
  highlight(b.line);
  el.hud.textContent = "L" + b.line + "  " + b.kind +
    "   " + (b.force || 0).toFixed(0) + " N" +
    "   " + (b.powerKW || 0).toFixed(2) + " kW" +
    "   " + (b.deflectionUM || 0).toFixed(0) + " µm" +
    "   t " + state.t.toFixed(1) + " s";
  drawCharts();
}

function highlight(line) {
  const prev = el.gcode.querySelector(".row.on");
  if (prev) prev.classList.remove("on");
  const row = el.gcode.querySelector('.row[data-line="' + line + '"]');
  if (!row) return;
  row.classList.add("on");
  const top = row.offsetTop;
  const bottom = top + row.offsetHeight;
  if (top < el.gcode.scrollTop || bottom > el.gcode.scrollTop + el.gcode.clientHeight) {
    el.gcode.scrollTop = top - el.gcode.clientHeight / 3;
  }
}

function updateStock() {
  const frames = state.result.frames || [];
  let frame = frames[0];
  for (const fr of frames) {
    if (fr.time <= state.t + 1e-6) frame = fr;
  }
  if (!frame || frame === state.frameObj || !frame.positions) return;
  state.frameObj = frame;
  const pos = b64f32(frame.positions);
  const idx = b64u32(frame.indices);
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.BufferAttribute(pos, 3));
  if (idx.length) geo.setIndex(new THREE.BufferAttribute(idx, 1));
  stockMesh.geometry.dispose();
  stockMesh.geometry = geo;
}

function updateTool() {
  const b = state.result.report.blocks[state.block];
  const span = Math.max(1e-6, b.t1 - b.t0);
  const u = Math.min(1, Math.max(0, (state.t - b.t0) / span));
  const tip = tipAt(b, u) || state.lastTip;
  state.lastTip = tip;
  const axis = toolAxis(
    b.a0 + (b.a1 - b.a0) * u,
    b.b0 + (b.b1 - b.b0) * u,
    b.c0 + (b.c1 - b.c0) * u,
  );
  const key = toolKey(b.tool);
  if (key !== state.toolKey) {
    state.toolKey = key;
    buildTool(b.tool);
  }
  if (state.curBlock !== state.block) {
    state.curBlock = state.block;
    const cur = pathGeo(b.path || []);
    curLines.geometry.dispose();
    curLines.geometry = cur;
  }
  const to = new THREE.Vector3(axis.x, axis.y, axis.z);
  if (to.lengthSq() < 1e-8) to.set(0, 0, 1);
  to.normalize();
  const from = new THREE.Vector3(0, 0, 1);
  if (from.dot(to) < -0.999999) toolGroup.quaternion.set(1, 0, 0, 0);
  else toolGroup.quaternion.setFromUnitVectors(from, to);
  toolGroup.position.set(tip.x, tip.y, tip.z);
}

function rebuildPath() {
  const blocks = state.result.report.blocks;
  const maxF = state.result.report.maxForceN || 1;
  const pos = [];
  const col = [];
  for (const b of blocks) {
    const path = b.path || [];
    const c = colorFor(b, maxF);
    for (let i = 1; i < path.length; i++) {
      const a = path[i - 1];
      const d = path[i];
      pos.push(a.x, a.y, a.z, d.x, d.y, d.z);
      col.push(c[0], c[1], c[2], c[0], c[1], c[2]);
    }
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.Float32BufferAttribute(pos, 3));
  geo.setAttribute("color", new THREE.Float32BufferAttribute(col, 3));
  pathLines.geometry.dispose();
  pathLines.geometry = geo;
}

function pathGeo(path) {
  const pos = [];
  for (let i = 1; i < path.length; i++) {
    const a = path[i - 1];
    const b = path[i];
    pos.push(a.x, a.y, a.z, b.x, b.y, b.z);
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.Float32BufferAttribute(pos, 3));
  return geo;
}

function colorFor(b, maxF) {
  const flags = b.flags || [];
  if (flags.some((f) => HOT.has(f))) return [0.93, 0.32, 0.26];
  if (flags.some((f) => WARN_HOT.has(f))) return [0.95, 0.64, 0.22];
  if (b.kind === "rapid" || b.kind === "dwell" || b.kind === "toolchange") return [0.45, 0.72, 0.98];
  if (maxF > 1 && b.force > 0.65 * maxF) return [0.94, 0.72, 0.28];
  return [0.45, 0.78, 0.46];
}

function rebuildFixtures() {
  clearGroup(fixtures);
  for (const f of state.result.report.fixtures || state.request.fixtures || []) {
    const sx = Math.max(0.4, f.max.x - f.min.x);
    const sy = Math.max(0.4, f.max.y - f.min.y);
    const sz = Math.max(0.4, f.max.z - f.min.z);
    const mesh = new THREE.Mesh(
      new THREE.BoxGeometry(sx, sy, sz),
      new THREE.MeshStandardMaterial({
        color: 0xc47a3a,
        transparent: true,
        opacity: 0.32,
        roughness: 0.62,
        metalness: 0.04,
        depthWrite: false,
      }),
    );
    mesh.position.set((f.min.x + f.max.x) / 2, (f.min.y + f.max.y) / 2, (f.min.z + f.max.z) / 2);
    fixtures.add(mesh);
  }
}

function buildTool(tool) {
  clearGroup(toolGroup);
  toolGroup.userData.spinner = null;
  if (!tool) return;
  const r = Math.max(0.4, tool.diameter / 2);
  const flute = Math.max(r, tool.fluteLength || r * 2);
  const stick = Math.max(flute, tool.stickOut || flute);
  const shankR = Math.max(0.3, (tool.shankDiameter || tool.diameter) / 2);
  const holdR = Math.max(shankR, (tool.holderDiameter || tool.diameter * 3) / 2);
  const holdL = tool.holderLength || 30;
  const cut = new THREE.MeshStandardMaterial({ color: 0xd5dde6, metalness: 0.78, roughness: 0.28 });
  const shank = new THREE.MeshStandardMaterial({ color: 0x8e98a3, metalness: 0.55, roughness: 0.38 });
  const hold = new THREE.MeshStandardMaterial({ color: 0xc4552a, metalness: 0.28, roughness: 0.46 });
  const spinner = new THREE.Group();
  let zFlute = 0;
  if (tool.kind === "drill") {
    const ang = ((tool.pointAngle || 118) * Math.PI) / 180;
    const ph = r / Math.tan(Math.max(0.2, ang / 2));
    spinner.add(cone(r, ph, cut));
    zFlute = ph;
  } else if (tool.kind === "ball") {
    const s = new THREE.SphereGeometry(r, 18, 12);
    s.translate(0, r, 0);
    s.rotateX(Math.PI / 2);
    spinner.add(new THREE.Mesh(s, cut));
    zFlute = r;
  }
  spinner.add(shaft(r, Math.max(0.4, flute - zFlute), zFlute, cut));
  toolGroup.add(spinner);
  if (stick > flute + 0.2) toolGroup.add(shaft(shankR, stick - flute, flute, shank));
  toolGroup.add(shaft(holdR, holdL, stick, hold));
  toolGroup.userData.spinner = spinner;
}

function shaft(radius, length, z0, material) {
  const geo = new THREE.CylinderGeometry(radius, radius, Math.max(length, 0.2), 20);
  geo.translate(0, z0 + length / 2, 0);
  geo.rotateX(Math.PI / 2);
  return new THREE.Mesh(geo, material);
}

function cone(radius, length, material) {
  const geo = new THREE.ConeGeometry(radius, Math.max(length, 0.2), 20);
  geo.rotateX(Math.PI);
  geo.translate(0, length / 2, 0);
  geo.rotateX(Math.PI / 2);
  return new THREE.Mesh(geo, material);
}

function disposeObj(obj) {
  if (!obj) return;
  scene.remove(obj);
  if (obj.geometry) obj.geometry.dispose();
  const mats = obj.material ? (Array.isArray(obj.material) ? obj.material : [obj.material]) : [];
  for (const m of mats) m.dispose();
}

function clearGroup(group) {
  for (const child of [...group.children]) {
    group.remove(child);
    child.traverse((obj) => {
      if (obj.geometry) obj.geometry.dispose();
      if (obj.material) obj.material.dispose();
    });
  }
}

function fitCamera() {
  if (!state.request) return;
  const box = unionBox(state.request);
  const cx = (box.min.x + box.max.x) / 2;
  const cy = (box.min.y + box.max.y) / 2;
  const cz = (box.min.z + box.max.z) / 2;
  const dx = box.max.x - box.min.x;
  const dy = box.max.y - box.min.y;
  const dz = box.max.z - box.min.z;
  orbit.target.set(cx, cy, cz);
  orbit.radius = Math.max(dx, dy, dz, 20) * 1.65 + 24;
  orbit.theta = 0.9;
  orbit.phi = 1.02;
  orbit.update();
  placeGrid(box);
  key.position.set(cx + dx, cy - dy * 1.2, cz + Math.max(dz, 30) * 2.2);
  key.target.position.set(cx, cy, cz);
  key.target.updateMatrixWorld();
}

function unionBox(req) {
  const min = { x: req.stock.min.x, y: req.stock.min.y, z: req.stock.min.z };
  const max = { x: req.stock.max.x, y: req.stock.max.y, z: req.stock.max.z };
  for (const f of req.fixtures || []) {
    min.x = Math.min(min.x, f.min.x);
    min.y = Math.min(min.y, f.min.y);
    min.z = Math.min(min.z, f.min.z);
    max.x = Math.max(max.x, f.max.x);
    max.y = Math.max(max.y, f.max.y);
    max.z = Math.max(max.z, f.max.z);
  }
  return { min, max };
}

let gridObj = null;
let axesObj = null;
function placeGrid(box) {
  disposeObj(gridObj);
  disposeObj(axesObj);
  gridObj = null;
  axesObj = null;
  const span = Math.max(box.max.x - box.min.x, box.max.y - box.min.y, 40) * 2.2;
  gridObj = new THREE.GridHelper(span, 20, 0x6a5834, 0x2a332a);
  gridObj.rotation.x = Math.PI / 2;
  gridObj.position.set((box.min.x + box.max.x) / 2, (box.min.y + box.max.y) / 2, box.min.z - 0.5);
  axesObj = new THREE.AxesHelper(Math.max(box.max.x - box.min.x, box.max.y - box.min.y, box.max.z - box.min.z) * 0.35);
  axesObj.position.set(box.min.x, box.min.y, box.min.z);
  scene.add(gridObj, axesObj);
}

function drawCharts() {
  if (!state.result) return;
  const blocks = state.result.report.blocks;
  const t = state.t;
  drawChart(document.getElementById("c-force"), blocks, "force", "#e3a23a", t);
  drawChart(document.getElementById("c-mrr"), blocks, "mrr", "#7dbe6e", t);
  drawChart(document.getElementById("c-power"), blocks, "powerKW", "#7eb6ff", t);
  drawChart(document.getElementById("c-defl"), blocks, "deflectionUM", "#e07a68", t);
}

function drawChart(canvas, blocks, key, color, cursor) {
  const ctx = canvas.getContext("2d");
  const w = canvas.clientWidth;
  const h = canvas.clientHeight;
  if (w < 4 || h < 4) return;
  const dpr = Math.min(2, window.devicePixelRatio || 1);
  const pw = Math.floor(w * dpr);
  const ph = Math.floor(h * dpr);
  if (canvas.width !== pw || canvas.height !== ph) {
    canvas.width = pw;
    canvas.height = ph;
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, w, h);
  ctx.fillStyle = "#121810";
  ctx.fillRect(0, 0, w, h);
  if (!blocks.length) return;
  let tmax = blocks[blocks.length - 1].t1 || 1;
  if (tmax <= 0) tmax = 1;
  let ymax = 0;
  for (const b of blocks) ymax = Math.max(ymax, b[key] || 0);
  if (ymax <= 0) ymax = 1;
  const pad = { l: 4, r: 4, t: 8, b: 6 };
  const X = (tv) => pad.l + (tv / tmax) * (w - pad.l - pad.r);
  const Y = (v) => pad.t + (1 - v / ymax) * (h - pad.t - pad.b);
  ctx.beginPath();
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.4;
  let moved = false;
  for (const b of blocks) {
    const y = Y(b[key] || 0);
    const x0 = X(b.t0);
    const x1 = X(Math.max(b.t1, b.t0));
    if (!moved) {
      ctx.moveTo(x0, y);
      moved = true;
    } else ctx.lineTo(x0, y);
    ctx.lineTo(x1, y);
  }
  ctx.stroke();
  const cx = X(Math.min(cursor, tmax));
  ctx.strokeStyle = "rgba(227,162,58,0.85)";
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(cx, pad.t);
  ctx.lineTo(cx, h - pad.b);
  ctx.stroke();
}

function resize() {
  const w = el.view.clientWidth;
  const h = el.view.clientHeight;
  if (w < 2 || h < 2) return;
  camera.aspect = w / h;
  camera.updateProjectionMatrix();
  renderer.setSize(w, h, false);
  drawCharts();
}

function tipAt(block, u) {
  const path = block.path || [];
  if (!path.length) return null;
  if (path.length === 1) return path[0];
  const f = Math.min(path.length - 1, Math.max(0, u * (path.length - 1)));
  const i = Math.min(path.length - 2, Math.floor(f));
  const s = f - i;
  const a = path[i];
  const b = path[i + 1];
  return { x: a.x + (b.x - a.x) * s, y: a.y + (b.y - a.y) * s, z: a.z + (b.z - a.z) * s };
}

function toolKey(tool) {
  if (!tool) return "";
  return [tool.number, tool.kind, tool.diameter, tool.flutes, tool.stickOut, tool.fluteLength, tool.holderDiameter, tool.holderLength, tool.pointAngle].join(":");
}

function toolAxis(aDeg, bDeg, cDeg) {
  const a = (aDeg * Math.PI) / 180;
  const b = (bDeg * Math.PI) / 180;
  const c = (cDeg * Math.PI) / 180;
  let x = 0;
  let y = Math.sin(a);
  let z = Math.cos(a);
  const cb = Math.cos(b);
  const sb = Math.sin(b);
  const x1 = cb * x + sb * z;
  const z1 = -sb * x + cb * z;
  x = x1;
  z = z1;
  const cc = Math.cos(c);
  const sc = Math.sin(c);
  return { x: cc * x - sc * y, y: sc * x + cc * y, z };
}

function b64bytes(s) {
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}
function b64f32(s) {
  const u8 = b64bytes(s);
  return new Float32Array(u8.buffer, u8.byteOffset, (u8.byteLength / 4) | 0);
}
function b64u32(s) {
  const u8 = b64bytes(s);
  return new Uint32Array(u8.buffer, u8.byteOffset, (u8.byteLength / 4) | 0);
}

function clock(s) {
  if (!Number.isFinite(s)) return "—";
  if (s < 60) return s.toFixed(1) + " s";
  const m = Math.floor(s / 60);
  const sec = Math.floor(s % 60);
  return m + ":" + String(sec).padStart(2, "0");
}
function volume(mm3) {
  if (!Number.isFinite(mm3)) return "—";
  if (mm3 >= 1000) return (mm3 / 1000).toFixed(1) + " cm³";
  return mm3.toFixed(0) + " mm³";
}
function paint() {
  return new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
}

function Orbit(cam, node) {
  this.cam = cam;
  this.node = node;
  this.target = new THREE.Vector3();
  this.theta = 0.8;
  this.phi = 1.05;
  this.radius = 220;
  this.dragging = false;
  this.mode = "rotate";
  this.lx = 0;
  this.ly = 0;
  this.update = function () {
    const sp = Math.sin(this.phi);
    const cp = Math.cos(this.phi);
    this.cam.position.set(
      this.target.x + this.radius * sp * Math.cos(this.theta),
      this.target.y + this.radius * sp * Math.sin(this.theta),
      this.target.z + this.radius * cp,
    );
    this.cam.up.set(0, 0, 1);
    this.cam.lookAt(this.target);
  };
  const self = this;
  node.addEventListener("pointerdown", (e) => {
    self.dragging = true;
    self.mode = e.button === 2 || e.shiftKey || e.button === 1 ? "pan" : "rotate";
    self.lx = e.clientX;
    self.ly = e.clientY;
    node.setPointerCapture(e.pointerId);
  });
  node.addEventListener("pointerup", () => { self.dragging = false; });
  node.addEventListener("pointercancel", () => { self.dragging = false; });
  node.addEventListener("pointermove", (e) => {
    if (!self.dragging) return;
    const dx = e.clientX - self.lx;
    const dy = e.clientY - self.ly;
    self.lx = e.clientX;
    self.ly = e.clientY;
    if (self.mode === "rotate") {
      self.theta -= dx * 0.008;
      self.phi = Math.max(0.08, Math.min(Math.PI - 0.08, self.phi - dy * 0.008));
    } else {
      const sp = Math.sin(self.phi);
      const off = new THREE.Vector3(
        self.radius * sp * Math.cos(self.theta),
        self.radius * sp * Math.sin(self.theta),
        self.radius * Math.cos(self.phi),
      );
      const up = new THREE.Vector3(0, 0, 1);
      const right = new THREE.Vector3().crossVectors(up, off);
      if (right.lengthSq() < 1e-6) right.set(1, 0, 0);
      right.normalize();
      const camUp = new THREE.Vector3().crossVectors(off, right).normalize();
      const scale = self.radius * 0.0015;
      self.target.addScaledVector(right, -dx * scale);
      self.target.addScaledVector(camUp, dy * scale);
    }
    self.update();
  });
  node.addEventListener("wheel", (e) => {
    e.preventDefault();
    self.radius *= Math.exp(e.deltaY * 0.0011);
    self.radius = Math.max(8, Math.min(6000, self.radius));
    self.update();
  }, { passive: false });
  node.addEventListener("contextmenu", (e) => e.preventDefault());
}
