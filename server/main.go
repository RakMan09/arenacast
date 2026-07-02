// Command server runs the ArenaCast authoritative game server: matchmaking, the
// per-room fixed-timestep simulation, anti-cheat, and the live odds engine, all
// exposed over WebSocket.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"arenacast/server/match"
	"arenacast/server/net"
	"arenacast/server/odds"
	"arenacast/server/sim"
)

func main() {
	logger := log.New(os.Stdout, "arenacast ", log.LstdFlags|log.Lmsgprefix)

	cfg := sim.DefaultConfig()
	cfg.TickHz = envFloat("TICK_HZ", cfg.TickHz)

	mmCfg := match.DefaultConfig()
	mmCfg.Sim = cfg
	mmCfg.Model = odds.DefaultModel()
	mmCfg.MinPlayers = int(envFloat("MIN_PLAYERS", float64(mmCfg.MinPlayers)))
	mmCfg.MaxPlayers = int(envFloat("MAX_PLAYERS", float64(mmCfg.MaxPlayers)))
	mmCfg.QuickStart = time.Duration(envFloat("QUICK_START_MS", float64(mmCfg.QuickStart.Milliseconds()))) * time.Millisecond

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store := selectStore(ctx, logger)
	defer store.Close()

	mm := match.NewMatchmaker(ctx, store, mmCfg, logger)
	srv := net.NewServer(mm, cfg, logger)

	addr := env("ADDR", ":8080")
	httpSrv := &http.Server{
		Addr:    addr,
		Handler: srv.Handler(env("STATIC_DIR", "")),
	}

	go func() {
		logger.Printf("listening on %s (tick=%.0fHz, room=%d-%d players)",
			addr, cfg.TickHz, mmCfg.MinPlayers, mmCfg.MaxPlayers)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	logger.Printf("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

// selectStore uses Redis when REDIS_ADDR is set (and reachable), otherwise falls
// back to the in-memory store so the server runs with no external dependencies.
func selectStore(ctx context.Context, logger *log.Logger) match.Store {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		logger.Printf("using in-memory matchmaking store (set REDIS_ADDR to use Redis)")
		return match.NewMemoryStore()
	}
	rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rs, err := match.NewRedisStore(rctx, addr, os.Getenv("REDIS_PREFIX"))
	if err != nil {
		logger.Printf("redis unavailable (%v); falling back to in-memory store", err)
		return match.NewMemoryStore()
	}
	logger.Printf("using Redis matchmaking store at %s", addr)
	return rs
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}
