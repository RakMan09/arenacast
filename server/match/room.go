package match

import (
	"context"
	"log"
	"sync"
	"time"

	"arenacast/server/odds"
	"arenacast/server/proto"
	"arenacast/server/sim"
)

const (
	maxInputQueue   = 8   // per-player buffered inputs (anti-flood + jitter buffer)
	historyTicks    = 120 // ~2s of snapshot history at 60Hz for lag comp
	maxMatchSeconds = 180 // safety cap so a stalemate cannot run forever
)

// submittedInput is a validated input queued by a connection for a room.
type submittedInput struct {
	playerID string
	seq      uint64
	viewTick uint64
	act      sim.Action
}

// Room owns a single match: its authoritative world, tick loop, connected
// players and spectators, and its odds engine.
type Room struct {
	ID     string
	cfg    sim.Config
	model  odds.Model
	tickHz float64

	world    *sim.World
	history  *sim.History
	recorder *odds.Recorder

	store  Store
	logger *log.Logger

	mu           sync.Mutex
	players      map[string]proto.Client
	spectators   map[string]proto.Client
	queues       map[string][]submittedInput
	pendingLeave map[string]bool

	onEnd func(roomID, winnerID string, samples []odds.Sample)

	startWall time.Time
	ended     bool
	winner    string
}

// NewRoom builds a room for the given player connections and spawns them evenly
// around the ring.
func NewRoom(id string, clients []proto.Client, cfg sim.Config, model odds.Model, store Store, logger *log.Logger, onEnd func(string, string, []odds.Sample)) *Room {
	r := &Room{
		ID:           id,
		cfg:          cfg,
		model:        model,
		tickHz:       cfg.TickHz,
		world:        sim.NewWorld(cfg),
		history:      sim.NewHistory(historyTicks),
		recorder:     odds.NewRecorder(),
		store:        store,
		logger:       logger,
		players:      make(map[string]proto.Client),
		spectators:   make(map[string]proto.Client),
		queues:       make(map[string][]submittedInput),
		pendingLeave: make(map[string]bool),
		onEnd:        onEnd,
	}
	spawns := sim.RingSpawns(len(clients), cfg.SpawnRadius)
	for i, c := range clients {
		r.players[c.ID()] = c
		r.world.AddPlayer(c.ID(), c.Name(), spawns[i])
	}
	return r
}

// SubmitInput queues a validated input from a player. It is safe to call from any
// connection goroutine and never blocks the tick loop. The caller (network
// layer) is responsible for anti-cheat validation before submitting.
func (r *Room) SubmitInput(playerID string, seq, viewTick uint64, act sim.Action) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return
	}
	if _, ok := r.players[playerID]; !ok {
		return
	}
	in := submittedInput{playerID: playerID, seq: seq, viewTick: viewTick, act: act}
	q := r.queues[playerID]
	if len(q) >= maxInputQueue {
		// Drop the oldest to bound memory and latency under flood.
		q = q[1:]
	}
	r.queues[playerID] = append(q, in)
}

// AddSpectator registers a spectator connection to receive snapshots and odds.
func (r *Room) AddSpectator(c proto.Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		c.Send(proto.StatusMsg{Type: "status", State: "match_end", RoomID: r.ID, WinnerID: r.winner})
		return
	}
	r.spectators[c.ID()] = c
}

// Remove marks a player or spectator as gone. Players are eliminated on the next
// tick; spectators are simply dropped.
func (r *Room) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.players[id]; ok {
		r.pendingLeave[id] = true
	}
	delete(r.spectators, id)
}

// HasPlayer reports whether id is a player in this room.
func (r *Room) HasPlayer(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.players[id]
	return ok
}

// Run executes the fixed-timestep tick loop until the match ends or ctx is
// cancelled. It uses an accumulator so the simulation advances in exact fixed
// steps even when the loop wakes late.
func (r *Room) Run(ctx context.Context) {
	dt := r.cfg.Dt()
	r.startWall = time.Now()

	r.broadcast(proto.StatusMsg{Type: "status", State: "match_start", RoomID: r.ID, Players: len(r.players)})
	r.persist(StatusActive, "")

	ticker := time.NewTicker(time.Duration(dt * float64(time.Second)))
	defer ticker.Stop()

	var accumulator float64
	last := time.Now()

	for {
		select {
		case <-ctx.Done():
			r.finish("")
			return
		case now := <-ticker.C:
			frame := now.Sub(last).Seconds()
			last = now
			// Guard against huge frames after a pause; cap the catch-up work.
			if frame > 0.25 {
				frame = 0.25
			}
			accumulator += frame
			for accumulator >= dt {
				r.step()
				accumulator -= dt
				if winner, done := r.world.Winner(); done {
					r.finish(winner)
					return
				}
				if time.Since(r.startWall) > maxMatchSeconds*time.Second {
					// Decide by best remaining position (most central alive player).
					r.finish(r.leader())
					return
				}
			}
		}
	}
}

