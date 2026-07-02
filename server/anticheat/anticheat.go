// Package anticheat enforces the server's authority over client input. The
// security model is authority, not detection: because the server simulates
// everything, a client cannot move faster than allowed or teleport. We simply
// validate and sanitize inputs and rate-limit messages; impossible requests are
// clamped or dropped rather than trusted.
package anticheat

import (
	"math"
	"time"

	"arenacast/server/sim"
)

// Result is the outcome of validating a single input message.
type Result struct {
	OK        bool       // whether the input should be applied at all
	Rejected  bool       // true if dropped entirely (stale seq / non-finite)
	Sanitized bool       // true if the action was modified to be legal
	Reason    string     // human-readable reason when rejected or sanitized
	Action    sim.Action // the legal action to apply (valid when OK)
}

// ValidateInput checks a raw client action for a player whose last applied input
// sequence was lastSeq. It rejects stale/duplicate sequences and non-finite
// numbers, and clamps oversized move vectors. Dash cooldown is enforced by the
// simulation itself, so a spammed dash is harmless here (it is simply ignored on
// cooldown) but is still reported as sanitized for observability.
func ValidateInput(seq, lastSeq uint64, act sim.Action, cfg sim.Config) Result {
	// Replay / out-of-order protection.
	if seq <= lastSeq {
		return Result{Rejected: true, Reason: "stale or duplicate seq"}
	}

	// Reject non-finite values outright: a classic malformed/cheat payload.
	if !finite(act.Move.X) || !finite(act.Move.Y) {
		return Result{Rejected: true, Reason: "non-finite move vector"}
	}

	res := Result{OK: true, Action: act}

	// Clamp the move direction to unit length. A client trying to request extra
	// thrust (|move| > 1) gets clamped rather than trusted.
	if l := act.Move.Len(); l > 1.0001 {
		res.Action.Move = act.Move.ClampLen(1)
		res.Sanitized = true
		res.Reason = "move vector clamped to unit length"
	}

	return res
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// Limiter is a token-bucket rate limiter used to cap how many messages a single
// connection may send per second. This blunts message-spam cheats and abusive
// clients.
type Limiter struct {
	tokens   float64
	burst    float64
	rate     float64 // tokens added per second
	last     time.Time
	now      func() time.Time
	dropped  uint64
}

// NewLimiter creates a limiter that refills `rate` tokens per second with a
// maximum burst capacity of `burst` tokens.
func NewLimiter(rate, burst float64) *Limiter {
	return &Limiter{
		tokens: burst,
		burst:  burst,
		rate:   rate,
		now:    time.Now,
		last:   time.Now(),
	}
}

// Allow reports whether one more message may be processed now, consuming a token
// if so. Rejected calls increment the dropped counter.
func (l *Limiter) Allow() bool {
	now := l.now()
	elapsed := now.Sub(l.last).Seconds()
	if elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
	}
	if l.tokens >= 1 {
		l.tokens--
		return true
	}
	l.dropped++
	return false
}

// Dropped returns the number of messages rejected by the limiter.
func (l *Limiter) Dropped() uint64 { return l.dropped }
