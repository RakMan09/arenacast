package sim

import (
	"math"
	"sort"
)

// Action is the intent expressed by a single input message. Move is a direction
// vector; only its direction matters (magnitude is clamped to 1 by the server so
// clients cannot request super-speed).
type Action struct {
	Move Vec2 `json:"move"`
	Dash bool `json:"dash"`
}

// Input is a client input bound to a sequence number and the client's tick.
type Input struct {
	PlayerID string `json:"playerId"`
	Seq      uint64 `json:"seq"`
	Tick     uint64 `json:"tick"`
	Action   Action `json:"action"`
}

// Player is the authoritative state of one participant.
type Player struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Pos   Vec2   `json:"pos"`
	Vel   Vec2   `json:"vel"`
	Health float64 `json:"health"`
	Alive bool    `json:"alive"`

	// DashCD is the remaining dash cooldown in seconds.
	DashCD float64 `json:"dashCd"`

	// LastProcessedSeq is the highest input seq the server has applied for this
	// player. Clients use it to discard acknowledged inputs during reconciliation.
	LastProcessedSeq uint64 `json:"lastProcessedSeq"`
}

// World is the authoritative game state for a single match.
type World struct {
	Tick    uint64
	Cfg     Config
	players map[string]*Player
	order   []string // sorted player IDs for deterministic iteration
}

// NewWorld creates an empty world with the given config.
func NewWorld(cfg Config) *World {
	return &World{
		Cfg:     cfg,
		players: make(map[string]*Player),
	}
}

// AddPlayer inserts a player at the given spawn position and returns it.
func (w *World) AddPlayer(id, name string, pos Vec2) *Player {
	p := &Player{
		ID:     id,
		Name:   name,
		Pos:    pos,
		Health: w.Cfg.MaxHealth,
		Alive:  true,
	}
	w.players[id] = p
	w.reindex()
	return p
}

// RemovePlayer deletes a player from the world.
func (w *World) RemovePlayer(id string) {
	if _, ok := w.players[id]; ok {
		delete(w.players, id)
		w.reindex()
	}
}

func (w *World) reindex() {
	w.order = w.order[:0]
	for id := range w.players {
		w.order = append(w.order, id)
	}
	sort.Strings(w.order)
}

// Player returns the player with the given id, or nil.
func (w *World) Player(id string) *Player { return w.players[id] }

// Players returns players in deterministic (sorted-by-id) order.
func (w *World) Players() []*Player {
	out := make([]*Player, 0, len(w.order))
	for _, id := range w.order {
		out = append(out, w.players[id])
	}
	return out
}

// AliveCount returns the number of players still in the ring.
func (w *World) AliveCount() int {
	n := 0
	for _, id := range w.order {
		if w.players[id].Alive {
			n++
		}
	}
	return n
}

// StepPlayer advances a single player's kinematics by dt seconds given an
// action. This is the exact function the client mirrors for prediction, so it
// MUST stay free of any cross-player state. It does not handle collisions or ring
// elimination (those are resolved globally in Step).
func StepPlayer(p *Player, act Action, dt float64, cfg Config) {
	if !p.Alive {
		return
	}

	if p.DashCD > 0 {
		p.DashCD -= dt
		if p.DashCD < 0 {
			p.DashCD = 0
		}
	}

	// Movement acceleration. The move direction is clamped to unit length so a
	// client cannot fabricate extra thrust.
	dir := act.Move.ClampLen(1)
	if dir.LenSq() > 0 {
		p.Vel = p.Vel.Add(dir.Scale(cfg.MoveAccel * dt))
	}

	// Cap the movement-driven speed. Dash and collision impulses may push the
	// player above MaxSpeed; friction then bleeds it back down.
	if p.Vel.Len() > cfg.MaxSpeed && dir.LenSq() > 0 {
		p.Vel = p.Vel.ClampLen(math.Max(cfg.MaxSpeed, p.Vel.Len()))
	}

	// Dash: a one-shot impulse along the move direction (or current velocity if
	// no direction is given), gated by cooldown.
	if act.Dash && p.DashCD <= 0 {
		dashDir := dir
		if dashDir.LenSq() == 0 {
			dashDir = p.Vel.Norm()
		}
		if dashDir.LenSq() > 0 {
			p.Vel = p.Vel.Add(dashDir.Scale(cfg.DashImpulse))
			p.DashCD = cfg.DashCooldown
		}
	}

	// Friction (linear damping).
	damp := 1 - cfg.Friction*dt
	if damp < 0 {
		damp = 0
	}
	p.Vel = p.Vel.Scale(damp)

	// Integrate position.
	p.Pos = p.Pos.Add(p.Vel.Scale(dt))
}

