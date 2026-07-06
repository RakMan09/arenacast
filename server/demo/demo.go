// Package demo runs ArenaCast entirely in-process: it drives a match of bot
// players (optionally with one human-controlled player) using the real sim and
// odds packages, auto-restarts when a match ends, and exposes a JSON-friendly
// view for rendering. It is the engine behind the browser (WASM) demo, so the
// public demo runs the exact same simulation and odds code that the tests cover.
package demo

import (
	"math/rand"

	"arenacast/server/ai"
	"arenacast/server/odds"
	"arenacast/server/sim"
)

// Options configures a demo engine.
type Options struct {
	Players      int        // total players in a match (>= 2)
	Human        bool       // if true, player 0 is controlled via SetInput
	Seed         int64      // RNG seed for bot behavior
	RestartDelay float64    // seconds between a match ending and the next starting
	Cfg          sim.Config // simulation config
	Model        odds.Model // odds model
}

// Engine holds the running demo state.
type Engine struct {
	opts  Options
	rng   *rand.Rand
	model odds.Model
	cfg   sim.Config

	world   *sim.World
	ids     []string
	humanID string
	human   sim.Action

	seq       uint64
	acc       float64 // fixed-timestep accumulator
	matchOver bool
	winner    string
	restartIn float64

	rec           *odds.Recorder
	samples       []odds.Sample
	matchesPlayed int
	humanWins     int
}

// New creates and starts a demo engine.
func New(opts Options) *Engine {
	if opts.Players < 2 {
		opts.Players = 2
	}
	if opts.RestartDelay <= 0 {
		opts.RestartDelay = 2.5
	}
	if opts.Cfg.TickHz == 0 {
		opts.Cfg = sim.DefaultConfig()
	}
	if opts.Model == (odds.Model{}) {
		opts.Model = odds.DefaultModel()
	}
	e := &Engine{
		opts:  opts,
		rng:   rand.New(rand.NewSource(opts.Seed)),
		model: opts.Model,
		cfg:   opts.Cfg,
	}
	e.startMatch()
	return e
}

func (e *Engine) startMatch() {
	e.world = sim.NewWorld(e.cfg)
	e.ids = e.ids[:0]
	spawns := sim.RingSpawns(e.opts.Players, e.cfg.SpawnRadius)
	for i := 0; i < e.opts.Players; i++ {
		id := playerName(i)
		e.ids = append(e.ids, id)
		e.world.AddPlayer(id, id, spawns[i])
	}
	e.humanID = ""
	if e.opts.Human {
		e.humanID = e.ids[0]
	}
	e.human = sim.Action{}
	e.rec = odds.NewRecorder()
	e.seq = 0
	e.acc = 0
	e.matchOver = false
	e.winner = ""
	e.restartIn = 0
}

// SetInput sets the human player's current action (ignored if there is no human
// player). The move vector is clamped to unit length by the simulation.
func (e *Engine) SetInput(moveX, moveY float64, dash bool) {
	e.human = sim.Action{Move: sim.Vec2{X: moveX, Y: moveY}, Dash: dash}
}

// Step advances the engine by dt real seconds, running as many fixed simulation
// ticks as have accumulated. dt is clamped to avoid a spiral of death after the
// tab was backgrounded.
func (e *Engine) Step(dt float64) {
	if dt > 0.25 {
		dt = 0.25
	}
	if e.matchOver {
		e.restartIn -= dt
		if e.restartIn <= 0 {
			e.startMatch()
		}
		return
	}
	fixed := e.cfg.Dt()
	e.acc += dt
	for e.acc >= fixed && !e.matchOver {
		e.tick()
		e.acc -= fixed
	}
}

func (e *Engine) tick() {
	e.seq++
	inputs := make(map[string]sim.Input, len(e.ids))
	for _, id := range e.ids {
		p := e.world.Player(id)
		if p == nil || !p.Alive {
			continue
		}
		var act sim.Action
		if id == e.humanID {
			act = e.human
		} else {
			act = ai.Policy(e.world, id, e.rng)
		}
		inputs[id] = sim.Input{PlayerID: id, Seq: e.seq, Action: act}
	}
	e.world.Step(inputs)
	e.rec.Record(e.model.WinProb(e.world))

	if winner, done := e.world.Winner(); done {
		e.matchOver = true
		e.winner = winner
		e.matchesPlayed++
		if winner != "" && winner == e.humanID {
			e.humanWins++
		}
		e.samples = append(e.samples, e.rec.Finalize(winner)...)
		e.restartIn = e.opts.RestartDelay
	}
}

func playerName(i int) string {
	if i == 0 {
		return "P1"
	}
	return "bot-" + string(rune('A'+(i-1)))
}
