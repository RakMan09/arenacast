// Command bots runs headless ArenaCast players for load testing and to
// demonstrate server-authoritative anti-cheat. Normal bots play a simple but
// legal strategy (survive near the center, push opponents out). Cheating bots
// send illegal inputs (oversized move vectors, dash spam, message floods) which
// the server clamps or rejects, proving a client cannot fabricate state.
//
// The per-bot logic lives in bots/agent so the server can reuse it for its
// built-in DEMO_BOTS mode.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"arenacast/bots/agent"
)

func main() {
	var (
		addr     = flag.String("addr", "ws://localhost:8080", "server WebSocket base URL")
		players  = flag.Int("players", 4, "number of bots to run")
		cheaters = flag.Int("cheaters", 0, "how many of the bots should cheat")
		name     = flag.String("name", "bot", "bot name prefix")
		latency  = flag.Duration("latency", 0, "simulated one-way latency added to sends")
		jitter   = flag.Duration("jitter", 0, "random additional latency up to this")
		loss     = flag.Float64("loss", 0, "simulated packet loss fraction (0..1)")
		duration = flag.Duration("duration", 0, "run for this long then exit (0 = until Ctrl-C)")
		spam     = flag.Int("spam", 20, "messages per tick sent by a cheating bot")
	)
	flag.Parse()

	logger := log.New(os.Stdout, "bots ", log.LstdFlags|log.Lmsgprefix)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}

	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				logger.Printf("connected=%d inMatch=%d wins=%d",
					agent.Connected(), agent.InMatch(), agent.Wins())
			}
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < *players; i++ {
		cheat := i < *cheaters
		n := fmt.Sprintf("%s-%d", *name, i)
		if cheat {
			n = "cheater-" + n
		}
		ag := agent.New(agent.Options{
			Addr:    *addr,
			Name:    n,
			Cheat:   cheat,
			Latency: *latency,
			Jitter:  *jitter,
			Loss:    *loss,
			Spam:    *spam,
			Seed:    int64(i*7919 + 1),
		})
		wg.Add(1)
		go func() {
			defer wg.Done()
			ag.Run(ctx)
		}()
		time.Sleep(time.Millisecond * 3) // stagger connects
	}
	wg.Wait()
	logger.Printf("done. matches won by bots: %d", agent.Wins())
}
