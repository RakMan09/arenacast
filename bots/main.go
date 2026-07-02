// Command bots runs headless ArenaCast players for load testing and to
// demonstrate server-authoritative anti-cheat. Normal bots play a simple but
// legal strategy (survive near the center, push opponents out). Cheating bots
// send illegal inputs (oversized move vectors, dash spam, message floods) which
// the server clamps or rejects, proving a client cannot fabricate state.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"arenacast/server/proto"
	"arenacast/server/sim"
)

type options struct {
	addr     string
	players  int
	cheaters int
	name     string
	latency  time.Duration
	jitter   time.Duration
	loss     float64
	duration time.Duration
	spam     int
}

var (
	connected int64
	inMatch   int64
	wins      int64
)

func main() {
	var o options
	flag.StringVar(&o.addr, "addr", "ws://localhost:8080", "server WebSocket base URL")
	flag.IntVar(&o.players, "players", 4, "number of bots to run")
	flag.IntVar(&o.cheaters, "cheaters", 0, "how many of the bots should cheat")
	flag.StringVar(&o.name, "name", "bot", "bot name prefix")
	flag.DurationVar(&o.latency, "latency", 0, "simulated one-way latency added to sends")
	flag.DurationVar(&o.jitter, "jitter", 0, "random additional latency up to this")
	flag.Float64Var(&o.loss, "loss", 0, "simulated packet loss fraction (0..1)")
	flag.DurationVar(&o.duration, "duration", 0, "run for this long then exit (0 = until Ctrl-C)")
	flag.IntVar(&o.spam, "spam", 20, "messages per tick sent by a cheating bot")
	flag.Parse()

	logger := log.New(os.Stdout, "bots ", log.LstdFlags|log.Lmsgprefix)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if o.duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.duration)
		defer cancel()
	}

	// Periodic stats line so load runs are observable.
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				logger.Printf("connected=%d inMatch=%d wins=%d",
					atomic.LoadInt64(&connected), atomic.LoadInt64(&inMatch), atomic.LoadInt64(&wins))
			}
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < o.players; i++ {
		cheat := i < o.cheaters
		name := fmt.Sprintf("%s-%d", o.name, i)
		if cheat {
			name = "cheater-" + name
		}
		b := &bot{opts: o, name: name, cheat: cheat, logger: logger, rng: rand.New(rand.NewSource(int64(i*7919 + 1)))}
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.run(ctx)
		}()
		// Stagger connects slightly to avoid a thundering herd.
		time.Sleep(time.Millisecond * 3)
	}
	wg.Wait()
	logger.Printf("done. matches won by bots: %d", atomic.LoadInt64(&wins))
}

type bot struct {
	opts   options
	name   string
	cheat  bool
	logger *log.Logger
	rng    *rand.Rand

	mu       sync.Mutex
	writeMu  sync.Mutex // serializes WebSocket writes (gorilla forbids concurrent writes)
	cfg      sim.Config
	playerID string
	snap     *proto.SnapshotMsg
	seq      uint64
	tick     uint64
	viewTick uint64
	over     bool
}

// run keeps the bot connected across matches until ctx is cancelled.
func (b *bot) run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := b.session(ctx); err != nil && ctx.Err() == nil {
			// Brief backoff before reconnecting.
			time.Sleep(300 * time.Millisecond)
		}
	}
}

// session runs one WebSocket connection (one match, then the server drops the
// player and we reconnect to requeue).
func (b *bot) session(ctx context.Context) error {
	url := b.opts.addr + "/ws?name=" + b.name
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	if err != nil {
		return err
	}
	defer ws.Close()

	atomic.AddInt64(&connected, 1)
	defer atomic.AddInt64(&connected, -1)

	b.mu.Lock()
	b.over = false
	b.seq = 0
	b.tick = 0
	b.snap = nil
	b.mu.Unlock()

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Reader goroutine.
	go b.readLoop(sessCtx, cancel, ws)

	// Control loop: send inputs at the tick rate once we know the config.
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	for {
		select {
		case <-sessCtx.Done():
			return sessCtx.Err()
		case <-ticker.C:
			b.mu.Lock()
			over := b.over
			hz := b.cfg.TickHz
			b.mu.Unlock()
			if over {
				// Match ended; close so run() reconnects to requeue.
				return nil
			}
			if hz == 0 {
				continue // not welcomed yet
			}
			b.sendInputs(ws)
		}
	}
}

