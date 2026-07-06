// Package agent implements a headless ArenaCast player. It is shared by the
// `bots` load-testing CLI and the server's built-in DEMO_BOTS mode, so the demo
// bots exercise the exact same real WebSocket + anti-cheat path as external
// clients. Normal agents play a simple legal strategy; cheating agents send
// illegal inputs (oversized moves, dash spam, message floods) that the server
// clamps or rejects.
package agent

import (
	"context"
	"encoding/json"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"arenacast/server/proto"
	"arenacast/server/sim"
)

// Aggregate counters across all agents in this process.
var (
	connected int64
	inMatch   int64
	wins      int64
)

// Connected returns the number of currently connected agents.
func Connected() int64 { return atomic.LoadInt64(&connected) }

// InMatch returns the number of agents currently in an active match.
func InMatch() int64 { return atomic.LoadInt64(&inMatch) }

// Wins returns the total matches won by agents.
func Wins() int64 { return atomic.LoadInt64(&wins) }

// Options configures a single agent.
type Options struct {
	Addr    string        // server WebSocket base URL, e.g. ws://localhost:8080
	Name    string        // display name
	Cheat   bool          // send illegal inputs to exercise anti-cheat
	Latency time.Duration // simulated one-way latency added to sends
	Jitter  time.Duration // random additional latency up to this
	Loss    float64       // simulated packet loss fraction (0..1)
	Spam    int           // messages per tick for a cheating agent
	Seed    int64         // RNG seed
}

// Agent is one headless player that reconnects across matches until its context
// is cancelled.
type Agent struct {
	opts Options
	rng  *rand.Rand

	mu       sync.Mutex
	writeMu  sync.Mutex // gorilla forbids concurrent writes
	cfg      sim.Config
	playerID string
	snap     *proto.SnapshotMsg
	seq      uint64
	tick     uint64
	viewTick uint64
	over     bool
}

// New creates an agent.
func New(opts Options) *Agent {
	if opts.Spam <= 0 {
		opts.Spam = 20
	}
	return &Agent{opts: opts, rng: rand.New(rand.NewSource(opts.Seed))}
}

// Run keeps the agent connected across matches until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := a.session(ctx); err != nil && ctx.Err() == nil {
			time.Sleep(300 * time.Millisecond)
		}
	}
}

func (a *Agent) session(ctx context.Context) error {
	url := a.opts.Addr + "/ws?name=" + a.opts.Name
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	if err != nil {
		return err
	}
	defer ws.Close()

	atomic.AddInt64(&connected, 1)
	defer atomic.AddInt64(&connected, -1)

	a.mu.Lock()
	a.over = false
	a.seq = 0
	a.tick = 0
	a.snap = nil
	a.mu.Unlock()

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	go a.readLoop(sessCtx, cancel, ws)

	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	for {
		select {
		case <-sessCtx.Done():
			return sessCtx.Err()
		case <-ticker.C:
			a.mu.Lock()
			over := a.over
			hz := a.cfg.TickHz
			a.mu.Unlock()
			if over {
				return nil
			}
			if hz == 0 {
				continue
			}
			a.sendInputs(ws)
		}
	}
}

