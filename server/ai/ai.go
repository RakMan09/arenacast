// Package ai holds the bot decision logic used by the headless load bots and the
// in-browser (WASM) demo. Keeping it in one place means the demo shows the same
// behavior the load harness and calibration tests exercise.
package ai

import (
	"math"
	"math/rand"

	"arenacast/server/sim"
)

// Policy returns a legal action for the given player: retreat toward the ring
// center when near the edge, otherwise chase (and occasionally dash) the nearest
// opponent. It operates directly on the authoritative world, so it is used by the
// simulation-driven demo and the odds calibration test.
func Policy(w *sim.World, id string, rng *rand.Rand) sim.Action {
	cfg := w.Cfg
	me := w.Player(id)
	if me == nil || !me.Alive {
		return sim.Action{}
	}

	// Survival: steer back toward the center when drifting to the edge.
	if me.Pos.Len() > cfg.ArenaRadius*0.55 {
		dir := me.Pos.Scale(-1).Norm()
		return sim.Action{Move: Jitter(dir, rng, 0.15)}
	}

	// Aggression: head for the nearest living opponent.
	var target *sim.Player
	best := math.MaxFloat64
	for _, p := range w.Players() {
		if p.ID == id || !p.Alive {
			continue
		}
		if d := p.Pos.Dist(me.Pos); d < best {
			best = d
			target = p
		}
	}
	if target == nil {
		return sim.Action{Move: Jitter(sim.Vec2{X: 1}, rng, 1)}
	}
	dir := target.Pos.Sub(me.Pos).Norm()
	dash := best < cfg.PlayerRadius*4 && me.DashCD <= 0 && rng.Float64() < 0.3
	return sim.Action{Move: Jitter(dir, rng, 0.2), Dash: dash}
}

// Jitter adds a small random deviation to a direction and clamps to unit length.
func Jitter(v sim.Vec2, rng *rand.Rand, amt float64) sim.Vec2 {
	return sim.Vec2{
		X: v.X + (rng.Float64()*2-1)*amt,
		Y: v.Y + (rng.Float64()*2-1)*amt,
	}.ClampLen(1)
}
