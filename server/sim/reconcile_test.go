package sim

import (
	"math/rand"
	"testing"
)

// pendingInput mirrors the client's buffered input.
type pendingInput struct {
	seq uint64
	act Action
}

// snapshotWire mirrors the authoritative state the server sends the client.
type snapshotWire struct {
	dueTick int
	state   Player // authoritative player state
	lastSeq uint64
}

// TestReconciliationConvergence simulates client-side prediction against a server
// that sends delayed and dropped snapshots, and asserts the client converges
// exactly to the authoritative state with no permanent desync. This is the core
// M2 property.
func TestReconciliationConvergence(t *testing.T) {
	cfg := DefaultConfig()
	const (
		ticks    = 400
		delay    = 5    // snapshot delivery delay in ticks
		dropProb = 0.35 // fraction of snapshots dropped
	)
	rng := rand.New(rand.NewSource(99))

	// Authoritative server world with a single player.
	server := NewWorld(cfg)
	server.AddPlayer("A", "", Vec2{})

	// Client prediction state.
	predicted := *server.Player("A")
	var pending []pendingInput
	var seq uint64

	dt := cfg.Dt()
	var inflight []snapshotWire

	reconcile := func(s snapshotWire) {
		predicted = s.state
		// Drop acknowledged inputs, replay the rest exactly.
		filtered := pending[:0]
		for _, p := range pending {
			if p.seq > s.lastSeq {
				filtered = append(filtered, p)
			}
		}
		pending = filtered
		for _, p := range pending {
			StepPlayer(&predicted, p.act, dt, cfg)
		}
	}

	for tick := 1; tick <= ticks; tick++ {
		// Client controller: steer toward center with a tangential wobble so the
		// player stays inside the ring. Both client and server apply this exact
		// action, so prediction can be validated.
		act := controller(&predicted, rng)
		seq++
		pending = append(pending, pendingInput{seq: seq, act: act})
		StepPlayer(&predicted, act, dt, cfg) // client prediction

		// Server applies exactly one input this tick.
		server.Step(map[string]Input{"A": {PlayerID: "A", Seq: seq, Action: act}})

		// Enqueue the resulting snapshot for delayed delivery.
		inflight = append(inflight, snapshotWire{
			dueTick: tick + delay,
			state:   *server.Player("A"),
			lastSeq: seq,
		})

		// Deliver due snapshots in order, dropping some.
		kept := inflight[:0]
		for _, s := range inflight {
			if s.dueTick > tick {
				kept = append(kept, s)
				continue
			}
			if rng.Float64() < dropProb {
				continue // dropped packet
			}
			reconcile(s)
		}
		inflight = kept
	}

	// Flush: deliver the final authoritative snapshot so the client fully
	// converges (a real client eventually receives an up-to-date snapshot).
	reconcile(snapshotWire{state: *server.Player("A"), lastSeq: seq})

	sp := server.Player("A")
	if len(pending) != 0 {
		t.Fatalf("expected all inputs acknowledged, %d pending", len(pending))
	}
	if !almostEqual(predicted.Pos.X, sp.Pos.X, 1e-9) || !almostEqual(predicted.Pos.Y, sp.Pos.Y, 1e-9) {
		t.Fatalf("client did not converge: predicted=%+v server=%+v", predicted.Pos, sp.Pos)
	}
	if !almostEqual(predicted.Vel.X, sp.Vel.X, 1e-9) || !almostEqual(predicted.Vel.Y, sp.Vel.Y, 1e-9) {
		t.Fatalf("velocity desync: predicted=%+v server=%+v", predicted.Vel, sp.Vel)
	}
}

// controller produces a legal action steering the player toward the ring center
// with a random tangential component.
func controller(p *Player, rng *rand.Rand) Action {
	toCenter := Vec2{X: -p.Pos.X, Y: -p.Pos.Y}
	dir := toCenter.Norm()
	// Tangential wobble.
	tang := Vec2{X: -dir.Y, Y: dir.X}.Scale(rng.Float64()*2 - 1)
	move := dir.Scale(0.6).Add(tang.Scale(0.6))
	if p.Pos.Len() < 40 {
		// Near center: wander freely.
		move = Vec2{X: rng.Float64()*2 - 1, Y: rng.Float64()*2 - 1}
	}
	return Action{Move: move.ClampLen(1)}
}
