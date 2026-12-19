package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"promptcraft/backend/auth"
	"promptcraft/backend/db"
	"promptcraft/backend/game"
)

type request struct {
	Type      string `json:"type"`
	Token     string `json:"token"`
	Model     string `json:"model"`
	UnitID    string `json:"unit_id"`
	RequestID string `json:"request_id"`
	Command   string `json:"command"`
	Practice  bool   `json:"practice"`
	Paused    bool   `json:"paused"`
}

type client struct {
	conn   *websocket.Conn
	out    chan []byte
	legacy bool
	// The fields below are owned by the simulation loop after authentication.
	uid, role, name, unit string
	expires               time.Time
	world                 *game.World
	paused                bool
	seq                   int64
	previous              game.View
	budget, queries       int
}

type event struct {
	c     *client
	req   request
	leave bool
}

func (c *client) send(v any) {
	data, err := json.Marshal(v)
	if err == nil {
		select {
		case c.out <- data:
			return
		default:
		}
	}
	// One stalled browser must never stall another player's simulation.
	c.conn.Close()
}

func (c *client) fail(code string) {
	c.send(map[string]string{"type": "error", "code": code, "message": code})
}

func (c *client) writeLoop() {
	defer c.conn.Close()
	timer := time.NewTicker(15 * time.Second)
	defer timer.Stop()
	for {
		var kind int
		var data []byte
		select {
		case msg, ok := <-c.out:
			if !ok {
				return
			}
			kind, data = websocket.TextMessage, msg
		case <-timer.C:
			kind = websocket.PingMessage
		}
		c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := c.conn.WriteMessage(kind, data); err != nil {
			return
		}
	}
}

func (s *Server) submit(e event) bool {
	select {
	case s.events <- e:
		return true
	case <-s.done:
		return false
	}
}

func (s *Server) websocket(w http.ResponseWriter, r *http.Request) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	// Gorilla's default policy checks the browser Origin against Host.
	ws, err := (&websocket.Upgrader{HandshakeTimeout: 5 * time.Second}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(4096)
	ws.SetReadDeadline(time.Now().Add(8 * time.Second))
	var first request
	if ws.ReadJSON(&first) != nil || first.Type != "auth" {
		reject(ws)
		return
	}
	claims, err := auth.ValidateClaims(first.Token, s.secret)
	if err != nil || (first.Practice && claims.Role != "guest") {
		reject(ws)
		return
	}
	c := &client{conn: ws, out: make(chan []byte, 32), legacy: r.URL.Path == "/ws", uid: claims.UID, role: claims.Role, expires: claims.ExpiresAt.Time, name: "Guest-" + claims.UID[:min(4, len(claims.UID))], budget: 40, queries: 12}
	if claims.Role == "user" {
		u, err := db.GetUserByID(s.db, c.uid)
		if err != nil {
			reject(ws)
			return
		}
		c.name = u.Username
	}
	first.Token = ""
	ws.SetReadDeadline(time.Now().Add(45 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	if !s.submit(event{c: c, req: first}) {
		ws.Close()
		return
	}
	go c.writeLoop()
	defer s.submit(event{c: c, leave: true})
	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var req request
		if kind != websocket.TextMessage || json.Unmarshal(data, &req) != nil || req.Type == "auth" {
			req = request{Type: "invalid"}
		}
		if !s.submit(event{c: c, req: req}) {
			return
		}
	}
}

func reject(ws *websocket.Conn) {
	defer ws.Close()
	ws.SetWriteDeadline(time.Now().Add(2 * time.Second))
	ws.WriteJSON(map[string]string{"type": "error", "code": "auth_failed", "message": "auth_failed"})
}
