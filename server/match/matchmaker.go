package match

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"arenacast/server/odds"
	"arenacast/server/proto"
	"arenacast/server/sim"
)

// Config tunes matchmaking behavior.
type Config struct {
	MinPlayers int           // minimum players to start after QuickStart elapses
	MaxPlayers int           // room capacity; a full lobby starts immediately
	QuickStart time.Duration // how long to wait for more players before starting with Min
	Sim        sim.Config
	Model      odds.Model
}

// DefaultConfig returns sensible matchmaking defaults.
func DefaultConfig() Config {
	return Config{
		MinPlayers: 2,
		MaxPlayers: 4,
		QuickStart: 3 * time.Second,
		Sim:        sim.DefaultConfig(),
		Model:      odds.DefaultModel(),
	}
}

// Matchmaker groups waiting connections into rooms and runs them concurrently.
type Matchmaker struct {
	cfg    Config
	store  Store
	logger *log.Logger

	mu           sync.Mutex
	waiting      map[string]proto.Client
	waitingSince map[string]time.Time
	rooms        map[string]*Room
	clientRoom   map[string]*Room

	ctx     context.Context
	roomSeq int64

	// Aggregated calibration data across finished matches.
	sampMu  sync.Mutex
	samples []odds.Sample

	matchesPlayed int64
}

// NewMatchmaker constructs a matchmaker and starts its background formation loop.
func NewMatchmaker(ctx context.Context, store Store, cfg Config, logger *log.Logger) *Matchmaker {
	m := &Matchmaker{
		cfg:          cfg,
		store:        store,
		logger:       logger,
		waiting:      make(map[string]proto.Client),
		waitingSince: make(map[string]time.Time),
		rooms:        make(map[string]*Room),
		clientRoom:   make(map[string]*Room),
		ctx:          ctx,
	}
	go m.loop()
	return m
}

// Join places a connection into the matchmaking queue.
func (m *Matchmaker) Join(c proto.Client) {
	m.mu.Lock()
	m.waiting[c.ID()] = c
	m.waitingSince[c.ID()] = time.Now()
	m.mu.Unlock()

	if err := m.store.Enqueue(m.ctx, c.ID()); err != nil && m.logger != nil {
		m.logger.Printf("enqueue %s: %v", c.ID(), err)
	}
	c.Send(proto.StatusMsg{Type: "status", State: "queued", Message: "waiting for opponents"})

	m.mu.Lock()
	m.tryForm()
	m.mu.Unlock()
}

// Leave removes a connection from the queue or its current room.
func (m *Matchmaker) Leave(id string) {
	m.mu.Lock()
	delete(m.waiting, id)
	delete(m.waitingSince, id)
	room := m.clientRoom[id]
	delete(m.clientRoom, id)
	m.mu.Unlock()

	_ = m.store.Remove(m.ctx, id)
	if room != nil {
		room.Remove(id)
	}
}

// Spectate attaches a spectator connection to a room. If roomID is empty it
// picks any active room.
func (m *Matchmaker) Spectate(c proto.Client, roomID string) bool {
	m.mu.Lock()
	var room *Room
	if roomID != "" {
		room = m.rooms[roomID]
	} else {
		for _, r := range m.rooms {
			room = r
			break
		}
	}
	if room != nil {
		m.clientRoom[c.ID()] = room
	}
	m.mu.Unlock()

	if room == nil {
		c.Send(proto.StatusMsg{Type: "status", State: "match_end", Message: "no active matches"})
		return false
	}
	room.AddSpectator(c)
	return true
}

// RoomFor returns the room a connection currently belongs to, if any.
func (m *Matchmaker) RoomFor(id string) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.clientRoom[id]
}

func (m *Matchmaker) loop() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.mu.Lock()
			m.tryForm()
			m.mu.Unlock()
		}
	}
}

