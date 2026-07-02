import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useEffect, useRef, useState } from "react";
// Convert a win probability to American ("moneyline") odds, the format a
// sportsbook shows.
function american(prob) {
    if (prob <= 0)
        return "—";
    if (prob >= 1)
        return "-∞";
    if (prob >= 0.5)
        return `${Math.round(-(prob / (1 - prob)) * 100)}`;
    return `+${Math.round(((1 - prob) / prob) * 100)}`;
}
function nameOf(snap, id) {
    const p = snap?.players.find((pp) => pp.id === id);
    return p?.name ?? id.slice(-4);
}
export function App() {
    const [snap, setSnap] = useState(null);
    const [config, setConfig] = useState(null);
    const [status, setStatus] = useState("connecting…");
    const [winner, setWinner] = useState("");
    const [stats, setStats] = useState(null);
    const canvasRef = useRef(null);
    // Spectator WebSocket with auto-reconnect.
    useEffect(() => {
        let ws = null;
        let closed = false;
        let retry;
        const open = () => {
            const proto = location.protocol === "https:" ? "wss" : "ws";
            ws = new WebSocket(`${proto}://${location.host}/spectate`);
            ws.onopen = () => setStatus("live");
            ws.onclose = () => {
                if (closed)
                    return;
                setStatus("reconnecting…");
                retry = setTimeout(open, 1500);
            };
            ws.onmessage = (ev) => {
                const msg = JSON.parse(ev.data);
                if (msg.type === "welcome")
                    setConfig(msg.config);
                else if (msg.type === "snapshot") {
                    setSnap(msg);
                    setWinner("");
                    setStatus("live");
                }
                else if (msg.type === "status") {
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
                if (active)
                    setStats(await res.json());
            }
            catch {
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
        if (!canvas || !config)
            return;
        const ctx = canvas.getContext("2d");
        if (!ctx)
            return;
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
    return (_jsxs("div", { className: "app", children: [_jsxs("div", { className: "header", children: [_jsxs("h1", { children: ["Arena", _jsx("span", { className: "accent", children: "Cast" }), " ", _jsx("span", { className: "tag", children: "Sportsbook" })] }), _jsx("span", { className: `pill ${status === "live" ? "live" : ""}`, children: status })] }), _jsxs("div", { className: "grid", children: [_jsxs("div", { className: "card", children: [_jsxs("h2", { children: ["Live Win Probability ", snap ? `· ${snap.roomId}` : ""] }), odds.length === 0 ? (_jsx("div", { className: "empty", children: "Waiting for a live match\u2026" })) : (odds.map((o) => {
                                const dead = !snap?.players.find((p) => p.id === o.id)?.alive;
                                return (_jsxs("div", { className: "odds-row", children: [_jsx("span", { className: "odds-name", children: nameOf(snap, o.id) }), _jsx("span", { className: "odds-bar", children: _jsx("span", { className: `odds-fill ${dead ? "dead" : ""}`, style: { width: `${o.prob * 100}%` } }) }), _jsxs("span", { className: "odds-pct", children: [(o.prob * 100).toFixed(1), "%", _jsx("br", {}), _jsx("span", { className: "american", children: american(o.prob) })] })] }, o.id));
                            })), winner && (_jsxs("div", { className: "empty", children: ["Winner: ", _jsx("b", { className: "accent", children: nameOf(snap, winner) })] }))] }), _jsxs("div", { className: "card", children: [_jsxs("h2", { children: ["Arena ", snap ? `· tick ${snap.tick}` : ""] }), _jsx("canvas", { ref: canvasRef, className: "mini", width: 320, height: 320 })] })] }), _jsxs("div", { className: "card", style: { marginTop: 20 }, children: [_jsx("h2", { children: "Model & Server" }), _jsxs("div", { className: "stats", children: [_jsxs("div", { className: "stat", children: [_jsx("span", { children: "Active matches" }), _jsx("b", { children: stats?.activeRooms ?? "–" })] }), _jsxs("div", { className: "stat", children: [_jsx("span", { children: "In queue" }), _jsx("b", { children: stats?.waiting ?? "–" })] }), _jsxs("div", { className: "stat", children: [_jsx("span", { children: "Matches played" }), _jsx("b", { children: stats?.matchesPlayed ?? "–" })] }), _jsxs("div", { className: "stat", children: [_jsx("span", { children: "Odds samples" }), _jsx("b", { children: stats?.oddsSamples ?? "–" })] }), _jsxs("div", { className: "stat", children: [_jsx("span", { children: "Brier score" }), _jsx("b", { children: stats ? stats.brier.toFixed(4) : "–" })] }), _jsxs("div", { className: "stat", children: [_jsx("span", { children: "Log loss" }), _jsx("b", { children: stats ? stats.logLoss.toFixed(4) : "–" })] })] })] })] }));
}
