package odds

import (
	"math"
	"math/rand"
	"testing"

	"arenacast/server/sim"
)

// TestDecisiveLeadHighProb asserts that a clearly winning position yields a high
// win probability, per the design's odds test.
func TestDecisiveLeadHighProb(t *testing.T) {
	cfg := sim.DefaultConfig()
	w := sim.NewWorld(cfg)
	// A: dead center, full health. B: at the ring edge, nearly dead.
	w.AddPlayer("A", "", sim.Vec2{X: 0, Y: 0})
	b := w.AddPlayer("B", "", sim.Vec2{X: cfg.ArenaRadius * 0.95, Y: 0})
	b.Health = cfg.MaxHealth * 0.15

	probs := DefaultModel().WinProb(w)
	if probs["A"] < 0.8 {
		t.Fatalf("decisive leader should have high win prob, got %.3f", probs["A"])
	}
	if probs["A"]+probs["B"] < 0.999 || probs["A"]+probs["B"] > 1.001 {
		t.Fatalf("probabilities should sum to 1, got %.4f", probs["A"]+probs["B"])
	}
}

// TestEliminatedHasZeroProb checks a dead player gets probability 0 and a lone
// survivor gets 1.
func TestEliminatedHasZeroProb(t *testing.T) {
	cfg := sim.DefaultConfig()
	w := sim.NewWorld(cfg)
	w.AddPlayer("A", "", sim.Vec2{})
	b := w.AddPlayer("B", "", sim.Vec2{X: 10})
	b.Alive = false

	probs := DefaultModel().WinProb(w)
	if probs["B"] != 0 {
		t.Fatalf("eliminated player should have prob 0, got %.3f", probs["B"])
	}
	if math.Abs(probs["A"]-1) > 1e-9 {
		t.Fatalf("sole survivor should have prob 1, got %.3f", probs["A"])
	}
}

// TestOddsCalibration runs many simulated matches and asserts the model is
// well-calibrated (Brier score below the uniform baseline and a threshold).
func TestOddsCalibration(t *testing.T) {
	model := DefaultModel()
	const (
		matches  = 400
		nPlayers = 4
	)

	var all []Sample
	for m := 0; m < matches; m++ {
		samples := simulateMatch(int64(m)+1, nPlayers, model)
		all = append(all, samples...)
	}

	if len(all) == 0 {
		t.Fatal("no samples recorded")
	}

	brier := Brier(all)
	logloss := LogLoss(all)

	// Per-sample uniform baseline for N-player matches (always predict 1/N) is
	// (N-1)/N^2; for N=4 that is 0.1875. The model must beat it and clear an
	// absolute calibration threshold.
	const uniformBaseline = float64(nPlayers-1) / float64(nPlayers*nPlayers)
	if brier >= uniformBaseline {
		t.Fatalf("model no better than uniform baseline: brier=%.4f >= %.4f", brier, uniformBaseline)
	}
	if brier > 0.17 {
		t.Fatalf("Brier score above threshold: %.4f", brier)
	}
	t.Logf("calibration over %d matches: samples=%d brier=%.4f logloss=%.4f",
		matches, len(all), brier, logloss)
}

// simulateMatch plays a full match with a simple aggressive policy, recording the
// model's per-tick predictions, and returns them labeled with the winner.
func simulateMatch(seed int64, nPlayers int, model Model) []Sample {
	cfg := sim.DefaultConfig()
	rng := rand.New(rand.NewSource(seed))
	w := sim.NewWorld(cfg)
	spawns := sim.RingSpawns(nPlayers, cfg.SpawnRadius)
	ids := make([]string, nPlayers)
	for i := 0; i < nPlayers; i++ {
		ids[i] = string(rune('A' + i))
		w.AddPlayer(ids[i], "", spawns[i])
	}

	rec := NewRecorder()
	const maxTicks = 3600
	var seq uint64
	winner := ""
	for tick := 0; tick < maxTicks; tick++ {
		inputs := make(map[string]sim.Input, nPlayers)
		seq++
		for _, id := range ids {
			p := w.Player(id)
			if p == nil || !p.Alive {
				continue
			}
			inputs[id] = sim.Input{PlayerID: id, Seq: seq, Action: policy(w, id, rng)}
		}
		w.Step(inputs)
		rec.Record(model.WinProb(w))

		if win, done := w.Winner(); done {
			winner = win
			break
		}
	}
	if winner == "" {
		winner = leader(w)
	}
	return rec.Finalize(winner)
}

// policy: retreat to center when near the edge, otherwise chase and dash the
// nearest opponent.
func policy(w *sim.World, id string, rng *rand.Rand) sim.Action {
	cfg := w.Cfg
	me := w.Player(id)
	if me.Pos.Len() > cfg.ArenaRadius*0.55 {
		dir := me.Pos.Scale(-1).Norm()
		return sim.Action{Move: jitter(dir, rng, 0.15)}
	}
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
		return sim.Action{Move: jitter(sim.Vec2{X: 1}, rng, 1)}
	}
	dir := target.Pos.Sub(me.Pos).Norm()
	dash := best < cfg.PlayerRadius*4 && me.DashCD <= 0 && rng.Float64() < 0.3
	return sim.Action{Move: jitter(dir, rng, 0.2), Dash: dash}
}

func jitter(v sim.Vec2, rng *rand.Rand, amt float64) sim.Vec2 {
	return sim.Vec2{
		X: v.X + (rng.Float64()*2-1)*amt,
		Y: v.Y + (rng.Float64()*2-1)*amt,
	}.ClampLen(1)
}

func leader(w *sim.World) string {
	best := ""
	bestDist := math.MaxFloat64
	for _, p := range w.Players() {
		if p.Alive && p.Pos.Len() < bestDist {
			bestDist = p.Pos.Len()
			best = p.ID
		}
	}
	return best
}
