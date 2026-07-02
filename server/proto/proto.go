// Package proto defines the ArenaCast wire protocol (JSON messages exchanged
// over WebSocket) and the Client interface that rooms use to talk to
// connections. It depends only on the sim package so that both the network layer
// and the match layer can import it without creating an import cycle.
package proto

import "arenacast/server/sim"

// Client is any endpoint a room can push messages to: a playing connection or a
// spectator. Implementations must make Send non-blocking (drop or buffer) so a
// slow client cannot stall the room's tick loop.
type Client interface {
	ID() string
	Name() string
	Send(v any)
}

// ---- Client -> Server ----

// Envelope is used to peek at a message's type before full decoding.
type Envelope struct {
	Type string `json:"type"`
}

// InputMsg is a client input command for a single tick.
type InputMsg struct {
	Type     string   `json:"type"` // "input"
	Seq      uint64   `json:"seq"`
	Tick     uint64   `json:"tick"`
	ViewTick uint64   `json:"viewTick"` // tick the client is rendering (lag comp)
	Move     sim.Vec2 `json:"move"`
	Dash     bool     `json:"dash"`
}

// JoinMsg lets a client set a display name and request matchmaking.
type JoinMsg struct {
	Type string `json:"type"` // "join"
	Name string `json:"name"`
}

// ---- Server -> Client ----

// WelcomeMsg is sent once on connect with the assigned id and the shared config
// the client needs to run identical prediction physics.
type WelcomeMsg struct {
	Type     string     `json:"type"` // "welcome"
	PlayerID string     `json:"playerId"`
	Config   sim.Config `json:"config"`
}

// PlayerState is one player's authoritative state within a snapshot.
type PlayerState struct {
	ID               string   `json:"id"`
	Name             string   `json:"name,omitempty"`
	Pos              sim.Vec2 `json:"pos"`
	Vel              sim.Vec2 `json:"vel"`
	Health           float64  `json:"health"`
	Alive            bool     `json:"alive"`
	DashCD           float64  `json:"dashCd"`
	LastProcessedSeq uint64   `json:"lastProcessedSeq"`
}

// OddsEntry is a single player's live win probability.
type OddsEntry struct {
	ID   string  `json:"id"`
	Prob float64 `json:"prob"`
}

// SnapshotMsg is the authoritative state broadcast each tick.
type SnapshotMsg struct {
	Type         string        `json:"type"` // "snapshot"
	RoomID       string        `json:"roomId"`
	Tick         uint64        `json:"tick"`
	ServerTimeMs int64         `json:"serverTimeMs"`
	Players      []PlayerState `json:"players"`
	Odds         []OddsEntry   `json:"odds"`
}

// StatusMsg communicates matchmaking / lifecycle state to a client.
type StatusMsg struct {
	Type     string `json:"type"`  // "status"
	State    string `json:"state"` // "queued" | "match_start" | "match_end"
	RoomID   string `json:"roomId,omitempty"`
	WinnerID string `json:"winnerId,omitempty"`
	Players  int    `json:"players,omitempty"`
	Message  string `json:"message,omitempty"`
}
