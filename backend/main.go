package main

import (
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"promptcraft/backend/auth"
	dbpkg "promptcraft/backend/db"
	"promptcraft/backend/game"
	"promptcraft/backend/handlers"
	"promptcraft/backend/store"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

type ClientSession struct {
	UnitID string
	UID    string // JWT uid claim
	Role   string // "guest" | "user"
	Name   string
	mu     sync.Mutex
}

func (s *ClientSession) WriteJSON(conn *websocket.Conn, v interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return conn.WriteJSON(v)
}

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins for LAN access
		},
	}

	world         = game.NewWorld()
	clients       = make(map[*websocket.Conn]*ClientSession)
	activeUsers   = make(map[string]*websocket.Conn)
	mu            sync.Mutex
	sqliteDB      *sql.DB
	rdb           *redis.Client
	jwtSecret     []byte
	debugLogger   *log.Logger
)

type ClientCommand struct {
	Type      string `json:"type,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Command   string `json:"command"`
	UnitID    string `json:"unit_id"`
	Model     string `json:"model,omitempty"`
}

type CommandResult struct {
	Type        string `json:"type"`
	RequestID   string `json:"request_id,omitempty"`
	UnitID      string `json:"unit_id,omitempty"`
	Command     string `json:"command,omitempty"`
	Status      string `json:"status"`
	Code        string `json:"code"`
	Message     string `json:"message"`
	QueueLength int    `json:"queue_length,omitempty"`
	QueueLimit  int    `json:"queue_limit,omitempty"`
	Tick        int64  `json:"tick"`
}

type TileState struct {
	GridX int    `json:"grid_x"`
	GridY int    `json:"grid_y"`
	Kind  string `json:"kind"`
}

type UnitState struct {
	ID          string   `json:"id"`
	OwnerUID    string   `json:"owner_uid,omitempty"`
	Role        string   `json:"role,omitempty"`
	Kind        string   `json:"kind"`
	GridX       int      `json:"grid_x"`
	GridY       int      `json:"grid_y"`
	StackLevel  int      `json:"stack_level"`
	HP          int      `json:"hp"`
	Qi          int      `json:"qi,omitempty"`
	Satiety     int      `json:"satiety,omitempty"`
	Name        string   `json:"name"`
	Model       string   `json:"model"`
	Online      bool     `json:"online,omitempty"`
	ActionQueue []string `json:"action_queue"`
}

type ActionEvent struct {
	UnitID           string `json:"unit_id"`
	Action           string `json:"action"`
	X                int    `json:"x"`
	Y                int    `json:"y"`
	StackLevel       int    `json:"stack_level"`
	TargetX          int    `json:"target_x"`
	TargetY          int    `json:"target_y"`
	TargetStackLevel int    `json:"target_stack_level"`
}

type DeathEvent struct {
	UnitID     string `json:"unit_id"`
	Kind       string `json:"kind"`
	GridX      int    `json:"grid_x"`
	GridY      int    `json:"grid_y"`
	StackLevel int    `json:"stack_level"`
	Model      string `json:"model"`
}

type ServerWorldState struct {
	Tiles   []TileState   `json:"tiles"`
	Units   []UnitState   `json:"units"`
	Tick    int64         `json:"tick"`
	Actions []ActionEvent `json:"actions,omitempty"`
	Deaths  []DeathEvent  `json:"deaths,omitempty"`
}

func writeCommandResult(session *ClientSession, conn *websocket.Conn, result CommandResult) {
	if err := session.WriteJSON(conn, result); err != nil {
		log.Println("Command result write error:", err)
	}
}

func debugLog(format string, args ...any) {
	if debugLogger != nil {
		debugLogger.Printf(format, args...)
	}
}

func initDebugLogger() {
	if err := os.MkdirAll("./logs", 0755); err != nil {
		log.Printf("Debug log directory init failed: %v\n", err)
		return
	}

	logFile, err := os.OpenFile(filepath.Join("./logs", "debug.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Printf("Debug log init failed: %v\n", err)
		return
	}

	debugLogger = log.New(io.MultiWriter(logFile), "[debug] ", log.LstdFlags)
}

func buildCommandResult(cmd ClientCommand, unitID string, status string, code string, message string, queueLength int, queueLimit int) CommandResult {
	return CommandResult{
		Type:        "command_result",
		RequestID:   cmd.RequestID,
		UnitID:      unitID,
		Command:     cmd.Command,
		Status:      status,
		Code:        code,
		Message:     message,
		QueueLength: queueLength,
		QueueLimit:  queueLimit,
		Tick:        world.Tick,
	}
}

func buildPlayerIdentity(claims *auth.Claims) (string, string) {
	if claims.Role == "guest" {
		return claims.UID, "Guest"
	}
	user, err := dbpkg.GetUserByID(sqliteDB, claims.UID)
	if err != nil {
		return claims.UID, "User-" + claims.UID[:8]
	}
	return user.Username, user.Username
}

func spawnOrRestoreUnit(claims *auth.Claims) (*game.Unit, string, error) {
	accountID, displayName := buildPlayerIdentity(claims)
	if claims.Role == "guest" {
		unitID := uuid.New().String()
		unit, err := world.SpawnUnit(unitID, claims.UID, claims.Role, displayName)
		return unit, accountID, err
	}

	snapshot, err := dbpkg.GetSnapshotByUserID(sqliteDB, claims.UID)
	if err == nil {
		// If the registered character is dead, trigger recreation.
		if snapshot.HP <= 0 {
			return nil, accountID, nil
		}

		unit := &game.Unit{
			ID:          snapshot.UnitID,
			OwnerUID:    claims.UID,
			Role:        snapshot.Role,
			Kind:        game.UnitKind(snapshot.Kind),
			Name:        snapshot.Name,
			Model:       snapshot.Model,
			GridX:       snapshot.GridX,
			GridY:       snapshot.GridY,
			StackLevel:  snapshot.StackLevel,
			HP:          snapshot.HP,
			Qi:          snapshot.Qi,
			Satiety:     snapshot.Satiety,
			Attack:      snapshot.Attack,
			Online:      true,
			ActionQueue: []string{},
		}
		// In case they were already in the world map (offline state), clean up.
		world.RemoveUnit(unit.ID)
		if err := world.PlaceExistingPlayer(unit); err != nil {
			return nil, "", err
		}
		return unit, accountID, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return nil, "", err
	}

	// No snapshot exists, trigger recreation.
	return nil, accountID, nil
}

func markUserOffline(unitID string) {
	world.MarkOffline(unitID)
	unit := world.GetUnit(unitID)
	if unit == nil {
		return
	}
	if err := dbpkg.UpsertSnapshot(sqliteDB, unit.OwnerUID, unit); err != nil {
		log.Printf("Snapshot save failed for user %s: %v\n", unit.OwnerUID, err)
	}
	if err := store.WriteUnit(rdb, unit, unit.OwnerUID, unit.Role); err != nil {
		log.Printf("Redis sync failed for unit %s: %v\n", unit.ID, err)
	}
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Upgrade error:", err)
		return
	}
	defer conn.Close()

	// Auth handshake: first message must be {"type":"auth","token":"..."}
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var authMsg map[string]string
	if err := conn.ReadJSON(&authMsg); err != nil {
		log.Println("Auth read error:", err)
		conn.WriteJSON(map[string]string{"type": "error", "code": "auth_failed", "message": "auth timeout or invalid message"})
		return
	}
	conn.SetReadDeadline(time.Time{}) // clear deadline

	if authMsg["type"] != "auth" || authMsg["token"] == "" {
		conn.WriteJSON(map[string]string{"type": "error", "code": "auth_failed", "message": "first message must be auth"})
		return
	}

		claims, err := auth.ValidateClaims(authMsg["token"], jwtSecret)
		if err != nil {
			conn.WriteJSON(map[string]string{"type": "error", "code": "auth_failed", "message": "invalid token"})
			return
		}

		if claims.Role == "user" {
			mu.Lock()
			if existingConn, ok := activeUsers[claims.UID]; ok && existingConn != conn {
				mu.Unlock()
				conn.WriteJSON(map[string]string{"type": "error", "code": "duplicate_login", "message": "user already connected"})
				return
			}
			mu.Unlock()
		}

		unit, accountID, err := spawnOrRestoreUnit(claims)
		if err != nil {
			log.Println("Spawn error:", err)
			conn.WriteJSON(map[string]string{"error": err.Error()})
			return
		}

		var unitID string
		if unit != nil {
			unitID = unit.ID
		}
		playerName := accountID

		session := &ClientSession{UnitID: unitID, UID: claims.UID, Role: claims.Role, Name: playerName}
		mu.Lock()
		clients[conn] = session
		if claims.Role == "user" {
			activeUsers[claims.UID] = conn
		}
		mu.Unlock()

		if unit != nil {
			// Sync initial state to Redis
			if err := store.WriteUnit(rdb, unit, claims.UID, claims.Role); err != nil {
				log.Printf("Redis sync failed for unit %s: %v\n", unit.ID, err)
			}

			if claims.Role == "user" {
				if err := dbpkg.UpsertSnapshot(sqliteDB, claims.UID, unit); err != nil {
					log.Printf("Snapshot save failed for user %s: %v\n", claims.UID, err)
				}
			}

			log.Printf("Player %s (%s) active at (%d, %d, %d)\n", playerName, claims.Role, unit.GridX, unit.GridY, unit.StackLevel)

			// Notify client of their unit ID
			session.WriteJSON(conn, map[string]string{"type": "auth_ok", "unit_id": unitID})
		} else {
			// Notify client they need to create a character
			session.WriteJSON(conn, map[string]string{"type": "need_character"})
		}

	// Send initial state
	broadcastWorldState()

	// Handle incoming commands
	for {
		var cmd ClientCommand
		err := conn.ReadJSON(&cmd)
		if err != nil {
			log.Println("Read error:", err)
			break
		}

		// Handle synchronous query_world
		if cmd.Type == "query_world" || (cmd.Type == "command" && cmd.Command == "query_world") {
			grid := world.QueryWorld()
			session.WriteJSON(conn, map[string]interface{}{
				"type":       "query_world_result",
				"request_id": cmd.RequestID,
				"grid":       grid,
			})
			continue
		}

		// Handle synchronous query_state
		if cmd.Type == "query_state" || (cmd.Type == "command" && cmd.Command == "query_state") {
			targetID := cmd.UnitID
			if targetID == "" {
				targetID = unitID
			}
			targetUnit := world.GetUnit(targetID)
			if targetUnit == nil {
				session.WriteJSON(conn, map[string]string{"type": "error", "message": "target unit not found"})
				continue
			}
			session.WriteJSON(conn, map[string]interface{}{
				"type":         "query_result",
				"request_id":   cmd.RequestID,
				"id":           targetUnit.ID,
				"hp":           targetUnit.HP,
				"qi":           targetUnit.Qi,
				"satiety":      targetUnit.Satiety,
				"grid_x":       targetUnit.GridX,
				"grid_y":       targetUnit.GridY,
				"stack_level":  targetUnit.StackLevel,
				"online":       targetUnit.Online,
			})
			continue
		}

		// Handle character creation
		if cmd.Type == "create_character" {
			if unitID != "" {
				session.WriteJSON(conn, map[string]string{"type": "error", "message": "character already exists"})
				continue
			}
			if cmd.Model == "" {
				session.WriteJSON(conn, map[string]string{"type": "error", "message": "model required for character creation"})
				continue
			}
			newUnit, err := world.CreateCharacter(uuid.New().String(), claims.UID, claims.Role, playerName, cmd.Model)
			if err != nil {
				session.WriteJSON(conn, map[string]string{"type": "error", "message": err.Error()})
				continue
			}
			unitID = newUnit.ID
			session.UnitID = unitID
			mu.Lock()
			clients[conn] = session
			mu.Unlock()

			// Notify client of their new unit ID
			session.WriteJSON(conn, map[string]string{"type": "auth_ok", "unit_id": unitID})
			broadcastWorldState()
			continue
		}

		if cmd.Type != "" && cmd.Type != "command" {
			debugLog("command rejected request_id=%s code=malformed_message reason=unsupported_message_type player=%s", cmd.RequestID, playerName)
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "rejected", "malformed_message", "unsupported message type", 0, game.MaxActionQueueLength))
			continue
		}

		if unitID == "" {
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "rejected", "need_character", "you must create a character first", 0, game.MaxActionQueueLength))
			continue
		}

		if cmd.Command == "" || cmd.UnitID == "" {
			debugLog("command rejected request_id=%s code=malformed_message reason=missing_fields player=%s", cmd.RequestID, playerName)
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "rejected", "malformed_message", "command and unit_id are required", 0, game.MaxActionQueueLength))
			continue
		}

		// Validate unit ownership
		if cmd.UnitID != unitID {
			debugLog("command rejected request_id=%s code=unit_mismatch player=%s unit_id=%s session_unit_id=%s", cmd.RequestID, playerName, cmd.UnitID, unitID)
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "rejected", "unit_mismatch", "unit_id does not belong to this connection", 0, game.MaxActionQueueLength))
			continue
		}

		// Enqueue command
		result := world.EnqueueCommandForUnit(unitID, cmd.Command)
		if result.Accepted {
			log.Printf("Player %s queued command: %s\n", playerName, cmd.Command)
			debugLog("command accepted request_id=%s player=%s unit_id=%s command=%s queue_length=%d queue_limit=%d", cmd.RequestID, playerName, unitID, cmd.Command, result.QueueLength, result.QueueLimit)
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "accepted", string(result.Code), "command queued", result.QueueLength, result.QueueLimit))
			// Broadcast updated state immediately so UI reflects the queue
			broadcastWorldState()
		} else {
			message := "command rejected"
			switch result.Code {
			case game.EnqueueCommandResultInvalidCommand:
				message = "invalid command"
			case game.EnqueueCommandResultQueueFull:
				message = "action queue is full"
			case game.EnqueueCommandResultUnitNotFound:
				message = "unit not found"
			}
			debugLog("command rejected request_id=%s player=%s unit_id=%s command=%s code=%s queue_length=%d queue_limit=%d", cmd.RequestID, playerName, unitID, cmd.Command, result.Code, result.QueueLength, result.QueueLimit)
			writeCommandResult(session, conn, buildCommandResult(cmd, unitID, "rejected", string(result.Code), message, result.QueueLength, result.QueueLimit))
		}
	}

	// Cleanup
	mu.Lock()
	delete(clients, conn)
	if session.Role == "user" {
		delete(activeUsers, session.UID)
	}
	mu.Unlock()

	switch session.Role {
	case "guest":
		world.RemoveUnit(unitID)
		store.DeleteUnit(rdb, unitID)
	case "user":
		markUserOffline(unitID)
	}

	broadcastWorldState()
	log.Printf("Player %s disconnected\n", playerName)
}

func broadcastWorldState() {
	mu.Lock()
	defer mu.Unlock()

	state := ServerWorldState{
		Tiles: []TileState{},
		Units: []UnitState{},
		Tick:  world.Tick,
	}

	for x := 0; x < game.GridSize; x++ {
		for y := 0; y < game.GridSize; y++ {
			state.Tiles = append(state.Tiles, TileState{GridX: x, GridY: y, Kind: string(world.Tiles[x][y].Kind)})
		}
	}

	// Add actions from last tick
	for _, action := range world.LastActions {
		state.Actions = append(state.Actions, ActionEvent{
			UnitID:           action.UnitID,
			Action:           action.Action,
			X:                action.X,
			Y:                action.Y,
			StackLevel:       action.StackLevel,
			TargetX:          action.TargetX,
			TargetY:          action.TargetY,
			TargetStackLevel: action.TargetStackLevel,
		})
	}

	for _, death := range world.LastDeaths {
		state.Deaths = append(state.Deaths, DeathEvent{
			UnitID:     death.UnitID,
			Kind:       string(death.Kind),
			GridX:      death.GridX,
			GridY:      death.GridY,
			StackLevel: death.StackLevel,
			Model:      death.Model,
		})
	}

	for _, unit := range world.Units {
		unitState := UnitState{
			ID:          unit.ID,
			OwnerUID:    unit.OwnerUID,
			Role:        unit.Role,
			Kind:        string(unit.Kind),
			GridX:       unit.GridX,
			GridY:       unit.GridY,
			StackLevel:  unit.StackLevel,
			HP:          unit.HP,
			Name:        unit.Name,
			Model:       unit.Model,
			ActionQueue: unit.ActionQueue,
		}
		if unit.Kind == game.UnitKindPlayer {
			unitState.Qi = unit.Qi
			unitState.Satiety = unit.Satiety
			unitState.Online = unit.Online
		}
		state.Units = append(state.Units, unitState)
	}

	for conn, session := range clients {
		err := session.WriteJSON(conn, state)
		if err != nil {
			log.Println("Broadcast error:", err)
			conn.Close()
			delete(clients, conn)
		}
	}
}

func tickLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		world.ProcessTick()
		broadcastWorldState()
		log.Printf("Tick %d processed\n", world.Tick)
	}
}

func qiRegenLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		world.RegenerateQi()
		log.Println("Qi regenerated")
	}
}

func main() {
	// Load JWT secret
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Fatal("JWT_SECRET environment variable not set")
	}
	jwtSecret = []byte(secret)

	// Init debug logger
	initDebugLogger()
	debugLog("debug logger initialized")

	// Init SQLite
	sqliteDB = dbpkg.Open("./promptcraft.db")
	defer sqliteDB.Close()

	// Init Redis
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	rdb = store.NewClient(redisAddr)

	// Start game loops
	go tickLoop()
	go qiRegenLoop()

	// Serve static files (frontend)
	fs := http.FileServer(http.Dir("../frontend/dist"))
	http.Handle("/", fs)

	// Auth endpoints
	http.HandleFunc("/register", handlers.RegisterHandler(sqliteDB))
	http.HandleFunc("/login", handlers.LoginHandler(sqliteDB, jwtSecret))
	http.HandleFunc("/guest", handlers.GuestHandler(rdb, jwtSecret))

	// WebSocket endpoint
	http.HandleFunc("/ws", handleWebSocket)

	// World Export endpoint
	http.HandleFunc("/world/export", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment;filename=world_state.csv")
		fmt.Fprint(w, world.GetWorldCSV())
	})

	serverAddr := os.Getenv("SERVER_ADDR")
	if serverAddr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8081"
		}
		serverAddr = "0.0.0.0:" + port
	}

	log.Printf("Server starting on %s", serverAddr)
	log.Fatal(http.ListenAndServe(serverAddr, nil))
}
