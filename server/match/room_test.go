package match

import (
	"context"
	"sync"
	"testing"
	"time"

	"arenacast/server/odds"
	"arenacast/server/proto"
	"arenacast/server/sim"
)

// fakeClient is a proto.Client that records what a room sends it.
type fakeClient struct {
	id, name string

	mu         sync.Mutex
	snapshots  int
	lastStatus string
	winner     string
}

func (f *fakeClient) ID() string   { return f.id }
func (f *fakeClient) Name() string { return f.name }
func (f *fakeClient) Send(v any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch m := v.(type) {
	case proto.SnapshotMsg:
		f.snapshots++
	case proto.StatusMsg:
		f.lastStatus = m.State
		if m.State == "match_end" {
			f.winner = m.WinnerID
		}
	}
}

func (f *fakeClient) snapCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshots
}

func TestRoomEliminationAndWinner(t *testing.T) {
	cfg := sim.DefaultConfig()
	a := &fakeClient{id: "A", name: "A"}
	b := &fakeClient{id: "B", name: "B"}
	r := NewRoom("r1", []proto.Client{a, b}, cfg, odds.DefaultModel(), NewMemoryStore(), nil, nil)

	// Shove B toward and past the ring edge.
	pb := r.world.Player("B")
	pb.Pos = sim.Vec2{X: cfg.ArenaRadius - 2, Y: 0}
	pb.Vel = sim.Vec2{X: 600, Y: 0}

	var win string
	var done bool
	for i := 0; i < 120; i++ {
		r.step()
		if win, done = r.world.Winner(); done {
			break
		}
	}
	if !done {
		t.Fatalf("match did not resolve")
	}
	if win != "A" {
		t.Fatalf("expected A to win, got %q", win)
	}
	if a.snapCount() == 0 || b.snapCount() == 0 {
		t.Fatalf("clients should have received snapshots (a=%d b=%d)", a.snapCount(), b.snapCount())
	}
}

func TestRoomSubmitInputProcessed(t *testing.T) {
	cfg := sim.DefaultConfig()
	a := &fakeClient{id: "A", name: "A"}
	b := &fakeClient{id: "B", name: "B"}
	r := NewRoom("r1", []proto.Client{a, b}, cfg, odds.DefaultModel(), NewMemoryStore(), nil, nil)

	start := r.world.Player("A").Pos
	r.SubmitInput("A", 7, 0, sim.Action{Move: sim.Vec2{X: 1, Y: 0}})
	r.step()

	pa := r.world.Player("A")
	if pa.LastProcessedSeq != 7 {
		t.Fatalf("expected LastProcessedSeq 7, got %d", pa.LastProcessedSeq)
	}
	if pa.Pos == start {
		t.Fatalf("player should have moved after processing input")
	}
}

func TestMatchmakerFormsRoom(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := DefaultConfig()
	cfg.MinPlayers = 2
	cfg.MaxPlayers = 2
	cfg.QuickStart = 0
	mm := NewMatchmaker(ctx, NewMemoryStore(), cfg, nil)

	a := &fakeClient{id: "A", name: "A"}
	b := &fakeClient{id: "B", name: "B"}
	mm.Join(a)
	mm.Join(b)

	// A room should form immediately once the lobby is full.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if mm.RoomFor("A") != nil && mm.Stats().ActiveRooms == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("matchmaker did not form a room: active=%d", mm.Stats().ActiveRooms)
}