func (b *bot) readLoop(ctx context.Context, cancel context.CancelFunc, ws *websocket.Conn) {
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
				b.mu.Lock()
				b.cfg = m.Config
				b.playerID = m.PlayerID
				b.mu.Unlock()
			}
		case "snapshot":
			var m proto.SnapshotMsg
			if json.Unmarshal(data, &m) == nil {
				b.mu.Lock()
				b.snap = &m
				// A spectator-style view tick a few ticks in the past.
				if m.Tick > 3 {
					b.viewTick = m.Tick - 3
				} else {
					b.viewTick = m.Tick
				}
				b.mu.Unlock()
			}
		case "status":
			var m proto.StatusMsg
			if json.Unmarshal(data, &m) == nil {
				if m.State == "match_start" {
					atomic.AddInt64(&inMatch, 1)
				}
				if m.State == "match_end" {
					atomic.AddInt64(&inMatch, -1)
					b.mu.Lock()
					if m.WinnerID == b.playerID {
						atomic.AddInt64(&wins, 1)
					}
					b.over = true
					b.mu.Unlock()
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// sendInputs computes and transmits this tick's input(s).
func (b *bot) sendInputs(ws *websocket.Conn) {
	b.mu.Lock()
	b.seq++
	b.tick++
	seq := b.seq
	tick := b.tick
	viewTick := b.viewTick
	move, dash := b.decide()
	b.mu.Unlock()

	msg := proto.InputMsg{Type: "input", Seq: seq, Tick: tick, ViewTick: viewTick, Move: move, Dash: dash}

	if b.cheat {
		// Oversized move (server clamps to unit length), constant dash (server
		// ignores while on cooldown), and a message flood (rate limiter drops).
		msg.Move = sim.Vec2{X: move.X * 50, Y: move.Y * 50}
		msg.Dash = true
		for i := 0; i < b.opts.spam; i++ {
			m := msg
			m.Seq = seq*100 + uint64(i)
			b.transmit(ws, m)
		}
		return
	}
	b.transmit(ws, msg)
}

// transmit applies simulated network conditions then writes the message.
func (b *bot) transmit(ws *websocket.Conn, msg proto.InputMsg) {
	if b.opts.loss > 0 && b.rng.Float64() < b.opts.loss {
		return // dropped packet
	}
	delay := b.opts.latency
	if b.opts.jitter > 0 {
		delay += time.Duration(b.rng.Int63n(int64(b.opts.jitter)))
	}
	write := func() {
		data, _ := json.Marshal(msg)
		b.writeMu.Lock()
		_ = ws.WriteMessage(websocket.TextMessage, data)
		b.writeMu.Unlock()
	}
	if delay > 0 {
		time.AfterFunc(delay, write)
	} else {
		write()
	}
}

// decide is the (legal) bot AI: retreat toward the center when near the edge,
// otherwise chase the nearest opponent and dash when close.
func (b *bot) decide() (sim.Vec2, bool) {
	if b.snap == nil {
		return sim.Vec2{}, false
	}
	var me *proto.PlayerState
	for i := range b.snap.Players {
		if b.snap.Players[i].ID == b.playerID {
			me = &b.snap.Players[i]
			break
		}
	}
	if me == nil || !me.Alive {
		return sim.Vec2{}, false
	}

	arena := b.cfg.ArenaRadius
	myDist := math.Hypot(me.Pos.X, me.Pos.Y)

	// Survival: if drifting toward the edge, steer back to center.
	if myDist > arena*0.6 {
		dir := norm(sim.Vec2{X: -me.Pos.X, Y: -me.Pos.Y})
		return jitterDir(dir, b.rng, 0.15), false
	}

	// Aggression: head for the nearest opponent.
	var target *proto.PlayerState
	best := math.MaxFloat64
	for i := range b.snap.Players {
		p := &b.snap.Players[i]
		if p.ID == b.playerID || !p.Alive {
			continue
		}
		d := math.Hypot(p.Pos.X-me.Pos.X, p.Pos.Y-me.Pos.Y)
		if d < best {
			best = d
			target = p
		}
	}
	if target == nil {
		return jitterDir(sim.Vec2{X: 1}, b.rng, 1.0), false
	}
	dir := norm(sim.Vec2{X: target.Pos.X - me.Pos.X, Y: target.Pos.Y - me.Pos.Y})
	dash := best < b.cfg.PlayerRadius*4 && me.DashCD <= 0 && b.rng.Float64() < 0.3
	return jitterDir(dir, b.rng, 0.2), dash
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