// step advances the world by exactly one tick.
func (r *Room) step() {
	r.mu.Lock()

	// Apply queued disconnects as eliminations.
	for id := range r.pendingLeave {
		if p := r.world.Player(id); p != nil {
			p.Alive = false
		}
		delete(r.pendingLeave, id)
		delete(r.players, id)
		delete(r.queues, id)
	}

	// Take at most one input per player this tick (deterministic, one command
	// per tick keeps every player on the same fixed step).
	inputs := make(map[string]sim.Input, len(r.queues))
	type dashIntent struct {
		playerID string
		viewTick uint64
	}
	var dashes []dashIntent
	for id, q := range r.queues {
		if len(q) == 0 {
			continue
		}
		in := q[0]
		r.queues[id] = q[1:]
		inputs[id] = sim.Input{PlayerID: id, Seq: in.seq, Action: in.act}
		// A dash "fires" only if requested and off cooldown; only then does lag
		// compensation matter.
		if in.act.Dash {
			if p := r.world.Player(id); p != nil && p.Alive && p.DashCD <= 0 {
				dashes = append(dashes, dashIntent{playerID: id, viewTick: in.viewTick})
			}
		}
	}
	r.mu.Unlock()

	r.world.Step(inputs)

	// Lag-compensated dash hits: resolve against the attacker's rewound view.
	for _, d := range dashes {
		view := r.history.At(d.viewTick)
		if view == nil {
			view = r.world // fall back to present if the view is too old
		}
		hits := sim.ResolveDashHits(view, d.playerID, r.cfg)
		r.world.ApplyDashHits(hits)
	}

	// Record post-step state for future lag-comp rewinds.
	r.history.Push(r.world)

	// Odds.
	probs := r.model.WinProb(r.world)
	r.recorder.Record(probs)

	r.broadcastSnapshot(probs)
}

// leader returns the most central alive player, used to break a time-limit tie.
func (r *Room) leader() string {
	best := ""
	bestDist := 1e18
	for _, p := range r.world.Players() {
		if !p.Alive {
			continue
		}
		if d := p.Pos.Len(); d < bestDist {
			bestDist = d
			best = p.ID
		}
	}
	return best
}

func (r *Room) broadcastSnapshot(probs map[string]float64) {
	players := r.world.Players()
	states := make([]proto.PlayerState, 0, len(players))
	oddsList := make([]proto.OddsEntry, 0, len(players))
	for _, p := range players {
		states = append(states, proto.PlayerState{
			ID:               p.ID,
			Name:             p.Name,
			Pos:              p.Pos,
			Vel:              p.Vel,
			Health:           p.Health,
			Alive:            p.Alive,
			DashCD:           p.DashCD,
			LastProcessedSeq: p.LastProcessedSeq,
		})
		oddsList = append(oddsList, proto.OddsEntry{ID: p.ID, Prob: probs[p.ID]})
	}
	msg := proto.SnapshotMsg{
		Type:         "snapshot",
		RoomID:       r.ID,
		Tick:         r.world.Tick,
		ServerTimeMs: time.Now().UnixMilli(),
		Players:      states,
		Odds:         oddsList,
	}
	r.broadcast(msg)
}

// broadcast sends a message to all players and spectators without holding the
// lock during delivery.
func (r *Room) broadcast(v any) {
	r.mu.Lock()
	clients := make([]proto.Client, 0, len(r.players)+len(r.spectators))
	for _, c := range r.players {
		clients = append(clients, c)
	}
	for _, c := range r.spectators {
		clients = append(clients, c)
	}
	r.mu.Unlock()
	for _, c := range clients {
		c.Send(v)
	}
}

func (r *Room) finish(winner string) {
	r.mu.Lock()
	if r.ended {
		r.mu.Unlock()
		return
	}
	r.ended = true
	r.winner = winner
	r.mu.Unlock()

	r.broadcast(proto.StatusMsg{Type: "status", State: "match_end", RoomID: r.ID, WinnerID: winner})
	r.persist(StatusEnded, winner)

	if r.onEnd != nil {
		r.onEnd(r.ID, winner, r.recorder.Finalize(winner))
	}
	if r.logger != nil {
		r.logger.Printf("room %s ended after %d ticks, winner=%q", r.ID, r.world.Tick, winner)
	}
}

func (r *Room) persist(status RoomStatus, winner string) {
	if r.store == nil {
		return
	}
	ids := make([]string, 0, len(r.world.Players()))
	for _, p := range r.world.Players() {
		ids = append(ids, p.ID)
	}
	st := RoomState{ID: r.ID, Players: ids, Status: status, Tick: r.world.Tick, WinnerID: winner}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := r.store.SetRoom(ctx, st); err != nil && r.logger != nil {
		r.logger.Printf("room %s persist: %v", r.ID, err)
	}
}