func (a *Agent) readLoop(ctx context.Context, cancel context.CancelFunc, ws *websocket.Conn) {
	defer cancel()
	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var env proto.Envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		switch env.Type {
		case "welcome":
			var m proto.WelcomeMsg
			if json.Unmarshal(data, &m) == nil {
				a.mu.Lock()
				a.cfg = m.Config
				a.playerID = m.PlayerID
				a.mu.Unlock()
			}
		case "snapshot":
			var m proto.SnapshotMsg
			if json.Unmarshal(data, &m) == nil {
				a.mu.Lock()
				a.snap = &m
				if m.Tick > 3 {
					a.viewTick = m.Tick - 3
				} else {
					a.viewTick = m.Tick
				}
				a.mu.Unlock()
			}
		case "status":
			var m proto.StatusMsg
			if json.Unmarshal(data, &m) == nil {
				if m.State == "match_start" {
					atomic.AddInt64(&inMatch, 1)
				}
				if m.State == "match_end" {
					atomic.AddInt64(&inMatch, -1)
					a.mu.Lock()
					if m.WinnerID == a.playerID {
						atomic.AddInt64(&wins, 1)
					}
					a.over = true
					a.mu.Unlock()
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func (a *Agent) sendInputs(ws *websocket.Conn) {
	a.mu.Lock()
	a.seq++
	a.tick++
	seq := a.seq
	tick := a.tick
	viewTick := a.viewTick
	move, dash := a.decide()
	a.mu.Unlock()

	msg := proto.InputMsg{Type: "input", Seq: seq, Tick: tick, ViewTick: viewTick, Move: move, Dash: dash}

	if a.opts.Cheat {
		// Oversized move (server clamps), constant dash (ignored on cooldown),
		// and a flood (rate limiter drops).
		msg.Move = sim.Vec2{X: move.X * 50, Y: move.Y * 50}
		msg.Dash = true
		for i := 0; i < a.opts.Spam; i++ {
			m := msg
			m.Seq = seq*100 + uint64(i)
			a.transmit(ws, m)
		}
		return
	}
	a.transmit(ws, msg)
}

func (a *Agent) transmit(ws *websocket.Conn, msg proto.InputMsg) {
	if a.opts.Loss > 0 && a.rng.Float64() < a.opts.Loss {
		return
	}
	delay := a.opts.Latency
	if a.opts.Jitter > 0 {
		delay += time.Duration(a.rng.Int63n(int64(a.opts.Jitter)))
	}
	write := func() {
		data, _ := json.Marshal(msg)
		a.writeMu.Lock()
		_ = ws.WriteMessage(websocket.TextMessage, data)
		a.writeMu.Unlock()
	}
	if delay > 0 {
		time.AfterFunc(delay, write)
	} else {
		write()
	}
}

// decide is the legal bot AI, operating on the latest snapshot (the realistic
// client view): retreat toward center near the edge, else chase and dash the
// nearest opponent.
func (a *Agent) decide() (sim.Vec2, bool) {
	if a.snap == nil {
		return sim.Vec2{}, false
	}
	var me *proto.PlayerState
	for i := range a.snap.Players {
		if a.snap.Players[i].ID == a.playerID {
			me = &a.snap.Players[i]
			break
		}
	}
	if me == nil || !me.Alive {
		return sim.Vec2{}, false
	}

	arena := a.cfg.ArenaRadius
	myDist := math.Hypot(me.Pos.X, me.Pos.Y)
	if myDist > arena*0.6 {
		dir := norm(sim.Vec2{X: -me.Pos.X, Y: -me.Pos.Y})
		return jitterDir(dir, a.rng, 0.15), false
	}

	var target *proto.PlayerState
	best := math.MaxFloat64
	for i := range a.snap.Players {
		p := &a.snap.Players[i]
		if p.ID == a.playerID || !p.Alive {
			continue
		}
		d := math.Hypot(p.Pos.X-me.Pos.X, p.Pos.Y-me.Pos.Y)
		if d < best {
			best = d
			target = p
		}
	}
	if target == nil {
		return jitterDir(sim.Vec2{X: 1}, a.rng, 1.0), false
	}
	dir := norm(sim.Vec2{X: target.Pos.X - me.Pos.X, Y: target.Pos.Y - me.Pos.Y})
	dash := best < a.cfg.PlayerRadius*4 && me.DashCD <= 0 && a.rng.Float64() < 0.3
	return jitterDir(dir, a.rng, 0.2), dash
}

func norm(v sim.Vec2) sim.Vec2 {
	l := math.Hypot(v.X, v.Y)
	if l == 0 {
		return sim.Vec2{}
	}
	return sim.Vec2{X: v.X / l, Y: v.Y / l}
}

func jitterDir(v sim.Vec2, rng *rand.Rand, amt float64) sim.Vec2 {
	return norm(sim.Vec2{
		X: v.X + (rng.Float64()*2-1)*amt,
		Y: v.Y + (rng.Float64()*2-1)*amt,
	})
}
