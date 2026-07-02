# P7 — ArenaCast: a server-authoritative multiplayer arena with a live odds engine

> Covers two clusters at once: gaming (Epic/Roblox/SciPlay) and sports-betting (DraftKings/SeatGeek).

## 1. What it is

ArenaCast is a fast `.io`-style physics arena — say, multiplayer **sumo** or **asteroids** — where the **server is the single source of truth**, plus a spectator "sportsbook" sidebar that computes **live win probabilities** for each player as the match unfolds.

Two fun things are happening: a real-time authoritative game backend, and a real-time **risk/probability engine** watching the match and quoting odds. The game side is exactly what game backends need (authoritative tick loop, client prediction/reconciliation, lag compensation, matchmaking, anti-cheat); the odds side speaks directly to the sports-betting subset.

## 2. What you'll demonstrate

- **Authoritative server netcode** — the server simulates; clients only send inputs.
- **Client-side prediction + server reconciliation** — smooth play despite latency.
- **Lag compensation** — fair hit/collision resolution across differing pings.
- **Matchmaking** and session/room management.
- **Server-authoritative anti-cheat** — clients can't fabricate state.
- **Real-time probabilistic modeling** — a streaming win-probability estimator, ideally calibrated.

## 3. Tech stack (and why)

- **Go** (goroutines fit a tick loop + many connections) or **C++**; **WebSocket** for the transport (easy browser clients; upgrade to UDP as a stretch for real games).
- **A lightweight browser client** (TypeScript + Canvas) or **headless bots** for load.
- **Redis** — matchmaking queue + session/room state.
- **A small analytics panel** (React) for the live odds + match stats.
- **Docker Compose**, a bot-driven **load harness**.

## 4. Architecture

```mermaid
flowchart TD
  C1["Client 1 - input + prediction"] -->|inputs| GS["Game server - authoritative tick"]
  C2["Client 2"] -->|inputs| GS
  Bots["Headless bots - load"] --> GS
  GS -->|state snapshots| C1
  GS -->|state snapshots| C2
  GS --> MM["Matchmaking - Redis queue"]
  GS --> Odds["Odds engine - win-prob per tick"]
  Odds --> Spec["Spectator panel - live odds"]
  GS --> AntiCheat["Anti-cheat validation"]
```

## 5. Core concepts / data

- **Tick:** the server advances the simulation at a fixed rate (e.g., 30 or 60 Hz). Each tick: apply queued inputs, step physics, resolve collisions, broadcast a state snapshot (or delta).
- **Input message:** `{ playerId, seq, tick, action }` (move/dash/etc.).
- **Snapshot:** authoritative positions/velocities/health, tagged with the server tick and the last-processed input seq per player (needed for reconciliation).
- **Match state -> odds:** features like position advantage, health, ring control, momentum feed a model that outputs each player's win probability.

## 6. Implementation plan (milestones)

**M1 — Authoritative tick loop + one client.** Server runs a fixed-timestep loop, accepts inputs over WebSocket, steps simple physics, and broadcasts snapshots. One browser client renders the state (no prediction yet — will feel laggy; that's expected).

**M2 — Client-side prediction + reconciliation.** Client applies its own inputs immediately (prediction) and stores them with seq numbers. When an authoritative snapshot arrives, the client rewinds to the server state and **replays** unacknowledged inputs (reconciliation). Movement now feels instant but stays server-correct.

**M3 — Interpolation + lag compensation.** Interpolate other players' positions between snapshots for smoothness. For hits/collisions, implement lag compensation (server rewinds to the shooter's view time when validating). Add artificial latency/jitter to test.

**M4 — Matchmaking + rooms.** A matchmaking queue (Redis) groups players into rooms/matches; handle join/leave, match start/end, and multiple concurrent matches.

**M5 — Anti-cheat.** Server validates every input (speed caps, cooldowns, bounds), rate-limits messages, and ignores impossible states. Add a bot that *tries* to cheat (teleport, spam) and show it's rejected.

**M6 — Live odds engine.** Each tick (or every few), compute each player's win probability from match state. Start heuristic (logistic function of advantage features); optionally train a calibrated model from recorded match outcomes. Stream odds to a spectator panel.

**M7 — Load + polish.** Headless bots drive many concurrent players; measure tick stability and update latency under load.

## 7. The hard parts, explained

- **Fixed timestep vs. wall clock:** the simulation must advance in fixed steps for determinism/fairness even if the loop wakes late; accumulate elapsed time and step accordingly.
- **Reconciliation correctness:** the client must keep inputs until the server acks them and replay *exactly* those not yet reflected — off-by-one on seq numbers causes rubber-banding.
- **Lag compensation fairness:** rewinding to the shooter's view can feel unfair to the target ("shot behind a wall"); understand and be able to discuss the trade-off.
- **Anti-cheat is authority, not detection:** because the server simulates, a client literally cannot move faster than allowed — you validate inputs, you don't trust client state. That's the whole security model.
- **Odds calibration:** a good probability model is judged by calibration (Brier score / log-loss), not just accuracy — record outcomes and evaluate.

## 8. Testing & correctness

- **Deterministic sim tests:** same inputs -> same state (enables reproducible tests).
- **Reconciliation tests:** simulate delayed/dropped snapshots; assert the client converges to server state with no permanent desync.
- **Lag-comp tests:** two clients with different pings; assert hit resolution matches the shooter's view within tolerance.
- **Anti-cheat tests:** cheating bot's illegal inputs are rejected; legitimate play is unaffected.
- **Odds tests:** on recorded matches, assert the model is calibrated (Brier score below a threshold) and that a decisive lead yields high probability.

## 9. Benchmarking & metrics

- **Concurrent players per instance** at a stable tick rate.
- **p99 state-update latency** under load.
- **Desync-free** under simulated packet loss (report the loss %, e.g., 10%).
- **Odds model calibration** (Brier / log-loss) and per-tick odds latency.

## 10. How to run

```bash
docker compose up -d          # redis
go run ./server               # authoritative game server
npm --prefix client run dev   # browser client
go run ./bots --players 500   # headless load bots
```

## 11. Suggested repo structure

```
arenacast/
  server/
    sim/          # fixed-timestep physics + collision
    net/          # WebSocket, snapshots/deltas, input handling
    match/        # matchmaking + rooms (Redis)
    anticheat/    # input validation + rate limiting
    odds/         # win-probability engine
  client/         # TS + Canvas: prediction, reconciliation, interpolation
  bots/           # headless load + cheating bot
  spectator/      # live odds panel
  docker-compose.yml
  README.md       # netcode model, reconciliation, anti-cheat, odds calibration
```

## 12. Stretch goals

- **UDP transport** with your own reliability layer (closer to real game netcode).
- **Calibrated ML odds model** trained on recorded matches; report Brier score improvement over the heuristic.
- **Replay + spectator mode** (record inputs, replay any match deterministically).
- A **DraftKings-style parlay/risk panel** across multiple concurrent matches.

## Resume bullets (tune with your real numbers)

- Built **ArenaCast**, a server-authoritative multiplayer arena (**Go**, **WebSocket**) with a **60 Hz** tick loop, **client-side prediction + server reconciliation**, and lag compensation, holding a stable tick with **500+** concurrent simulated players.
- Added matchmaking, server-authoritative **anti-cheat**, and a real-time **win-probability engine** (calibrated to **Brier X**) updating every tick, verified desync-free under **10% simulated packet loss**.
