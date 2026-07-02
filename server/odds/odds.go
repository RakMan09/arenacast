// Package odds implements the live win-probability engine. Each tick it turns
// the authoritative match state into per-player win probabilities using a
// logistic/softmax model over hand-picked advantage features. The model is
// intentionally simple and interpretable; quality is judged by calibration
// (Brier score / log-loss), not raw accuracy.
package odds

import (
	"math"

	"arenacast/server/sim"
)

// Features are the per-player advantage signals fed to the model.
type Features struct {
	Centrality    float64 `json:"centrality"`    // 1 at ring center, 0 at the edge
	HealthFrac    float64 `json:"healthFrac"`    // remaining health as a fraction
	InwardControl float64 `json:"inwardControl"` // >0 moving toward center, <0 toward edge
	Alive         bool    `json:"alive"`
}

// Model weights each feature and applies a softmax temperature across players.
type Model struct {
	WCentral float64 `json:"wCentral"`
	WHealth  float64 `json:"wHealth"`
	WControl float64 `json:"wControl"`
	Temp     float64 `json:"temp"` // softmax temperature (higher = sharper)
}

// DefaultModel is a hand-tuned heuristic. Being central and healthy and moving
// inward all raise a player's win probability.
func DefaultModel() Model {
	return Model{
		WCentral: 2.5,
		WHealth:  1.5,
		WControl: 0.8,
		Temp:     2.0,
	}
}

// Extract computes features for every player in the world.
func Extract(w *sim.World) map[string]Features {
	cfg := w.Cfg
	out := make(map[string]Features, len(w.Players()))
	for _, p := range w.Players() {
		distFrac := p.Pos.Len() / cfg.ArenaRadius
		if distFrac > 1 {
			distFrac = 1
		}
		// Radial outward unit vector; inward control is the negative radial
		// velocity component (positive when heading back toward the center).
		var inward float64
		if r := p.Pos.Len(); r > 1e-6 {
			radial := p.Pos.Scale(1 / r)
			inward = -p.Vel.Dot(radial) / cfg.MaxSpeed
		}
		if inward > 1 {
			inward = 1
		} else if inward < -1 {
			inward = -1
		}
		out[p.ID] = Features{
			Centrality:    1 - distFrac,
			HealthFrac:    p.Health / cfg.MaxHealth,
			InwardControl: inward,
			Alive:         p.Alive,
		}
	}
	return out
}

// Score returns the linear logit for a single player's features.
func (m Model) Score(f Features) float64 {
	return m.WCentral*f.Centrality + m.WHealth*f.HealthFrac + m.WControl*f.InwardControl
}

// WinProb returns per-player win probabilities that sum to 1 across living
// players. Eliminated players get probability 0. If exactly one player is alive
// they get probability 1; if none are alive the map is empty.
func (m Model) WinProb(w *sim.World) map[string]float64 {
	feats := Extract(w)
	return m.WinProbFromFeatures(feats)
}

// WinProbFromFeatures computes win probabilities from precomputed features. This
// is exposed so recorded matches can be replayed for calibration without a live
// world.
func (m Model) WinProbFromFeatures(feats map[string]Features) map[string]float64 {
	temp := m.Temp
	if temp <= 0 {
		temp = 1
	}

	// Softmax over alive players only, using a max-subtraction for stability.
	maxScore := math.Inf(-1)
	alive := 0
	for _, f := range feats {
		if !f.Alive {
			continue
		}
		alive++
		if s := m.Score(f) * temp; s > maxScore {
			maxScore = s
		}
	}

	probs := make(map[string]float64, len(feats))
	if alive == 0 {
		for id := range feats {
			probs[id] = 0
		}
		return probs
	}

	var sum float64
	exp := make(map[string]float64, len(feats))
	for id, f := range feats {
		if !f.Alive {
			probs[id] = 0
			continue
		}
		e := math.Exp(m.Score(f)*temp - maxScore)
		exp[id] = e
		sum += e
	}
	for id, e := range exp {
		probs[id] = e / sum
	}
	return probs
}
