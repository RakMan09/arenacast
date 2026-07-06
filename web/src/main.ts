// Boots the ArenaCast WebAssembly demo and renders it. The Go runtime (loaded via
// wasm_exec.js) exposes a handful of globals that we drive from a requestAnimationFrame
// loop: arenacastInit / arenacastStep / arenacastInput / arenacastState / arenacastConfig.

interface Vec2 { x: number; y: number; }
interface PlayerView {
  id: string; name: string; human: boolean;
  pos: Vec2; vel: Vec2; health: number; alive: boolean; dashCd: number;
}
interface OddsView { id: string; prob: number; }
interface State {
  tick: number;
  players: PlayerView[];
  odds: OddsView[];
  matchOver: boolean;
  winner: string;
  humanId: string;
  matchesPlayed: number;
  humanWins: number;
  oddsSamples: number;
  brier: number;
  logLoss: number;
}
interface ConfigView {
  tickHz: number; arenaRadius: number; playerRadius: number; maxHealth: number; dashCooldown: number;
}

declare global {
  interface Window {
    Go: new () => { importObject: WebAssembly.Imports; run: (i: WebAssembly.Instance) => void };
    arenacastInit?: (players: number, human: boolean, seed?: number) => void;
    arenacastStep?: (dt: number) => void;
    arenacastInput?: (mx: number, my: number, dash: boolean) => void;
    arenacastState?: () => string;
    arenacastConfig?: () => string;
  }
}

const BASE = import.meta.env.BASE_URL;
const canvas = document.getElementById("arena") as HTMLCanvasElement;
const ctx = canvas.getContext("2d")!;
const el = (id: string) => document.getElementById(id)!;

const keys = new Set<string>();
let cfg: ConfigView | null = null;
let humanMode = true;

window.addEventListener("keydown", (e) => {
  keys.add(e.key.toLowerCase());
  if ([" ", "arrowup", "arrowdown", "arrowleft", "arrowright"].includes(e.key.toLowerCase())) e.preventDefault();
});
window.addEventListener("keyup", (e) => keys.delete(e.key.toLowerCase()));

function sampleInput(): [number, number, boolean] {
  let mx = 0, my = 0;
  if (keys.has("a") || keys.has("arrowleft")) mx -= 1;
  if (keys.has("d") || keys.has("arrowright")) mx += 1;
  if (keys.has("w") || keys.has("arrowup")) my -= 1;
  if (keys.has("s") || keys.has("arrowdown")) my += 1;
  return [mx, my, keys.has(" ")];
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = src;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error(`failed to load ${src}`));
    document.head.appendChild(s);
  });
}

async function boot(): Promise<void> {
  el("badge").textContent = "loading engine…";
  await loadScript(BASE + "wasm_exec.js");
  const go = new window.Go();
  const resp = await fetch(BASE + "arenacast.wasm");
  const bytes = await resp.arrayBuffer();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance); // runs Go main(); resolves never (main parks on select{})

  // Wait until the Go main has published its exported functions.
  const t0 = performance.now();
  while (typeof window.arenacastInit !== "function") {
    if (performance.now() - t0 > 10000) throw new Error("WASM init timed out");
    await new Promise((r) => setTimeout(r, 16));
  }

  el("badge").textContent = "running · Go + WebAssembly";
  el("hint").innerHTML =
    'Running the real Go simulation in your browser. Move <kbd>WASD</kbd>, dash <kbd>Space</kbd>.';

  startMatch(true);
  requestAnimationFrame(frame);
}

function startMatch(human: boolean): void {
  humanMode = human;
  window.arenacastInit!(4, human);
  cfg = JSON.parse(window.arenacastConfig!()) as ConfigView;
}

let last = performance.now();
function frame(now: number): void {
  const dt = Math.min(0.25, (now - last) / 1000);
  last = now;

  if (humanMode && window.arenacastInput) {
    const [mx, my, dash] = sampleInput();
    window.arenacastInput(mx, my, dash);
  }
  window.arenacastStep!(dt);

  const state = JSON.parse(window.arenacastState!()) as State;
  render(state);
  renderPanels(state);

  requestAnimationFrame(frame);
}

function colorFor(p: PlayerView): string {
  return p.human ? "#4ade80" : "#60a5fa";
}

