package match

import (
	"context"
	"sync"
)

// MemoryStore is the default in-process Store. It requires no external services,
// which keeps ArenaCast runnable (and testable) without Docker or Redis.
type MemoryStore struct {
	mu    sync.Mutex
	queue []string
	inQ   map[string]bool
	rooms map[string]RoomState
}

// NewMemoryStore creates an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		inQ:   make(map[string]bool),
		rooms: make(map[string]RoomState),
	}
}

func (s *MemoryStore) Enqueue(_ context.Context, playerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inQ[playerID] {
		return nil
	}
	s.inQ[playerID] = true
	s.queue = append(s.queue, playerID)
	return nil
}

func (s *MemoryStore) Remove(_ context.Context, playerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.inQ[playerID] {
		return nil
	}
	delete(s.inQ, playerID)
	for i, id := range s.queue {
		if id == playerID {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			break
		}
	}
	return nil
}

func (s *MemoryStore) Dequeue(_ context.Context, n int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n > len(s.queue) {
		n = len(s.queue)
	}
	out := make([]string, n)
	copy(out, s.queue[:n])
	s.queue = s.queue[n:]
	for _, id := range out {
		delete(s.inQ, id)
	}
	return out, nil
}

func (s *MemoryStore) QueueLen(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue), nil
}

func (s *MemoryStore) SetRoom(_ context.Context, st RoomState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rooms[st.ID] = st
	return nil
}

func (s *MemoryStore) GetRoom(_ context.Context, id string) (RoomState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.rooms[id]
	return st, ok, nil
}

func (s *MemoryStore) DeleteRoom(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rooms, id)
	return nil
}

func (s *MemoryStore) Close() error { return nil }
