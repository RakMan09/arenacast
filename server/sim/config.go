package sim

// Config holds all tunable simulation constants. It is shared with clients (via
// the welcome message) so that client-side prediction uses identical physics.
//
// Keeping every magic number here is what makes the simulation deterministic and
// makes client prediction match the server exactly.
type Config struct {
	TickHz float64 `json:"tickHz"` // simulation frequency (ticks per second)

	ArenaRadius  float64 `json:"arenaRadius"`  // ring radius; leaving it eliminates you
	PlayerRadius float64 `json:"playerRadius"` // collision radius of a player

	MaxSpeed  float64 `json:"maxSpeed"`  // cap on movement-driven speed
	MoveAccel float64 `json:"moveAccel"` // acceleration applied by a move input
	Friction  float64 `json:"friction"`  // linear velocity damping per second

	DashImpulse  float64 `json:"dashImpulse"`  // instantaneous speed added by a dash
	DashCooldown float64 `json:"dashCooldown"` // seconds between dashes

	// Dash-attack (used to demonstrate lag compensation): a fired dash also
	// shoves nearby opponents. Whether it connects is decided against the
	// attacker's rewound view.
	DashHitRange   float64 `json:"dashHitRange"`   // reach beyond the two radii
	DashHitImpulse float64 `json:"dashHitImpulse"` // shove applied to a struck opponent

	MaxHealth       float64 `json:"maxHealth"`       // starting health
	CollisionDamage float64 `json:"collisionDamage"` // damage per unit of collision impulse

	SpawnRadius float64 `json:"spawnRadius"` // players spawn within this radius of center
}

// Dt returns the fixed timestep length in seconds.
func (c Config) Dt() float64 { return 1.0 / c.TickHz }

// DefaultConfig returns the canonical ArenaCast tuning.
func DefaultConfig() Config {
	return Config{
		TickHz: 60,

		ArenaRadius:  500,
		PlayerRadius: 20,

		// Friction sets the terminal speed for held movement: MoveAccel/Friction
		// (900/3) == MaxSpeed. Dash and collision impulses can exceed it briefly.
		MaxSpeed:  300,
		MoveAccel: 900,
		Friction:  3.0,

		DashImpulse:  350,
		DashCooldown: 1.0,

		DashHitRange:   60,
		DashHitImpulse: 260,

		MaxHealth:       100,
		CollisionDamage: 0.15,

		SpawnRadius: 220,
	}
}
