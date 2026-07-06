package net

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"arenacast/server/match"
	"arenacast/server/proto"
	"arenacast/server/sim"
)

// Server exposes the WebSocket game/spectator endpoints and an HTTP stats API.
type Server struct {
	mm       *match.Matchmaker
	cfg      sim.Config
	logger   *log.Logger
	upgrader websocket.Upgrader
	connSeq  int64
}

// NewServer wires the HTTP handlers to a matchmaker.
func NewServer(mm *match.Matchmaker, cfg sim.Config, logger *log.Logger) *Server {
	return &Server{
		mm:     mm,
		cfg:    cfg,
		logger: logger,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 4096,
			// Dev-friendly: allow browser clients from any origin.
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// Static describes optional built web bundles to serve alongside the API so one
// server process can host the whole demo.
type Static struct {
	Client    string // served at "/"
	Spectator string // served at "/spectator/"
}

// Handler returns the configured HTTP mux. Any non-empty Static dirs are served
// so the built client/spectator can be hosted by the game server directly.
func (s *Server) Handler(static Static) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS(false))
	mux.HandleFunc("/spectate", s.handleWS(true))
	mux.HandleFunc("/stats", s.handleStats)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	// More specific patterns win in ServeMux regardless of registration order,
	// so "/spectator/" takes precedence over the "/" catch-all.
	if static.Spectator != "" {
		mux.Handle("/spectator/", http.StripPrefix("/spectator/", http.FileServer(http.Dir(static.Spectator))))
	}
	if static.Client != "" {
		mux.Handle("/", http.FileServer(http.Dir(static.Client)))
	}
	return mux
}

func (s *Server) handleWS(spectator bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := s.upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		id := s.newID()
		conn := newConn(id, ws, s.mm, s.cfg, s.logger, spectator)

		// Tell the client its id and the shared physics config.
		conn.Send(proto.WelcomeMsg{Type: "welcome", PlayerID: id, Config: s.cfg})

		go conn.writePump()

		if spectator {
			s.mm.Spectate(conn, r.URL.Query().Get("room"))
		} else {
			if name := r.URL.Query().Get("name"); name != "" {
				conn.name = clampName(name)
			}
			s.mm.Join(conn)
		}

		conn.readPump()
	}
}

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(s.mm.Stats())
}

func (s *Server) newID() string {
	n := atomic.AddInt64(&s.connSeq, 1)
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "p_" + hex.EncodeToString(b[:]) + "_" + time.Now().Format("150405") + "_" + itoa(n)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func shortName(id string) string {
	if len(id) <= 6 {
		return id
	}
	return id[len(id)-6:]
}

func clampName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 24 {
		name = name[:24]
	}
	if name == "" {
		return "anon"
	}
	return name
}
