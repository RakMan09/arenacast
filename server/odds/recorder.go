package odds

import "math"

// Sample is a single (predicted probability, realized outcome) pair used for
// calibration scoring.
type Sample struct {
	Prob float64 `json:"prob"`
	Won  bool    `json:"won"`
}

type pending struct {
	playerID string
	prob     float64
}

// Recorder accumulates per-tick predictions for one match so that, once the
// winner is known, they can be turned into labeled Samples for calibration.
type Recorder struct {
	rows []pending
}

// NewRecorder creates an empty recorder.
func NewRecorder() *Recorder { return &Recorder{} }

// Record stores one prediction per player for the current tick.
func (r *Recorder) Record(probs map[string]float64) {
	for id, p := range probs {
		r.rows = append(r.rows, pending{playerID: id, prob: p})
	}
}

// Finalize labels every recorded prediction with the actual match winner and
// returns the resulting samples.
func (r *Recorder) Finalize(winner string) []Sample {
	out := make([]Sample, 0, len(r.rows))
	for _, row := range r.rows {
		out = append(out, Sample{Prob: row.prob, Won: row.playerID == winner})
	}
	return out
}

// Len returns the number of recorded predictions so far.
func (r *Recorder) Len() int { return len(r.rows) }

// Brier returns the Brier score (mean squared error between predicted
// probability and the 0/1 outcome). Lower is better; 0 is perfect.
func Brier(samples []Sample) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		y := 0.0
		if s.Won {
			y = 1.0
		}
		d := s.Prob - y
		sum += d * d
	}
	return sum / float64(len(samples))
}

// LogLoss returns the mean negative log-likelihood (cross-entropy). Probabilities
// are clamped away from 0/1 to keep the value finite. Lower is better.
func LogLoss(samples []Sample) float64 {
	if len(samples) == 0 {
		return 0
	}
	const eps = 1e-9
	var sum float64
	for _, s := range samples {
		p := s.Prob
		if p < eps {
			p = eps
		} else if p > 1-eps {
			p = 1 - eps
		}
		if s.Won {
			sum += -math.Log(p)
		} else {
			sum += -math.Log(1 - p)
		}
	}
	return sum / float64(len(samples))
}
