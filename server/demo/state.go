package demo

import (
	"arenacast/server/odds"
	"arenacast/server/sim"
)

// PlayerView is a player's state for rendering.
type PlayerView struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Human  bool     `json:"human"`
	Pos    sim.Vec2 `json:"pos"`
	Vel    sim.Vec2 `json:"vel"`
	Health float64  `json:"health"`
	Alive  bool     `json:"alive"`
	DashCD float64  `json:"dashCd"`
}

// OddsView is a player's live win probability.
type OddsView struct {
	ID   string  `json:"id"`
	Prob float64 `json:"prob"`
}

// State is a JSON-friendly snapshot of the demo for the renderer.
type State struct {
	Tick          uint64       `json:"tick"`
	Players       []PlayerView `json:"players"`
	Odds          []OddsView   `json:"odds"`
	MatchOver     bool         `json:"matchOver"`
	Winner        string       `json:"winner"`
	HumanID       string       `json:"humanId"`
	MatchesPlayed int          `json:"matchesPlayed"`
	HumanWins     int          `json:"humanWins"`
	OddsSamples   int          `json:"oddsSamples"`
	Brier         float64      `json:"brier"`
	LogLoss       float64      `json:"logLoss"`
}

// ConfigView is the static config the renderer needs, sent once.
type ConfigView struct {
	TickHz       float64 `json:"tickHz"`
	ArenaRadius  float64 `json:"arenaRadius"`
	PlayerRadius float64 `json:"playerRadius"`
	MaxHealth    float64 `json:"maxHealth"`
	DashCooldown float64 `json:"dashCooldown"`
}

// ConfigView returns the static rendering config.
func (e *Engine) ConfigView() ConfigView {
	return ConfigView{
		TickHz:       e.cfg.TickHz,
		ArenaRadius:  e.cfg.ArenaRadius,
		PlayerRadius: e.cfg.PlayerRadius,
		MaxHealth:    e.cfg.MaxHealth,
		DashCooldown: e.cfg.DashCooldown,
	}
}

// State returns the current renderable state, including running odds calibration.
func (e *Engine) State() State {
	probs := e.model.WinProb(e.world)
	players := e.world.Players()

	pv := make([]PlayerView, 0, len(players))
	ov := make([]OddsView, 0, len(players))
	for _, p := range players {
		pv = append(pv, PlayerView{
			ID:     p.ID,
			Name:   p.Name,
			Human:  p.ID == e.humanID,
			Pos:    p.Pos,
			Vel:    p.Vel,
			Health: p.Health,
			Alive:  p.Alive,
			DashCD: p.DashCD,
		})
		ov = append(ov, OddsView{ID: p.ID, Prob: probs[p.ID]})
	}

	return State{
		Tick:          e.world.Tick,
		Players:       pv,
		Odds:          ov,
		MatchOver:     e.matchOver,
		Winner:        e.winner,
		HumanID:       e.humanID,
		MatchesPlayed: e.matchesPlayed,
		HumanWins:     e.humanWins,
		OddsSamples:   len(e.samples),
		Brier:         odds.Brier(e.samples),
		LogLoss:       odds.LogLoss(e.samples),
	}
}
