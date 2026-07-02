package match

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// RedisStore backs matchmaking with Redis so that the queue and room registry can
// be shared across multiple server processes. It is selected when REDIS_ADDR is
// set; otherwise the server falls back to MemoryStore.
type RedisStore struct {
	rdb    *redis.Client
	prefix string
}

// NewRedisStore connects to Redis at addr (e.g. "localhost:6379") and verifies
// connectivity with a PING.
func NewRedisStore(ctx context.Context, addr, prefix string) (*RedisStore, error) {
	if prefix == "" {
		prefix = "arenacast"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &RedisStore{rdb: rdb, prefix: prefix}, nil
}

func (s *RedisStore) queueKey() string         { return s.prefix + ":queue" }
func (s *RedisStore) roomKey(id string) string { return s.prefix + ":room:" + id }

func (s *RedisStore) Enqueue(ctx context.Context, playerID string) error {
	// LREM first to keep the queue free of duplicates, then push to the tail.
	if err := s.rdb.LRem(ctx, s.queueKey(), 0, playerID).Err(); err != nil {
		return err
	}
	return s.rdb.RPush(ctx, s.queueKey(), playerID).Err()
}

func (s *RedisStore) Remove(ctx context.Context, playerID string) error {
	return s.rdb.LRem(ctx, s.queueKey(), 0, playerID).Err()
}

func (s *RedisStore) Dequeue(ctx context.Context, n int) ([]string, error) {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id, err := s.rdb.LPop(ctx, s.queueKey()).Result()
		if err == redis.Nil {
			break
		}
		if err != nil {
			return out, err
		}
		out = append(out, id)
	}
	return out, nil
}

func (s *RedisStore) QueueLen(ctx context.Context) (int, error) {
	n, err := s.rdb.LLen(ctx, s.queueKey()).Result()
	return int(n), err
}

func (s *RedisStore) SetRoom(ctx context.Context, st RoomState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, s.roomKey(st.ID), b, 0).Err()
}

func (s *RedisStore) GetRoom(ctx context.Context, id string) (RoomState, bool, error) {
	b, err := s.rdb.Get(ctx, s.roomKey(id)).Bytes()
	if err == redis.Nil {
		return RoomState{}, false, nil
	}
	if err != nil {
		return RoomState{}, false, err
	}
	var st RoomState
	if err := json.Unmarshal(b, &st); err != nil {
		return RoomState{}, false, err
	}
	return st, true, nil
}

func (s *RedisStore) DeleteRoom(ctx context.Context, id string) error {
	return s.rdb.Del(ctx, s.roomKey(id)).Err()
}

func (s *RedisStore) Close() error { return s.rdb.Close() }
