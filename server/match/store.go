package match

import "context"

// RoomStatus describes the lifecycle stage of a room.
type RoomStatus string

const (
	StatusForming RoomStatus = "forming"
	StatusActive  RoomStatus = "active"
	StatusEnded   RoomStatus = "ended"
)

// RoomState is the persisted, shareable view of a room. With the Redis store this
// makes room state observable across processes; with the memory store it is just
// bookkeeping.
type RoomState struct {
	ID       string     `json:"id"`
	Players  []string   `json:"players"`
	Status   RoomStatus `json:"status"`
	Tick     uint64     `json:"tick"`
	WinnerID string     `json:"winnerId,omitempty"`
}

// Store backs the matchmaking queue and room registry. It has two
// implementations: an in-memory one (default, needs no dependencies) and a Redis
// one (multi-process capable). Both are safe for concurrent use.
type Store interface {
	// Enqueue adds a player id to the matchmaking queue.
	Enqueue(ctx context.Context, playerID string) error
	// Remove takes a specific player id out of the queue (e.g. on disconnect).
	Remove(ctx context.Context, playerID string) error
	// Dequeue pops up to n waiting player ids (FIFO), returning fewer if the
	// queue is shorter.
	Dequeue(ctx context.Context, n int) ([]string, error)
	// QueueLen reports the number of waiting players.
	QueueLen(ctx context.Context) (int, error)

	// SetRoom upserts a room's persisted state.
	SetRoom(ctx context.Context, st RoomState) error
	// GetRoom returns a room's state and whether it exists.
	GetRoom(ctx context.Context, id string) (RoomState, bool, error)
	// DeleteRoom removes a room's persisted state.
	DeleteRoom(ctx context.Context, id string) error

	// Close releases any underlying resources.
	Close() error
}
