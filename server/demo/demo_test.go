package demo

import "testing"

// TestDemoRunsMatches drives the bot-only demo for a simulated stretch of time
// and asserts it plays complete matches, produces valid odds, and accumulates
// calibration samples. This is what the in-browser (WASM) demo runs.
func TestDemoRunsMatches(t *testing.T) {
	e := New(Options{Players: 4, Human: false, Seed: 7, RestartDelay: 0.5})

	// ~30 simulated seconds at 60 fps.
	for i := 0; i < 1800; i++ {
		e.Step(1.0 / 60.0)
	}

	st := e.State()
	if st.MatchesPlayed == 0 {
		t.Fatalf("expected at least one completed match")
	}
	if len(st.Players) != 4 {
		t.Fatalf("expected 4 players, got %d", len(st.Players))
	}

	// Odds must be present and sum to ~1 across living players (or 0 between
	// matches when everyone is being respawned).
	var sum float64
	for _, o := range st.Odds {
		if o.Prob < 0 || o.Prob > 1.0001 {
			t.Fatalf("odds out of range: %+v", o)
		}
		sum += o.Prob
	}
	if !st.MatchOver && (sum < 0.99 || sum > 1.01) {
		t.Fatalf("live odds should sum to 1, got %.4f", sum)
	}

	if st.OddsSamples == 0 {
		t.Fatalf("expected recorded odds samples for calibration")
	}
	if st.Brier <= 0 || st.Brier > 0.25 {
		t.Fatalf("unexpected Brier score: %.4f", st.Brier)
	}
}

func TestDemoHumanControl(t *testing.T) {
	e := New(Options{Players: 3, Human: true, Seed: 1, RestartDelay: 0.5})
	if e.State().HumanID == "" {
		t.Fatalf("expected a human player id")
	}
	e.SetInput(1, 0, false)
	start := e.world.Player(e.humanID).Pos
	for i := 0; i < 30; i++ {
		e.Step(1.0 / 60.0)
	}
	if e.world.Player(e.humanID).Pos == start {
		t.Fatalf("human player should have moved after input")
	}
}
