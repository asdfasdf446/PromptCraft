// Package server owns all world mutations. Each connection has its own
// bounded writer. Only the owner sends to or closes a client's outbox.
package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"promptcraft/backend/db"
	"promptcraft/backend/game"
	"promptcraft/backend/handlers"
)

const maxPlayers = 10

type Server struct {
	db       *sql.DB
	secret   []byte
	world    *game.World
	clients  map[string]*client
	guests   map[string]int64
	events   chan event
	done     chan struct{}
	slots    chan struct{}
	lastStep atomic.Int64
	saved    int64
	dirty    bool
}

func New(database *sql.DB, secret []byte, seed int64) (*Server, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must have at least 32 bytes")
	}
	data, err := db.LoadWorld(database)
	if err != nil {
		return nil, err
	}
	var world *game.World
	if data == nil {
		world = game.NewWorld(seed)
	} else {
		world, err = game.Load(data)
		if err != nil {
			return nil, err
		}
		world.ResetSessions()
	}
	s := &Server{db: database, secret: secret, world: world, clients: map[string]*client{}, guests: map[string]int64{}, events: make(chan event, 128), done: make(chan struct{}), slots: make(chan struct{}, maxPlayers*2)}
	if err := s.save(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) Handler(static string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/ws", s.websocket)
	mux.HandleFunc("GET /ws", s.websocket)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	ready := func(w http.ResponseWriter, r *http.Request) {
		if last := s.lastStep.Load(); last == 0 || time.Since(time.UnixMilli(last)) > 3*time.Second {
			http.Error(w, "simulation unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": "ready", "tick_rate": game.TickRate})
	}
	mux.HandleFunc("GET /health/ready", ready)
	mux.HandleFunc("GET /health", ready)
	passwords := make(chan struct{}, 2)
	for path, handler := range map[string]http.HandlerFunc{
		"/login": handlers.LoginHandler(s.db, s.secret), "/register": handlers.RegisterHandler(s.db), "/guest": handlers.GuestHandler(s.secret),
	} {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if path != "/guest" {
				select {
				case passwords <- struct{}{}:
					defer func() { <-passwords }()
				default:
					http.Error(w, "busy", 429)
					return
				}
			}
			handler(w, r)
		})
	}
	if static != "" {
		fs := http.FileServer(http.Dir(static))
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			if !filepath.IsLocal(name) || strings.HasPrefix(name, ".") {
				http.NotFound(w, r)
				return
			}
			fi, err := os.Stat(filepath.Join(static, name))
			if err != nil || !fi.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if name == "index.html" {
				w.Header().Set("Cache-Control", "no-store")
			}
			fs.ServeHTTP(w, r)
		})
	}
	return mux
}

func (s *Server) save() error {
	data, err := s.world.Save()
	if err != nil {
		return err
	}
	if err = db.SaveWorld(s.db, s.world.Tick, data); err != nil {
		return err
	}
	s.saved = s.world.Tick
	s.dirty = false
	return nil
}

func (s *Server) join(c *client, practice bool) {
	switch {
	case s.clients[c.uid] != nil:
		c.fail("duplicate_login")
		close(c.out)
		return
	case len(s.clients) >= maxPlayers:
		c.fail("server_full")
		close(c.out)
		return
	}
	s.clients[c.uid] = c
	c.world = s.world
	if practice {
		c.world = game.NewWorld(42)
	} else {
		delete(s.guests, c.uid)
	}
	c.unit = c.world.FindPlayer(c.uid)
	switch {
	case c.unit != "":
		c.ready()
	case c.role == "guest":
		c.start("")
	default:
		c.send(map[string]string{"type": "need_character"})
	}
}

func (s *Server) handle(e event) {
	c := e.c
	if e.req.Type == "auth" {
		s.join(c, e.req.Practice)
		return
	}
	if s.clients[c.uid] != c {
		return
	}
	if e.leave {
		delete(s.clients, c.uid)
		close(c.out)
		if c.world == s.world {
			s.world.SetOnline(c.unit, false)
			if c.role == "guest" {
				s.guests[c.uid] = s.world.Tick + 120*game.TickRate
			} else {
				s.dirty = true
			}
		}
		return
	}
	c.budget = max(-1, c.budget-1)
	if c.budget < 0 && e.req.Type != "command" {
		c.fail("rate_limited")
		return
	}
	if c.world != s.world {
		switch e.req.Type {
		case "practice_reset":
			if c.queries <= 0 {
				c.fail("rate_limited")
				return
			}
			c.queries--
			c.world = game.NewWorld(42)
			c.paused = false
			c.start("")
			return
		case "practice_pause":
			c.paused = e.req.Paused
			c.send(map[string]any{"type": "practice_paused", "paused": c.paused})
			return
		}
	}
	c.handle(e.req)
	if e.req.Type == "create_character" && c.role == "user" {
		s.dirty = true
	}
}

func (s *Server) step(now time.Time) error {
	s.world.Step()
	for uid, until := range s.guests {
		if s.world.Tick >= until {
			s.world.ExpireGuest(uid)
			delete(s.guests, uid)
		}
	}
	if len(s.world.Deaths) > 0 || s.dirty || s.world.Tick-s.saved >= 30*game.TickRate || (len(s.clients) > 0 && s.world.Tick-s.saved >= 5*game.TickRate) {
		if err := s.save(); err != nil {
			return err
		}
	}
	for _, c := range s.clients {
		if !now.Before(c.expires) {
			c.conn.Close()
			continue
		}
		c.budget = min(c.budget+2, 40)
		c.queries = min(c.queries+1, 12)
		if c.paused {
			continue
		}
		if c.world != s.world {
			c.world.Step()
		}
		if c.unit == "" {
			continue
		}
		for _, d := range c.world.Deaths {
			if d.UnitID == c.unit {
				var outcomes []game.Action
				for _, a := range c.world.Actions {
					if a.UnitID == c.unit {
						outcomes = append(outcomes, a)
					}
				}
				c.send(map[string]any{"type": "dead", "cause": d.Cause, "tick": c.world.Tick, "actions": outcomes})
				c.unit = ""
				c.previous = game.View{}
				break
			}
		}
		if c.unit != "" {
			c.publish(false)
		}
	}
	s.lastStep.Store(time.Now().UnixMilli())
	return nil
}

func (s *Server) Run(ctx context.Context) error {
	step := time.NewTicker(time.Second / game.TickRate)
	defer step.Stop()
	defer func() {
		close(s.done)
		s.lastStep.Store(0)
		for _, c := range s.clients {
			close(c.out)
			c.conn.Close()
		}
	}()
	var durations []time.Duration
	for {
		select {
		case <-ctx.Done():
			return s.save()
		case e := <-s.events:
			s.handle(e)
		case now := <-step.C:
			start := time.Now()
			if err := s.step(now); err != nil {
				return err
			}
			durations = append(durations, time.Since(start))
			if len(durations) == 600 {
				slices.Sort(durations)
				slog.Info("simulation", "tick", s.world.Tick, "clients", len(s.clients), "entities", len(s.world.Entities), "p95", durations[569], "p99", durations[593], "max", durations[599])
				durations = durations[:0]
			}
		}
	}
}