// Step advances the whole world by one fixed tick. inputs maps player id to the
// action to apply this tick (players without an input coast). It applies
// movement, resolves collisions, and eliminates players who leave the ring or
// run out of health. Iteration order is deterministic.
func (w *World) Step(inputs map[string]Input) {
	dt := w.Cfg.Dt()

	for _, id := range w.order {
		p := w.players[id]
		var act Action
		if in, ok := inputs[id]; ok {
			act = in.Action
			if in.Seq > p.LastProcessedSeq {
				p.LastProcessedSeq = in.Seq
			}
		}
		StepPlayer(p, act, dt, w.Cfg)
	}

	w.resolveCollisions()
	w.resolveRing()

	w.Tick++
}

// resolveCollisions handles equal-mass elastic collisions between overlapping
// players and applies damage proportional to the impact.
func (w *World) resolveCollisions() {
	cfg := w.Cfg
	minDist := cfg.PlayerRadius * 2
	for i := 0; i < len(w.order); i++ {
		a := w.players[w.order[i]]
		if !a.Alive {
			continue
		}
		for j := i + 1; j < len(w.order); j++ {
			b := w.players[w.order[j]]
			if !b.Alive {
				continue
			}
			delta := b.Pos.Sub(a.Pos)
			dist := delta.Len()
			if dist == 0 {
				// Perfectly overlapping: nudge deterministically along x.
				delta = Vec2{X: 1e-6}
				dist = 1e-6
			}
			if dist >= minDist {
				continue
			}

			normal := delta.Scale(1 / dist)

			// Positional correction: push both apart so they no longer overlap.
			overlap := minDist - dist
			shift := normal.Scale(overlap / 2)
			a.Pos = a.Pos.Sub(shift)
			b.Pos = b.Pos.Add(shift)

			// Relative velocity along the normal.
			relVel := b.Vel.Sub(a.Vel)
			velAlongNormal := relVel.Dot(normal)
			if velAlongNormal > 0 {
				// Already separating.
				continue
			}

			// Equal mass, perfectly elastic: exchange the normal components.
			impulse := normal.Scale(velAlongNormal)
			a.Vel = a.Vel.Add(impulse)
			b.Vel = b.Vel.Sub(impulse)

			dmg := math.Abs(velAlongNormal) * cfg.CollisionDamage
			a.Health -= dmg
			b.Health -= dmg
		}
	}
}

// resolveRing eliminates players who have left the arena or lost all health.
func (w *World) resolveRing() {
	cfg := w.Cfg
	for _, id := range w.order {
		p := w.players[id]
		if !p.Alive {
			continue
		}
		if p.Health <= 0 {
			p.Health = 0
			p.Alive = false
			continue
		}
		// A player is out once their center passes the ring edge.
		if p.Pos.Len() > cfg.ArenaRadius {
			p.Alive = false
		}
	}
}

// Winner returns the id of the sole surviving player and true if the match has a
// decisive result. If more than one player remains, ok is false. If no players
// remain (double knockout), it returns "" and true.
func (w *World) Winner() (string, bool) {
	alive := make([]string, 0, 2)
	for _, id := range w.order {
		if w.players[id].Alive {
			alive = append(alive, id)
		}
	}
	switch len(alive) {
	case 1:
		return alive[0], true
	case 0:
		return "", true
	default:
		return "", false
	}
}

// Clone returns a deep copy of the world, used for snapshot history and
// lag-compensation rewinds.
func (w *World) Clone() *World {
	c := &World{
		Tick:    w.Tick,
		Cfg:     w.Cfg,
		players: make(map[string]*Player, len(w.players)),
		order:   append([]string(nil), w.order...),
	}
	for id, p := range w.players {
		cp := *p
		c.players[id] = &cp
	}
	return c
}
