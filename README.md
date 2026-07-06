# ArenaCast

A server-authoritative multiplayer arena (2D "sumo") with a live win-probability
odds engine. The **server is the single source of truth**: clients only send
inputs, the server simulates, and a spectator "sportsbook" quotes live win
probabilities each tick.

This implements the design in [`P7-ArenaCast.md`](P7-ArenaCast.md): an
authoritative tick loop, client-side prediction + reconciliation, entity
interpolation, lag compensation, matchmaking, server-authoritative anti-cheat,
and a calibrated live odds model.

## Live demo

![ArenaCast live match with the win-probability board](docs/demo.gif)

*(The clip above is rendered directly from the real simulation + odds engine by
[`cmd/arenacast-gif`](cmd/arenacast-gif) — genuine frames, not a mockup.)*

**Playable, zero-backend demo on GitHub Pages:** https://rakman09.github.io/arenacast/

It compiles the **real Go simulation and odds engine to WebAssembly** and runs
them entirely in the browser — the same code the automated tests cover — so it is
a genuine demonstration, not a mock. Play sumo against bots (or spectate), and
watch the live win-probability board and the running odds calibration (Brier
score) update in real time. See [`web/`](web) and
[`cmd/arenacast-wasm`](cmd/arenacast-wasm).

**Live full-stack demo (real netcode):** deploy the server to Fly.io/Render with
built-in demo bots so a single URL always shows live matches, the playable client
at `/`, and the spectator sportsbook at `/spectator/`. See
[Hosting the live demo](#hosting-the-live-demo).

```mermaid
flowchart TD
  C1["Browser client - prediction"] -->|inputs| GS["Game server - authoritative 60Hz tick"]
  Bots["Headless / cheat bots"] -->|inputs| GS
  GS -->|snapshots + lastAckSeq + odds| C1
  GS --> MM["Matchmaking store (memory / Redis)"]
  GS --> Odds["Odds engine - win-prob per tick"]
  Odds --> Spec["React spectator panel"]
  GS --> AC["Anti-cheat: validate / rate-limit"]
```

## The game

Players are circles in a circular ring. Hold **WASD/arrows** to move, **Space**
to dash (a cooldown-gated impulse). Collisions transfer momentum; leaving the
ring (or running out of health) eliminates you. Last player standing wins.

## Repo structure

```
server/
  sim/         fixed-timestep physics, collisions, ring elimination, lag-comp helpers
  net/         WebSocket transport, connection pumps, snapshot broadcast
  match/       matchmaking Store (memory + Redis), Matchmaker, Room tick loop
  anticheat/   input validation + token-bucket rate limiting
  odds/        win-probability model + calibration (Brier / log-loss)
  proto/       shared wire message types + Client interface
  main.go      wires everything together (incl. DEMO_BOTS mode)
  ai/          shared bot decision logic (used by bots + the WASM demo)
  demo/        in-process engine driving bot/human matches (WASM demo backend)
bots/          headless load bots + cheating bot
  agent/       reusable bot player (shared by the CLI and server DEMO_BOTS)
client/        TS + Canvas: prediction, reconciliation, interpolation
spectator/     React sportsbook: live odds + match stats
cmd/arenacast-wasm/  Go->WebAssembly entrypoint for the browser demo
cmd/arenacast-gif/   renders a real match to docs/demo.gif
web/           static GitHub Pages demo (loads the WASM engine)
deploy/        fly.toml + render.yaml for the hosted live demo
.devcontainer/ GitHub Codespaces / VS Code dev container
.github/workflows/pages.yml  builds WASM + web bundle and deploys to Pages
docker-compose.yml, Dockerfile, Makefile
```

## How to run

Requires Go 1.22+ and Node 18+.

```bash
# 1. Game server (uses in-memory matchmaking; no Redis needed)
go run ./server

# 2. Browser client (Vite dev server on :5173, proxies WS to :8080)
npm --prefix client install && npm --prefix client run dev

# 3. Spectator odds panel (Vite dev server on :5174)
npm --prefix spectator install && npm --prefix spectator run dev

# 4. Headless load bots (start N players; some can cheat)
go run ./bots --players 500 --cheaters 5
```

Open two browser tabs on http://localhost:5173 (matches need >= 2 players) and
the sportsbook on http://localhost:5174. Or just run the bots and watch the
spectator panel.

### Browser demo locally (no server)

```bash
# Build the WASM engine + runtime into the demo's public dir, then serve it.
GOOS=js GOARCH=wasm go build -o web/public/arenacast.wasm ./cmd/arenacast-wasm
cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" web/public/   # or lib/wasm on Go >= 1.24
npm --prefix web install && npm --prefix web run dev
```

Deployment to GitHub Pages is automated by
[`.github/workflows/pages.yml`](.github/workflows/pages.yml) on pushes to `main`.
One-time setup: in the repo **Settings > Pages**, set **Source** to **GitHub
Actions**. The Vite base path defaults to `/arenacast/` (override with
`BASE_PATH` if your repo has a different name).

### With Redis + Docker

```bash
docker compose up -d --build   # redis + server (+ bundled client at /)
```

The server uses Redis when `REDIS_ADDR` is set and reachable, otherwise it falls
back to the in-memory store automatically.

### Hosting the live demo

For a public, always-live full-stack demo (real WebSocket netcode, not just the
in-browser sim), deploy the Docker image. It serves the client at `/`, the
spectator at `/spectator/`, and runs `DEMO_BOTS` in-process bots so matches are
always in progress. Config is provided for two zero-cost hosts:

```bash
# Fly.io
fly launch --copy-config --config deploy/fly.toml --no-deploy   # set a unique app name
fly deploy --config deploy/fly.toml

# Render.com: New > Blueprint, point at this repo (uses deploy/render.yaml)
```

The built-in demo bots use the exact same WebSocket + anti-cheat path as external
players (see [`bots/agent`](bots/agent)), so what visitors watch is genuinely the
authoritative server at work.

### GitHub Codespaces

A [`.devcontainer`](.devcontainer) is included: open the repo in Codespaces and
run `make server` + `make bots` (ports 8080/5173/5174 are forwarded).

### Configuration (env vars)

| Var | Default | Meaning |
| --- | --- | --- |
| `ADDR` | `:8080` | HTTP/WebSocket listen address |
| `TICK_HZ` | `60` | Simulation tick rate |
| `MIN_PLAYERS` / `MAX_PLAYERS` | `2` / `4` | Room size bounds |
| `QUICK_START_MS` | `3000` | Wait before starting with `MIN_PLAYERS` |
| `REDIS_ADDR` | _(unset)_ | Enable the Redis matchmaking store |
| `CLIENT_DIR` | _(unset)_ | Serve a built client bundle at `/` |
| `SPECTATOR_DIR` | _(unset)_ | Serve a built spectator bundle at `/spectator/` |
| `DEMO_BOTS` | `0` | Launch N in-process bots so matches are always live |
| `DEMO_CHEATERS` | `0` | How many of the demo bots send illegal inputs |
| `STATIC_DIR` | _(unset)_ | Deprecated alias for `CLIENT_DIR` |

## Netcode model

**Authoritative fixed-timestep loop.** Each room advances its world at a fixed
`dt = 1/TickHz` using an accumulator (`server/match/room.go`), so the simulation
steps deterministically even when the loop wakes late. Each tick applies at most
one input per player, steps physics, resolves collisions, eliminates players who
leave the ring, computes odds, and broadcasts a snapshot.

**Client-side prediction (M2).** The client applies its own inputs immediately
using physics identical to the server (`client/src/physics.ts` mirrors
`server/sim/world.go`'s `StepPlayer`) and buffers each input with a sequence
number.

**Reconciliation (M2).** Every snapshot carries each player's
`lastProcessedSeq`. On receipt the client snaps its player to the authoritative
state, discards acknowledged inputs, and **replays** the still-unacknowledged
inputs. Applying exactly the inputs after `lastProcessedSeq` (no off-by-one) is
what prevents rubber-banding.

**Interpolation (M3).** Remote players are rendered ~100 ms in the past and
interpolated between the two bracketing snapshots for smoothness.

**Lag compensation (M3).** The server keeps a ring buffer of recent world states
(`server/sim/history.go`). When a dash-attack fires, the server rewinds to the
attacker's **view tick** (reported by the client) and resolves the hit against
that past state (`server/sim/lagcomp.go`), so a dash connects based on what the
attacker actually saw. The fairness trade-off ("shot behind a wall" from the
target's perspective) is inherent to lag compensation.

Test the netcode under adverse conditions with the bots:

```bash
go run ./bots --players 8 --latency 80ms --jitter 40ms --loss 0.1
```

## Anti-cheat: authority, not detection

Because the server simulates everything, a client **cannot** move faster than
allowed or teleport — there is no message that sets position. The server:

- clamps move vectors to unit length (no fabricated thrust),
- rejects stale/duplicate input sequence numbers and non-finite values,
- enforces dash cooldown in the simulation (a spammed dash is simply ignored),
- rate-limits messages per connection with a token bucket
  (`server/anticheat/anticheat.go`).

Run cheating bots and watch them get clamped/rate-limited without any advantage:

```bash
go run ./bots --players 6 --cheaters 6
```

## Odds engine & calibration

Each tick the model (`server/odds/odds.go`) extracts per-player advantage
features — centrality (distance from ring center), health fraction, and inward
control (velocity toward center) — and produces win probabilities via a softmax
over a weighted logistic score across living players.

A good probability model is judged by **calibration**, not accuracy. Every match
records its predictions; once the winner is known they become labeled samples and
we report the **Brier score** and **log loss** at `GET /stats` and in the
spectator panel. For 4-player matches the uniform baseline Brier is 0.1875; the
heuristic scores well below that. See `TestOddsCalibration` in
`server/odds/odds_test.go`.

## Quantifiable metrics

Measured on a single shared-CPU dev VM (numbers scale with hardware; all are
reproducible with the commands below). `GET /stats` reports live figures.

| Metric | Result | How it's measured |
| --- | --- | --- |
| Tick rate | **60 Hz** fixed timestep | `TICK_HZ`; deterministic accumulator loop |
| Concurrent players (1 instance) | **300** across **~50** simultaneous matches | 300-bot load test, `/stats` `activeRooms` |
| Match throughput | **~540 matches in ~18 s** | same load test, `/stats` `matchesPlayed` |
| Stability under loss | **desync-free, 0 panics @ 10% packet loss + 30 ms jitter** | `-race` server + bots with `--loss 0.1 --jitter 30ms` |
| Odds calibration (under load) | **Brier ≈ 0.094** on **310k+** samples | `/stats` during the load test |
| Odds calibration (offline) | **Brier 0.069** vs **0.1875** uniform baseline | `TestOddsCalibration` (400×4-player matches) |
| Anti-cheat | cheat bots' moves **clamped**, floods **rate-limited** (100s–1000s dropped/conn) | `--cheaters` run, server logs |
| Data races | **0** | `go test -race ./...` + `-race` server under load |
| WASM demo size | **2.8 MB (~700 KB gzip)** | `cmd/arenacast-wasm` build output |
| Automated tests | **19 tests across 5 packages**, all passing | `go test ./...` |

Reproduce the load benchmark:

```bash
go run ./server &                                   # or: DEMO_BOTS=8 go run ./server
go run ./bots --players 300 --cheaters 10 --loss 0.1 --jitter 30ms --duration 18s
curl -s localhost:8080/stats | jq
```

## Proof it works (verification)

Different audiences can confirm ArenaCast actually works, not just runs:

1. **Correctness (objective).** `go test -race ./...` passes: determinism,
   reconciliation convergence under delayed/dropped snapshots, lag-compensated
   hit resolution, anti-cheat rejection, matchmaking, and odds calibration
   (Brier 0.069 vs 0.1875 baseline).
2. **See it live (30 s).** Open the [GitHub Pages demo](https://rakman09.github.io/arenacast/),
   or run `make demo`, or `go run ./server` + bots and watch the odds move.
3. **Metrics under load.** Hit `GET /stats` during the benchmark above and watch
   `activeRooms`, `matchesPlayed`, and the Brier score on hundreds of thousands
   of real samples.
4. **Anti-cheat on purpose.** `go run ./bots --players 6 --cheaters 6` — the
   server logs show illegal inputs clamped and floods dropped, with no advantage
   gained.

## Testing

```bash
make test     # go test ./...
make race     # go test -race ./...
make build    # build server, bots, client, spectator
```

Covered: deterministic simulation, prediction/reconciliation convergence under
delayed/dropped snapshots, lag-compensated hit resolution, anti-cheat rejection,
matchmaking room formation, the in-browser demo engine, and odds calibration.

## Stretch goals (not implemented)

UDP transport with a custom reliability layer, a trained/calibrated ML odds
model, deterministic replay/scrub, and a multi-match parlay panel.
