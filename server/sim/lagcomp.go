package sim

// DashHit describes a lag-compensated dash-attack connecting with a target.
// Dir is the unit push direction (away from the attacker) and Impulse the
// magnitude of the velocity change to apply to the target.
type DashHit struct {
	TargetID string
	Dir      Vec2
	Impulse  float64
}

// ResolveDashHits decides which opponents an attacker's dash connects with,
// evaluated against the supplied world `view`. For lag compensation, `view`
// should be the world as the attacker saw it at their view tick (i.e. rewound by
// their latency), NOT the present server state. The caller then applies the
// returned impulses to the present players.
//
// A hit lands when the gap between the attacker's and target's collision circles
// is within cfg.DashHitRange.
func ResolveDashHits(view *World, attackerID string, cfg Config) []DashHit {
	attacker := view.Player(attackerID)
	if attacker == nil || !attacker.Alive {
		return nil
	}
	reach := cfg.PlayerRadius*2 + cfg.DashHitRange
	var hits []DashHit
	for _, id := range view.order {
		if id == attackerID {
			continue
		}
		t := view.players[id]
		if !t.Alive {
			continue
		}
		delta := t.Pos.Sub(attacker.Pos)
		if delta.Len() > reach {
			continue
		}
		hits = append(hits, DashHit{
			TargetID: id,
			Dir:      delta.Norm(),
			Impulse:  cfg.DashHitImpulse,
		})
	}
	return hits
}

// ApplyDashHits applies dash-hit impulses to the (present) world.
func (w *World) ApplyDashHits(hits []DashHit) {
	for _, h := range hits {
		t := w.players[h.TargetID]
		if t == nil || !t.Alive {
			continue
		}
		t.Vel = t.Vel.Add(h.Dir.Scale(h.Impulse))
		t.Health -= h.Impulse * w.Cfg.CollisionDamage
	}
}