// tryForm creates as many rooms as the queue currently allows. Caller must hold
// m.mu.
func (m *Matchmaker) tryForm() {
	for {
		n, err := m.store.QueueLen(m.ctx)
		if err != nil {
			if m.logger != nil {
				m.logger.Printf("queue len: %v", err)
			}
			return
		}
		if n < m.cfg.MinPlayers {
			return
		}
		ready := n >= m.cfg.MaxPlayers
		if !ready && n >= m.cfg.MinPlayers && m.oldestWait() >= m.cfg.QuickStart {
			ready = true
		}
		if !ready {
			return
		}

		take := m.cfg.MaxPlayers
		if take > n {
			take = n
		}
		ids, err := m.store.Dequeue(m.ctx, take)
		if err != nil {
			if m.logger != nil {
				m.logger.Printf("dequeue: %v", err)
			}
			return
		}
		clients := make([]proto.Client, 0, len(ids))
		for _, id := range ids {
			if c, ok := m.waiting[id]; ok {
				clients = append(clients, c)
				delete(m.waiting, id)
				delete(m.waitingSince, id)
			}
		}
		if len(clients) < m.cfg.MinPlayers {
			// Could not resolve enough local clients; put them back.
			for _, c := range clients {
				_ = m.store.Enqueue(m.ctx, c.ID())
				m.waiting[c.ID()] = c
				m.waitingSince[c.ID()] = time.Now()
			}
			return
		}
		m.startRoom(clients)
	}
}

// oldestWait returns how long the longest-waiting queued client has waited.
// Caller must hold m.mu.
func (m *Matchmaker) oldestWait() time.Duration {
	oldest := time.Duration(0)
	now := time.Now()
	for _, t := range m.waitingSince {
		if d := now.Sub(t); d > oldest {
			oldest = d
		}
	}
	return oldest
}

// startRoom creates and launches a room. Caller must hold m.mu.
func (m *Matchmaker) startRoom(clients []proto.Client) {
	id := fmt.Sprintf("room-%d", atomic.AddInt64(&m.roomSeq, 1))
	room := NewRoom(id, clients, m.cfg.Sim, m.cfg.Model, m.store, m.logger, m.onRoomEnd)
	m.rooms[id] = room
	for _, c := range clients {
		m.clientRoom[c.ID()] = room
	}
	if m.logger != nil {
		m.logger.Printf("starting %s with %d players", id, len(clients))
	}
	go room.Run(m.ctx)
}

func (m *Matchmaker) onRoomEnd(roomID, _ string, samples []odds.Sample) {
	m.mu.Lock()
	if room, ok := m.rooms[roomID]; ok {
		delete(m.rooms, roomID)
		for id, r := range m.clientRoom {
			if r == room {
				delete(m.clientRoom, id)
			}
		}
	}
	m.mu.Unlock()

	atomic.AddInt64(&m.matchesPlayed, 1)
	m.sampMu.Lock()
	m.samples = append(m.samples, samples...)
	m.sampMu.Unlock()

	_ = m.store.DeleteRoom(m.ctx, roomID)
}

// Stats is a snapshot of matchmaker state for monitoring endpoints.
type Stats struct {
	Waiting       int     `json:"waiting"`
	ActiveRooms   int     `json:"activeRooms"`
	MatchesPlayed int64   `json:"matchesPlayed"`
	OddsSamples   int     `json:"oddsSamples"`
	Brier         float64 `json:"brier"`
	LogLoss       float64 `json:"logLoss"`
}

// Stats returns current matchmaker/odds metrics.
func (m *Matchmaker) Stats() Stats {
	m.mu.Lock()
	waiting := len(m.waiting)
	rooms := len(m.rooms)
	m.mu.Unlock()

	m.sampMu.Lock()
	samples := m.samples
	m.sampMu.Unlock()

	return Stats{
		Waiting:       waiting,
		ActiveRooms:   rooms,
		MatchesPlayed: atomic.LoadInt64(&m.matchesPlayed),
		OddsSamples:   len(samples),
		Brier:         odds.Brier(samples),
		LogLoss:       odds.LogLoss(samples),
	}
}
