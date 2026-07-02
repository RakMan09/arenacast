package sim

import (
	"math"
	"math/rand"
	"testing"
)

// buildWorld creates a world with n players spawned on a ring.
func buildWorld(n int) *World {
	cfg := DefaultConfig()
	w := NewWorld(cfg)
	spawns := RingSpawns(n, cfg.SpawnRadius)
	for i := 0; i < n; i++ {
		w.AddPlayer(playerID(i), "", spawns[i])
	}
	return w
}

func playerID(i int) string { return string(rune('A' + i)) }

// TestDeterminism asserts that identical input sequences produce identical
// state, which is what makes the simulation reproducible and testable.
func TestDeterminism(t *testing.T) {
	seqs := makeInputSeq(3, 600, 12345)

	run := func() *World {
		w := buildWorld(3)
		for tick := 0; tick < 600; tick++ {
			w.Step(seqs[tick])
		}
		return w
	}

	a := run()
	b := run()

	for i := 0; i < 3; i++ {
		pa := a.Player(playerID(i))
		pb := b.Player(playerID(i))
		if pa.Pos != pb.Pos || pa.Vel != pb.Vel || pa.Health != pb.Health || pa.Alive != pb.Alive {
			t.Fatalf("player %s diverged: %+v vs %+v", playerID(i), pa, pb)
		}
	}
}

// makeInputSeq builds a deterministic sequence of per-tick inputs for n players.
func makeInputSeq(n, ticks int, seed int64) []map[string]Input {
	rng := rand.New(rand.NewSource(seed))
	out := make([]map[string]Input, ticks)
	seq := make([]uint64, n)
	for t := 0; t < ticks; t++ {
		m := make(map[string]Input, n)
		for i := 0; i < n; i++ {
			seq[i]++
			m[playerID(i)] = Input{
				PlayerID: playerID(i),
				Seq:      seq[i],
				Action: Action{
					Move: Vec2{X: rng.Float64()*2 - 1, Y: rng.Float64()*2 - 1},
					Dash: rng.Float64() < 0.02,
				},
			}
		}
		out[t] = m
	}
	return out
}

// TestRingElimination checks a player leaving the ring is eliminated.
func TestRingElimination(t *testing.T) {
	cfg := DefaultConfig()
	w := NewWorld(cfg)
	p := w.AddPlayer("A", "", Vec2{X: cfg.ArenaRadius - 5, Y: 0})
	p.Vel = Vec2{X: 500, Y: 0}
	for i := 0; i < 60 && p.Alive; i++ {
		w.Step(nil)
	}
	if p.Alive {
		t.Fatalf("player should have been eliminated after leaving the ring")
	}
}

// TestCollisionSeparates checks overlapping players are pushed apart and exchange
// momentum.
func TestCollisionSeparates(t *testing.T) {
	cfg := DefaultConfig()
	w := NewWorld(cfg)
	a := w.AddPlayer("A", "", Vec2{X: -5, Y: 0})
	b := w.AddPlayer("B", "", Vec2{X: 5, Y: 0})
	a.Vel = Vec2{X: 100, Y: 0}
	b.Vel = Vec2{X: -100, Y: 0}

	w.Step(nil)

	dist := a.Pos.Dist(b.Pos)
	if dist < cfg.PlayerRadius*2-1 {
		t.Fatalf("players still overlapping after collision: dist=%.2f", dist)
	}
	// After an elastic head-on collision the closing velocity should reverse.
	if a.Vel.X >= 0 || b.Vel.X <= 0 {
		t.Fatalf("velocities did not exchange: a=%.1f b=%.1f", a.Vel.X, b.Vel.X)
	}
}

// TestLagCompensation shows a dash resolved against the attacker's rewound view
// connects, while the same dash against the present (moved-on) state misses.
func TestLagCompensation(t *testing.T) {
	cfg := DefaultConfig()
	reach := cfg.PlayerRadius*2 + cfg.DashHitRange

	// View the attacker saw: target within reach.
	view := NewWorld(cfg)
	view.AddPlayer("A", "", Vec2{X: 0, Y: 0})
	view.AddPlayer("B", "", Vec2{X: reach - 10, Y: 0})

	// Present: the target has moved out of reach.
	present := NewWorld(cfg)
	present.AddPlayer("A", "", Vec2{X: 0, Y: 0})
	present.AddPlayer("B", "", Vec2{X: reach + 100, Y: 0})

	if hits := ResolveDashHits(view, "A", cfg); len(hits) != 1 || hits[0].TargetID != "B" {
		t.Fatalf("expected lag-compensated dash to hit B in rewound view, got %+v", hits)
	}
	if hits := ResolveDashHits(present, "A", cfg); len(hits) != 0 {
		t.Fatalf("expected no hit against present state, got %+v", hits)
	}
}

// TestHistoryRewind checks the snapshot history returns the correct past world.
func TestHistoryRewind(t *testing.T) {
	cfg := DefaultConfig()
	w := NewWorld(cfg)
	w.AddPlayer("A", "", Vec2{})
	h := NewHistory(10)

	for i := 0; i < 20; i++ {
		w.Player("A").Pos = Vec2{X: float64(i)}
		w.Step(nil) // increments tick
		h.Push(w)
	}
	// Tick 20 is newest; ticks 11..20 retained (cap 10).
	if got := h.At(15); got == nil {
		t.Fatalf("expected tick 15 in history")
	}
	if got := h.At(5); got != nil {
		t.Fatalf("tick 5 should have been evicted, got %+v", got)
	}
	if newest := h.Newest(); newest == nil || newest.Tick != 20 {
		t.Fatalf("expected newest tick 20, got %v", newest)
	}
}

func almostEqual(a, b, eps float64) bool { return math.Abs(a-b) <= eps }
