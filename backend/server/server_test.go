package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"promptcraft/backend/game"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"promptcraft/backend/auth"
	"promptcraft/backend/db"
)

var testSecret = []byte("isolated-test-signing-material-only")

func TestGateway(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	s, err := New(database, testSecret, 42)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	httpd := httptest.NewServer(s.Handler(""))
	defer httpd.Close()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	endpoint := "ws" + strings.TrimPrefix(httpd.URL, "http") + "/api/v1/ws"
	conn, res, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {"https://unrelated.invalid"}})
	if err == nil {
		conn.Close()
		t.Fatal("cross origin request accepted")
	}
	if res == nil || res.StatusCode != 403 {
		t.Fatalf("got %v", err)
	}
	res.Body.Close()

	do := func(t *testing.T) {
		ws, _, err := websocket.DefaultDialer.Dial(endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer ws.Close()
		ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		read := func(typ string) map[string]any {
			for {
				var packet map[string]any
				if err := ws.ReadJSON(&packet); err != nil {
					t.Fatal(err)
				}
				if packet["type"] == typ {
					return packet
				}
				if packet["type"] == "error" {
					t.Fatal(packet)
				}
			}
		}
		write := func(packet any) {
			if err := ws.WriteJSON(packet); err != nil {
				t.Fatal(err)
			}
		}
		token, err := auth.IssueToken(uuid.NewString(), "guest", time.Minute, testSecret)
		if err != nil {
			t.Fatal(err)
		}
		write(map[string]any{"type": "auth", "token": token, "practice": true})
		id := read("auth_ok")["unit_id"]
		first := read("snapshot")
		if id == nil || first["seq"] != float64(1) || len(first["tiles"].([]any)) != 625 {
			t.Fatal("missing first frame")
		}
		write(request{Type: "command", Command: "move north", RequestID: "one"})
		if read("command_result")["status"] != "accepted" {
			t.Error("move rejected")
		}
		delta := read("delta")
		if delta["tiles"] != nil || delta["seq"] != float64(2) || len(delta["units"].([]any)) != 1 {
			t.Error("expected one player delta")
		}
		write(request{Type: "sync"})
		sync := read("snapshot")
		if sync["actions"] != nil || sync["seq"].(float64) <= 2 {
			t.Error("bad resync")
		}
	}
	t.Run("concurrent", func(t *testing.T) {
		for i := 0; i < maxPlayers; i++ {
			t.Run("session", func(t *testing.T) { t.Parallel(); do(t) })
		}
	})
}

func TestCorruptSaveFailsClosed(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "broken.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err = db.SaveWorld(d, 3, []byte("broken")); err != nil {
		t.Fatal(err)
	}
	if _, err = New(d, testSecret, 42); err == nil {
		t.Fatal("corrupt save accepted")
	}
	data, err := db.LoadWorld(d)
	if err != nil || string(data) != "broken" {
		t.Fatal("corrupt save overwritten")
	}
}

func TestDeathCommitsBeforeRespawn(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	s, err := New(database, testSecret, 42)
	if err != nil {
		t.Fatal(err)
	}
	uid := "registered"
	if err := s.world.Spawn("old", uid, "user", "hero", ""); err != nil {
		t.Fatal(err)
	}
	e := s.world.Entities["old"]
	e.HP = 1
	e.Body.Water = 0
	s.world.Tick = 299
	if _, code := s.world.Enqueue("old", "gather apple", "terminal"); code != "queued" {
		t.Fatal(code)
	}
	c := &client{out: make(chan []byte, 10), uid: uid, role: "user", name: "hero", budget: 10, expires: time.Now().Add(time.Hour)}
	s.join(c, false)
	<-c.out
	<-c.out
	if err := s.step(time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case raw := <-c.out:
		var death struct {
			Type, Cause string
			Actions     []game.Action
		}
		if err := json.Unmarshal(raw, &death); err != nil || death.Type != "dead" || death.Cause != "thirst" || len(death.Actions) != 1 || death.Actions[0].RequestID != "terminal" {
			t.Fatalf("unexpected final event: %s", raw)
		}
	default:
		t.Fatal("no death event")
	}
	data, err := db.LoadWorld(database)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := game.Load(data)
	if err != nil || saved.FindPlayer(uid) != "" {
		t.Fatal("dead body restored", err)
	}
	s.handle(event{c: c, req: request{Type: "create_character", Model: "animals/animal-cat.glb"}})
	if c.unit == "" || c.unit == "old" || s.world.FindPlayer(uid) != c.unit {
		t.Fatal("respawn failed")
	}
	c.command(request{UnitID: "old", Command: "move north", RequestID: "stale"})
	<-c.out
	<-c.out
	if !strings.Contains(string(<-c.out), "unit_mismatch") {
		t.Error("accepted input for previous life")
	}
}
