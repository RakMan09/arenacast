package anticheat

import (
	"math"
	"testing"
	"time"

	"arenacast/server/sim"
)

func TestValidateClampsOversizedMove(t *testing.T) {
	cfg := sim.DefaultConfig()
	// A cheating client requesting 50x thrust.
	res := ValidateInput(1, 0, sim.Action{Move: sim.Vec2{X: 50, Y: 0}}, cfg)
	if !res.OK {
		t.Fatalf("legal-but-oversized input should be accepted after clamping")
	}
	if !res.Sanitized {
		t.Fatalf("expected input to be marked sanitized")
	}
	if l := res.Action.Move.Len(); math.Abs(l-1) > 1e-9 {
		t.Fatalf("move not clamped to unit length: len=%.4f", l)
	}
}

func TestValidateRejectsStaleSeq(t *testing.T) {
	cfg := sim.DefaultConfig()
	if res := ValidateInput(5, 5, sim.Action{}, cfg); !res.Rejected {
		t.Fatalf("duplicate seq should be rejected")
	}
	if res := ValidateInput(3, 5, sim.Action{}, cfg); !res.Rejected {
		t.Fatalf("stale seq should be rejected")
	}
	if res := ValidateInput(6, 5, sim.Action{Move: sim.Vec2{X: 0.5}}, cfg); !res.OK {
		t.Fatalf("fresh seq should be accepted")
	}
}

func TestValidateRejectsNonFinite(t *testing.T) {
	cfg := sim.DefaultConfig()
	nan := math.NaN()
	if res := ValidateInput(1, 0, sim.Action{Move: sim.Vec2{X: nan}}, cfg); !res.Rejected {
		t.Fatalf("NaN move should be rejected")
	}
	inf := math.Inf(1)
	if res := ValidateInput(1, 0, sim.Action{Move: sim.Vec2{Y: inf}}, cfg); !res.Rejected {
		t.Fatalf("Inf move should be rejected")
	}
}

func TestValidateAcceptsLegalPlay(t *testing.T) {
	cfg := sim.DefaultConfig()
	res := ValidateInput(1, 0, sim.Action{Move: sim.Vec2{X: 0.6, Y: -0.3}, Dash: true}, cfg)
	if !res.OK || res.Sanitized || res.Rejected {
		t.Fatalf("legal input should pass untouched: %+v", res)
	}
}

func TestLimiterCapsRate(t *testing.T) {
	// A limiter with a fake clock: 10 tokens/sec, burst 5.
	now := time.Unix(0, 0)
	l := &Limiter{tokens: 5, burst: 5, rate: 10, last: now, now: func() time.Time { return now }}

	allowed := 0
	for i := 0; i < 20; i++ {
		if l.Allow() {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("expected burst of 5 allowed with no time passing, got %d", allowed)
	}
	if l.Dropped() != 15 {
		t.Fatalf("expected 15 dropped, got %d", l.Dropped())
	}

	// Advance 1 second: 10 more tokens should refill (capped at burst=5... rate
	// adds 10 but burst caps to 5).
	now = now.Add(time.Second)
	allowed = 0
	for i := 0; i < 20; i++ {
		if l.Allow() {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("expected 5 allowed after refill (burst cap), got %d", allowed)
	}
}
