package net

import (
	"encoding/json"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"arenacast/server/anticheat"
	"arenacast/server/match"
	"arenacast/server/proto"
	"arenacast/server/sim"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 1024
	sendBuffer     = 64
)

// Conn is a single WebSocket connection. It implements proto.Client so rooms can
// push snapshots to it, and it validates incoming inputs before handing them to
// the matchmaker/room. Send is non-blocking: a slow client drops snapshots rather
// than stalling the tick loop.
type Conn struct {
	id      string
	name    string
	ws      *websocket.Conn
	send    chan any
	mm      *match.Matchmaker
	limiter *anticheat.Limiter
	cfg     sim.Config
	logger  *log.Logger

	spectator bool
	lastSeq   uint64

	done      chan struct{}
	closeOnce sync.Once

	sanitizeLogged bool
	rejected       uint64
	sanitized      uint64
	dropped        uint64
}

func newConn(id string, ws *websocket.Conn, mm *match.Matchmaker, cfg sim.Config, logger *log.Logger, spectator bool) *Conn {
	return &Conn{
		id:        id,
		name:      shortName(id),
		ws:        ws,
		send:      make(chan any, sendBuffer),
		done:      make(chan struct{}),
		mm:        mm,
		cfg:       cfg,
		logger:    logger,
		spectator: spectator,
		// Cap message rate to a small multiple of the tick rate to blunt floods.
		limiter: anticheat.NewLimiter(cfg.TickHz*2, cfg.TickHz*2),
	}
}

// ID implements proto.Client.
func (c *Conn) ID() string { return c.id }

// Name implements proto.Client.
func (c *Conn) Name() string { return c.name }

// Send implements proto.Client. It never blocks: if the outbound buffer is full
// (or the connection is closing) the message is dropped and counted. The send
// channel is intentionally never closed so concurrent room broadcasts cannot
// panic on a closed channel.
func (c *Conn) Send(v any) {
	select {
	case <-c.done:
		atomic.AddUint64(&c.dropped, 1)
	case c.send <- v:
	default:
		atomic.AddUint64(&c.dropped, 1)
	}
}

// readPump reads and dispatches client messages until the connection closes.
func (c *Conn) readPump() {
	defer c.close()

	c.ws.SetReadLimit(maxMessageSize)
	_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		if !c.limiter.Allow() {
			atomic.AddUint64(&c.rejected, 1)
			continue
		}
		c.handle(data)
	}
}

func (c *Conn) handle(data []byte) {
	var env proto.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return
	}
	switch env.Type {
	case "input":
		if c.spectator {
			return
		}
		var msg proto.InputMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			return
		}
		c.handleInput(msg)
	case "join":
		var msg proto.JoinMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			return
		}
		if msg.Name != "" {
			c.name = clampName(msg.Name)
		}
	}
}

func (c *Conn) handleInput(msg proto.InputMsg) {
	act := sim.Action{Move: msg.Move, Dash: msg.Dash}
	res := anticheat.ValidateInput(msg.Seq, c.lastSeq, act, c.cfg)
	if res.Rejected {
		atomic.AddUint64(&c.rejected, 1)
		return
	}
	c.lastSeq = msg.Seq
	if res.Sanitized {
		atomic.AddUint64(&c.sanitized, 1)
		// Log only the first offense per connection to avoid flooding logs.
		if !c.sanitizeLogged && c.logger != nil {
			c.sanitizeLogged = true
			c.logger.Printf("conn %s sanitized input: %s (further such events suppressed)", c.id, res.Reason)
		}
	}
	if room := c.mm.RoomFor(c.id); room != nil {
		room.SubmitInput(c.id, msg.Seq, msg.ViewTick, res.Action)
	}
}

// writePump flushes queued messages and sends periodic pings.
func (c *Conn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.close()
	}()

	for {
		select {
		case <-c.done:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			_ = c.ws.WriteMessage(websocket.CloseMessage, []byte{})
			return
		case msg := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteJSON(msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Conn) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.mm.Leave(c.id)
		_ = c.ws.Close()
		if c.logger != nil && (atomic.LoadUint64(&c.rejected) > 0 || atomic.LoadUint64(&c.sanitized) > 0) {
			c.logger.Printf("conn %s closed: rejected=%d sanitized=%d dropped=%d",
				c.id, atomic.LoadUint64(&c.rejected), atomic.LoadUint64(&c.sanitized), atomic.LoadUint64(&c.dropped))
		}
	})
}