function render(state: State): void {
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (!cfg) return;

  const cxp = canvas.width / 2;
  const cyp = canvas.height / 2;
  const margin = 22;
  const scale = (canvas.width / 2 - margin) / cfg.arenaRadius;
  const toScreen = (x: number, y: number) => [cxp + x * scale, cyp + y * scale] as const;

  ctx.beginPath();
  ctx.arc(cxp, cyp, cfg.arenaRadius * scale, 0, Math.PI * 2);
  ctx.fillStyle = "#0c111a";
  ctx.fill();
  ctx.lineWidth = 3;
  ctx.strokeStyle = "#2b3543";
  ctx.stroke();

  for (const p of state.players) {
    const [sx, sy] = toScreen(p.pos.x, p.pos.y);
    const r = cfg.playerRadius * scale;

    ctx.globalAlpha = p.alive ? 1 : 0.22;
    ctx.beginPath();
    ctx.arc(sx, sy, r, 0, Math.PI * 2);
    ctx.fillStyle = colorFor(p);
    ctx.fill();
    ctx.lineWidth = 2;
    ctx.strokeStyle = p.human ? "#bbf7d0" : "#bfdbfe";
    ctx.stroke();

    if (p.dashCd > 0 && p.alive) {
      const frac = 1 - p.dashCd / cfg.dashCooldown;
      ctx.beginPath();
      ctx.arc(sx, sy, r + 4, -Math.PI / 2, -Math.PI / 2 + frac * Math.PI * 2);
      ctx.strokeStyle = "#fbbf24";
      ctx.lineWidth = 2;
      ctx.stroke();
    }

    if (p.alive) {
      const w = r * 2;
      const hf = Math.max(0, p.health / cfg.maxHealth);
      ctx.fillStyle = "#1f2733";
      ctx.fillRect(sx - r, sy - r - 10, w, 4);
      ctx.fillStyle = hf > 0.3 ? "#22c55e" : "#ef4444";
      ctx.fillRect(sx - r, sy - r - 10, w * hf, 4);
    }
    ctx.globalAlpha = 1;

    ctx.fillStyle = "#8b98a5";
    ctx.font = "12px ui-sans-serif, system-ui";
    ctx.textAlign = "center";
    ctx.fillText(p.human ? "you" : p.name, sx, sy + r + 15);
  }

  if (state.matchOver) {
    ctx.fillStyle = "rgba(0,0,0,0.55)";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.fillStyle = "#e6edf3";
    ctx.font = "bold 28px ui-sans-serif, system-ui";
    ctx.textAlign = "center";
    const winnerP = state.players.find((p) => p.id === state.winner);
    const label = !state.winner
      ? "Draw"
      : winnerP?.human
      ? "You win!"
      : `${winnerP?.name ?? "?"} wins`;
    ctx.fillText(label, canvas.width / 2, canvas.height / 2 - 4);
    ctx.font = "14px ui-sans-serif, system-ui";
    ctx.fillStyle = "#8b98a5";
    ctx.fillText("next match starting…", canvas.width / 2, canvas.height / 2 + 24);
  }
}

function renderPanels(state: State): void {
  const rows = [...state.odds].sort((a, b) => b.prob - a.prob);
  const byId = new Map(state.players.map((p) => [p.id, p]));
  el("odds").innerHTML = rows
    .map((o) => {
      const p = byId.get(o.id);
      const dead = p ? !p.alive : false;
      const label = p?.human ? "you" : p?.name ?? o.id;
      const color = p?.human ? "#4ade80" : "#e6edf3";
      return `<div class="odds-row">
        <span class="odds-name" style="color:${color}">${label}</span>
        <span class="odds-bar"><span class="odds-fill ${dead ? "dead" : ""}" style="width:${o.prob * 100}%"></span></span>
        <span class="odds-pct">${(o.prob * 100).toFixed(0)}%</span>
      </div>`;
    })
    .join("");

  el("s-tick").textContent = String(state.tick);
  el("s-matches").textContent = String(state.matchesPlayed);
  el("s-wins").textContent = String(state.humanWins);
  el("s-samples").textContent = String(state.oddsSamples);
  el("s-brier").textContent = state.oddsSamples > 0 ? state.brier.toFixed(4) : "–";
  el("s-logloss").textContent = state.oddsSamples > 0 ? state.logLoss.toFixed(4) : "–";
}

el("btn-play").addEventListener("click", () => startMatch(true));
el("btn-spectate").addEventListener("click", () => startMatch(false));

boot().catch((err) => {
  el("badge").textContent = "failed to load";
  el("hint").textContent = String(err);
  console.error(err);
});
