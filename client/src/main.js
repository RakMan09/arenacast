// ArenaCast browser client.
//
// Netcode responsibilities implemented here:
//   M1 render authoritative snapshots on a Canvas.
//   M2 client-side prediction (apply own inputs immediately) + reconciliation
//      (on each snapshot, snap to the server state and replay unacked inputs).
//   M3 entity interpolation for remote players (render in the past by a fixed
//      delay and interpolate between the two bracketing snapshots).
import { clonePlayer, lerp, stepPlayer } from "./physics";
const INTERP_DELAY_MS = 100; // render remote players this far in the past
const canvas = document.getElementById("arena");
const ctx = canvas.getContext("2d");
const el = (id) => document.getElementById(id);
const state = {
    ws: null,
    connected: false,
    config: null,
    playerId: "",
    predicted: null,
    pending: [],
    seq: 0,
    clientTick: 0,
    viewTick: 0,
    snapshots: [],
    latest: null,
    odds: [],
    clockOffset: 0, // serverTimeMs - performance.now(), smoothed
    sentAt: new Map(), // seq -> performance.now()
    pingMs: 0,
    reconCount: 0,
    status: "connecting…",
    winnerId: "",
    matchOver: false,
};
const keys = new Set();
window.addEventListener("keydown", (e) => {
    keys.add(e.key.toLowerCase());
    if ([" ", "arrowup", "arrowdown", "arrowleft", "arrowright"].includes(e.key.toLowerCase())) {
        e.preventDefault();
    }
});
window.addEventListener("keyup", (e) => keys.delete(e.key.toLowerCase()));
function sampleAction() {
    let mx = 0;
    let my = 0;
    if (keys.has("a") || keys.has("arrowleft"))
        mx -= 1;
    if (keys.has("d") || keys.has("arrowright"))
        mx += 1;
    if (keys.has("w") || keys.has("arrowup"))
        my -= 1;
    if (keys.has("s") || keys.has("arrowdown"))
        my += 1;
    return { move: { x: mx, y: my }, dash: keys.has(" ") };
}
function connect() {
    const proto = location.protocol === "https:" ? "wss" : "ws";
    const ws = new WebSocket(`${proto}://${location.host}/ws`);
    state.ws = ws;
    state.status = "connecting…";
    ws.onopen = () => {
        state.connected = true;
    };
    ws.onclose = () => {
        state.connected = false;
        state.status = "disconnected";
    };
    ws.onmessage = (ev) => handleMessage(JSON.parse(ev.data));
}
function handleMessage(msg) {
    switch (msg.type) {
        case "welcome":
            state.playerId = msg.playerId;
            state.config = msg.config;
            break;
        case "snapshot":
            onSnapshot(msg);
            break;
        case "status":
            state.status = msg.state;
            if (msg.state === "match_start") {
                // Fresh match: reset local prediction state.
                state.matchOver = false;
                state.winnerId = "";
                state.predicted = null;
                state.pending = [];
                state.snapshots = [];
            }
            else if (msg.state === "match_end") {
                state.matchOver = true;
                state.winnerId = msg.winnerId ?? "";
                // Reconnect to requeue for another match (a connection == a session).
                scheduleReconnect();
            }
            break;
    }
}
function scheduleReconnect() {
    setTimeout(() => {
        if (state.ws)
            state.ws.close();
        connect();
    }, 1500);
}
function onSnapshot(snap) {
    state.latest = snap;
    state.odds = snap.odds;
    // Smooth clock offset so we can place snapshots on a local timeline for
    // interpolation.
    const offset = snap.serverTimeMs - performance.now();
    state.clockOffset = state.clockOffset === 0 ? offset : state.clockOffset * 0.9 + offset * 0.1;
    state.snapshots.push(snap);
    if (state.snapshots.length > 60)
        state.snapshots.shift();
    reconcile(snap);
}
// reconcile snaps the predicted player to the authoritative state and replays
// inputs the server has not yet acknowledged (M2).
function reconcile(snap) {
    if (!state.config)
        return;
    const server = snap.players.find((p) => p.id === state.playerId);
    if (!server)
        return;
    // Ping estimate from the round trip of the acked input.
    const sentAt = state.sentAt.get(server.lastProcessedSeq);
    if (sentAt !== undefined) {
        const rtt = performance.now() - sentAt;
        state.pingMs = state.pingMs === 0 ? rtt : state.pingMs * 0.8 + rtt * 0.2;
        // Drop acked timestamps.
        for (const k of state.sentAt.keys()) {
            if (k <= server.lastProcessedSeq)
                state.sentAt.delete(k);
        }
    }
    const before = state.predicted ? { ...state.predicted.pos } : null;
    // Snap to authoritative state.
    state.predicted = clonePlayer(server);
    // Discard acknowledged inputs, then replay the rest exactly.
    state.pending = state.pending.filter((p) => p.seq > server.lastProcessedSeq);
    const dt = 1 / state.config.tickHz;
    for (const p of state.pending) {
        stepPlayer(state.predicted, p.act, dt, state.config);
    }
    if (before) {
        const dx = state.predicted.pos.x - before.x;
        const dy = state.predicted.pos.y - before.y;
        if (Math.hypot(dx, dy) > 1)
            state.reconCount++;
    }
}
// stepLocal advances prediction and sends the input for one fixed tick (M2).
function stepLocal() {
    if (!state.config || !state.connected || state.matchOver)
        return;
    const cfg = state.config;
    state.seq++;
    state.clientTick++;
    const act = sampleAction();
    // Predict locally if we already know our authoritative state.
    if (state.predicted && state.predicted.alive) {
        stepPlayer(state.predicted, act, 1 / cfg.tickHz, cfg);
    }
    state.pending.push({ seq: state.seq, act });
    state.sentAt.set(state.seq, performance.now());
    const input = {
        type: "input",
        seq: state.seq,
        tick: state.clientTick,
        viewTick: state.viewTick,
        move: act.move,
        dash: act.dash,
    };
    if (state.ws && state.ws.readyState === WebSocket.OPEN) {
        state.ws.send(JSON.stringify(input));
    }
}
// interpolatedPlayers returns the render-time state of all players. The local
// player uses prediction; remote players are interpolated in the past (M3).
function interpolatedPlayers() {
    if (state.snapshots.length === 0)
        return [];
    const renderServerTime = performance.now() + state.clockOffset - INTERP_DELAY_MS;
    // Find the two snapshots bracketing renderServerTime.
    let older = null;
    let newer = null;
    for (let i = state.snapshots.length - 1; i >= 0; i--) {
        if (state.snapshots[i].serverTimeMs <= renderServerTime) {
            older = state.snapshots[i];
            newer = state.snapshots[i + 1] ?? state.snapshots[i];
            break;
        }
    }
    if (!older) {
        older = state.snapshots[0];
        newer = state.snapshots[Math.min(1, state.snapshots.length - 1)];
    }
    // Tell the server which tick we are viewing (used for lag compensation).
    state.viewTick = older.tick;
    const span = newer.serverTimeMs - older.serverTimeMs;
    const t = span > 0 ? Math.min(1, Math.max(0, (renderServerTime - older.serverTimeMs) / span)) : 0;
    const newerById = new Map(newer.players.map((p) => [p.id, p]));
    const out = [];
    for (const op of older.players) {
        if (op.id === state.playerId && state.predicted) {
            out.push(state.predicted);
            continue;
        }
        const np = newerById.get(op.id) ?? op;
        out.push({
            ...op,
            pos: lerp(op.pos, np.pos, t),
            vel: np.vel,
        });
    }
    // Include self even if not present in the older snapshot yet.
    if (state.predicted && !out.some((p) => p.id === state.playerId)) {
        out.push(state.predicted);
    }
    return out;
}
function render() {
    const cfg = state.config;
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    if (!cfg)
        return;
    const cx = canvas.width / 2;
    const cy = canvas.height / 2;
    const margin = 24;
    const scale = (canvas.width / 2 - margin) / cfg.arenaRadius;
    const toScreen = (x, y) => [cx + x * scale, cy + y * scale];
    // Ring.
    ctx.beginPath();
    ctx.arc(cx, cy, cfg.arenaRadius * scale, 0, Math.PI * 2);
    ctx.fillStyle = "#0f151f";
    ctx.fill();
    ctx.lineWidth = 3;
    ctx.strokeStyle = "#2b3543";
    ctx.stroke();
    const players = interpolatedPlayers();
    for (const p of players) {
        const [sx, sy] = toScreen(p.pos.x, p.pos.y);
        const r = cfg.playerRadius * scale;
        const self = p.id === state.playerId;
        if (!p.alive) {
            ctx.globalAlpha = 0.25;
        }
        ctx.beginPath();
        ctx.arc(sx, sy, r, 0, Math.PI * 2);
        ctx.fillStyle = self ? "#4ade80" : "#60a5fa";
        ctx.fill();
        ctx.lineWidth = 2;
        ctx.strokeStyle = self ? "#bbf7d0" : "#bfdbfe";
        ctx.stroke();
        // Dash cooldown ring.
        if (p.dashCd > 0 && p.alive) {
            const frac = 1 - p.dashCd / cfg.dashCooldown;
            ctx.beginPath();
            ctx.arc(sx, sy, r + 4, -Math.PI / 2, -Math.PI / 2 + frac * Math.PI * 2);
            ctx.strokeStyle = "#fbbf24";
            ctx.lineWidth = 2;
            ctx.stroke();
        }
        // Health bar.
        if (p.alive) {
            const w = r * 2;
            const hf = Math.max(0, p.health / cfg.maxHealth);
            ctx.fillStyle = "#1f2733";
            ctx.fillRect(sx - r, sy - r - 10, w, 4);
            ctx.fillStyle = hf > 0.3 ? "#22c55e" : "#ef4444";
            ctx.fillRect(sx - r, sy - r - 10, w * hf, 4);
        }
        ctx.globalAlpha = 1;
        // Name.
        ctx.fillStyle = "#8b98a5";
        ctx.font = "11px ui-sans-serif, system-ui";
        ctx.textAlign = "center";
        ctx.fillText(self ? "you" : p.name ?? p.id.slice(-4), sx, sy + r + 14);
    }
    if (state.matchOver) {
        ctx.fillStyle = "rgba(0,0,0,0.55)";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        ctx.fillStyle = "#e6edf3";
        ctx.font = "bold 26px ui-sans-serif, system-ui";
        ctx.textAlign = "center";
        const won = state.winnerId === state.playerId;
        ctx.fillText(won ? "You win!" : "Match over", cx, cy - 6);
        ctx.font = "13px ui-sans-serif, system-ui";
        ctx.fillStyle = "#8b98a5";
        ctx.fillText("requeuing…", cx, cy + 20);
    }
}
function renderOdds() {
    const container = el("odds");
    const rows = [...state.odds].sort((a, b) => b.prob - a.prob);
    const nameOf = (id) => {
        const p = state.latest?.players.find((pp) => pp.id === id);
        if (id === state.playerId)
            return "you";
        return p?.name ?? id.slice(-4);
    };
    container.innerHTML = rows
        .map((o) => {
        const pct = (o.prob * 100).toFixed(0);
        return `<div class="odds-row">
        <span class="odds-name" style="color:${o.id === state.playerId ? "#4ade80" : "#e6edf3"}">${nameOf(o.id)}</span>
        <span class="odds-bar"><span class="odds-fill" style="width:${o.prob * 100}%"></span></span>
        <span class="odds-pct">${pct}%</span>
      </div>`;
    })
        .join("");
}
function renderHud() {
    el("s-status").textContent = state.status;
    el("s-tick").textContent = state.latest ? String(state.latest.tick) : "–";
    el("s-ping").textContent = state.pingMs ? `${state.pingMs.toFixed(0)} ms` : "–";
    el("s-pending").textContent = String(state.pending.length);
    el("s-recon").textContent = String(state.reconCount);
}
// Main loop: fixed-timestep prediction/input at tickHz, rendering every frame.
let acc = 0;
let last = performance.now();
function frame(now) {
    const dt = (now - last) / 1000;
    last = now;
    const step = state.config ? 1 / state.config.tickHz : 1 / 60;
    acc += dt;
    // Cap catch-up to avoid a spiral of death after a tab was backgrounded.
    let guard = 0;
    while (acc >= step && guard < 5) {
        stepLocal();
        acc -= step;
        guard++;
    }
    render();
    renderOdds();
    renderHud();
    requestAnimationFrame(frame);
}
connect();
requestAnimationFrame(frame);
