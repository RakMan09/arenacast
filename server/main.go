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
	"strings"
	"syscall"
	"time"

	"arenacast/bots/agent"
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
		Addr: addr,
		Handler: srv.Handler(net.Static{
			Client:    env("CLIENT_DIR", env("STATIC_DIR", "")),
			Spectator: env("SPECTATOR_DIR", ""),
		}),
	}

	go func() {
		logger.Printf("listening on %s (tick=%.0fHz, room=%d-%d players)",
			addr, cfg.TickHz, mmCfg.MinPlayers, mmCfg.MaxPlayers)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("http server: %v", err)
		}
	}()

	// Optional built-in demo bots keep matches always-live for a hosted demo.
	if n := int(envFloat("DEMO_BOTS", 0)); n > 0 {
		startDemoBots(ctx, logger, addr, n, int(envFloat("DEMO_CHEATERS", 0)))
	}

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

// startDemoBots launches n in-process bots that connect to this server over
// WebSocket (the same path external clients use), so a hosted demo always shows
// live matches. Up to `cheaters` of them send illegal inputs to showcase
// anti-cheat.
func startDemoBots(ctx context.Context, logger *log.Logger, addr string, n, cheaters int) {
	// Derive a dial URL from the listen address (":8080" -> "127.0.0.1:8080").
	host := addr
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	wsBase := "ws://" + host
	logger.Printf("starting %d demo bots (%d cheaters) against %s", n, cheaters, wsBase)

	go func() {
		// Give the listener a moment to start accepting connections.
		time.Sleep(500 * time.Millisecond)
		for i := 0; i < n; i++ {
			name := "demo-" + strconv.Itoa(i)
			cheat := i < cheaters
			if cheat {
				name = "cheater-" + name
			}
			ag := agent.New(agent.Options{
				Addr:  wsBase,
				Name:  name,
				Cheat: cheat,
				Seed:  int64(i*7919 + 1),
			})
			go ag.Run(ctx)
			time.Sleep(15 * time.Millisecond)
		}
	}()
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
