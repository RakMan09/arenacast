import { useEffect, useRef, useState } from "react";
import type { Config, ServerMsg, SnapshotMsg, Stats } from "./types";

// Convert a win probability to American ("moneyline") odds, the format a
// sportsbook shows.
function american(prob: number): string {
  if (prob <= 0) return "—";
  if (prob >= 1) return "-∞";
  if (prob >= 0.5) return `${Math.round(-(prob / (1 - prob)) * 100)}`;
  return `+${Math.round(((1 - prob) / prob) * 100)}`;
}

function nameOf(snap: SnapshotMsg | null, id: string): string {
  const p = snap?.players.find((pp) => pp.id === id);
  return p?.name ?? id.slice(-4);
}

export function App() {
  const [snap, setSnap] = useState<SnapshotMsg | null>(null);
  const [config, setConfig] = useState<Config | null>(null);
  const [status, setStatus] = useState<string>("connecting…");
  const [winner, setWinner] = useState<string>("");
  const [stats, setStats] = useState<Stats | null>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);

  // Spectator WebSocket with auto-reconnect.
  useEffect(() => {
    let ws: WebSocket | null = null;
    let closed = false;
    let retry: ReturnType<typeof setTimeout>;

    const open = () => {
      const proto = location.protocol === "https:" ? "wss" : "ws";
      ws = new WebSocket(`${proto}://${location.host}/spectate`);
      ws.onopen = () => setStatus("live");
      ws.onclose = () => {
        if (closed) return;
        setStatus("reconnecting…");
        retry = setTimeout(open, 1500);
      };
      ws.onmessage = (ev) => {
        const msg = JSON.parse(ev.data) as ServerMsg;
        if (msg.type === "welcome") setConfig(msg.config);
        else if (msg.type === "snapshot") {
          setSnap(msg);
          setWinner("");
          setStatus("live");
        } else if (msg.type === "status") {
          setStatus(msg.state);
          if (msg.state === "match_end") {
            setWinner(msg.winnerId ?? "");
            // Rejoin to follow the next available match.
            retry = setTimeout(() => ws?.close(), 1500);
          }
        }
      };
    };
    open();
    return () => {
      closed = true;
      clearTimeout(retry);
      ws?.close();
    };
  }, []);

  // Poll global stats (odds calibration, matches played).
  useEffect(() => {
    let active = true;
    const tick = async () => {
      try {
        const res = await fetch("/stats");
        if (active) setStats(await res.json());
      } catch {
        /* server may be down; ignore */
      }
    };
    tick();
    const iv = setInterval(tick, 1000);
    return () => {
      active = false;
      clearInterval(iv);
    };
  }, []);

  // Draw the mini arena.
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !config) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    const cx = canvas.width / 2;
    const cy = canvas.height / 2;
    const scale = (canvas.width / 2 - 12) / config.arenaRadius;

    ctx.beginPath();
    ctx.arc(cx, cy, config.arenaRadius * scale, 0, Math.PI * 2);
    ctx.fillStyle = "#0c111a";
    ctx.fill();
    ctx.strokeStyle = "#2b3543";
    ctx.lineWidth = 2;
    ctx.stroke();

    for (const p of snap?.players ?? []) {
      ctx.globalAlpha = p.alive ? 1 : 0.25;
      ctx.beginPath();
      ctx.arc(cx + p.pos.x * scale, cy + p.pos.y * scale, config.playerRadius * scale, 0, Math.PI * 2);
      ctx.fillStyle = "#60a5fa";
      ctx.fill();
      ctx.globalAlpha = 1;
    }
  }, [snap, config]);

  const odds = [...(snap?.odds ?? [])].sort((a, b) => b.prob - a.prob);

  return (
    <div className="app">
      <div className="header">
        <h1>
          Arena<span className="accent">Cast</span> <span className="tag">Sportsbook</span>
        </h1>
        <span className={`pill ${status === "live" ? "live" : ""}`}>{status}</span>
      </div>

      <div className="grid">
        <div className="card">
          <h2>Live Win Probability {snap ? `· ${snap.roomId}` : ""}</h2>
          {odds.length === 0 ? (
            <div className="empty">Waiting for a live match…</div>
          ) : (
            odds.map((o) => {
              const dead = !snap?.players.find((p) => p.id === o.id)?.alive;
              return (
                <div className="odds-row" key={o.id}>
                  <span className="odds-name">{nameOf(snap, o.id)}</span>
                  <span className="odds-bar">
                    <span
                      className={`odds-fill ${dead ? "dead" : ""}`}
                      style={{ width: `${o.prob * 100}%` }}
                    />
                  </span>
                  <span className="odds-pct">
                    {(o.prob * 100).toFixed(1)}%
                    <br />
                    <span className="american">{american(o.prob)}</span>
                  </span>
                </div>
              );
            })
          )}
          {winner && (
            <div className="empty">
              Winner: <b className="accent">{nameOf(snap, winner)}</b>
            </div>
          )}
        </div>

        <div className="card">
          <h2>Arena {snap ? `· tick ${snap.tick}` : ""}</h2>
          <canvas ref={canvasRef} className="mini" width={320} height={320} />
        </div>
      </div>

      <div className="card" style={{ marginTop: 20 }}>
        <h2>Model & Server</h2>
        <div className="stats">
          <div className="stat">
            <span>Active matches</span>
            <b>{stats?.activeRooms ?? "–"}</b>
          </div>
          <div className="stat">
            <span>In queue</span>
            <b>{stats?.waiting ?? "–"}</b>
          </div>
          <div className="stat">
            <span>Matches played</span>
            <b>{stats?.matchesPlayed ?? "–"}</b>
          </div>
          <div className="stat">
            <span>Odds samples</span>
            <b>{stats?.oddsSamples ?? "–"}</b>
          </div>
          <div className="stat">
            <span>Brier score</span>
            <b>{stats ? stats.brier.toFixed(4) : "–"}</b>
          </div>
          <div className="stat">
            <span>Log loss</span>
            <b>{stats ? stats.logLoss.toFixed(4) : "–"}</b>
          </div>
        </div>
      </div>
    </div>
  );
}
