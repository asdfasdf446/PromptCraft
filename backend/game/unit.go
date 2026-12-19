// Package game simulates a single world. The caller owns its update loop.
// All mutations use simulation time and must be serialized by that caller.
package game

import (
	"maps"
	"slices"
)

const (
	TickRate             = 10
	GridSize             = 64
	ChunkSize            = 32
	Sight                = 12
	MaxActionQueueLength = 10
	CarryLimit           = 20
	MaxHP                = 100
)

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func (p Point) distance(q Point) int { return max(abs(p.X-q.X), abs(p.Y-q.Y)) }
func (p Point) add(q Point) Point    { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) valid() bool          { return p.X >= 0 && p.X < GridSize && p.Y >= 0 && p.Y < GridSize }

// Only these projections leave the simulation. Save data contains additional
// private components, including controller IDs and partially executed jobs.
type Tile struct {
	GridX int    `json:"grid_x"`
	GridY int    `json:"grid_y"`
	Kind  string `json:"kind"`
}

type Unit struct {
	Needed     map[string]int `json:"needed,omitempty"`
	ID         string         `json:"id"`
	GridX      int            `json:"grid_x"`
	GridY      int            `json:"grid_y"`
	StackLevel int            `json:"stack_level"`
	Name       string         `json:"name"`
	Model      string         `json:"model"`
	Kind       string         `json:"kind"`
	HP         int            `json:"hp"`
	Online     bool           `json:"online,omitempty"`
	Owned      bool           `json:"owned,omitempty"`
	// Empty owned containers need {}. Omit uninspectable inventories.
	Inventory map[string]int `json:"inventory,omitzero"`
	*Personal
}

type Personal struct {
	Quota       *int     `json:"quota,omitempty"`
	Automatic   bool     `json:"automatic,omitempty"`
	Remaining   int      `json:"remaining,omitempty"`
	Apples      int      `json:"apples"`
	Satiety     int      `json:"satiety"`
	Water       int      `json:"water"`
	Stamina     int      `json:"stamina"`
	Weight      float64  `json:"weight"`
	Capacity    int      `json:"capacity"`
	Auto        string   `json:"auto"`
	Paused      bool     `json:"paused"`
	ActionQueue []string `json:"action_queue"`
	Progress    float64  `json:"progress,omitempty"`
	Path        []Point  `json:"path,omitempty"`
	Home        *Point   `json:"home,omitempty"`
	Completed   []string `json:"completed"`
	Equipment   string   `json:"equipment,omitempty"`
}

type Action struct {
	UnitID    string `json:"unit_id"`
	RequestID string `json:"request_id,omitempty"`
	Action    string `json:"action"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	TargetX   int    `json:"target_x"`
	TargetY   int    `json:"target_y"`
	Success   bool   `json:"success"`
	Text      string `json:"text,omitempty"`
	Message   string `json:"message"`
}
type Death struct {
	UnitID string `json:"unit_id"`
	Kind   string `json:"kind"`
	GridX  int    `json:"grid_x"`
	GridY  int    `json:"grid_y"`
	Cause  string `json:"cause"`
}
type View struct {
	Tick    int64    `json:"tick"`
	Size    int      `json:"size"`
	Tiles   []Tile   `json:"tiles"`
	Units   []Unit   `json:"units"`
	Actions []Action `json:"actions"`
	Deaths  []Death  `json:"deaths"`
}

// Entity data is compact for passive resources. Active bodies alone have a
// separate state machine. Persisted entity IDs never depend on memory addresses.
type entity struct {
	Stock     int            `json:",omitempty"`
	Needed    map[string]int `json:",omitempty"`
	ID        string
	Kind      string
	Pos       Point
	HP        int
	Owner     string         `json:",omitempty"`
	Inventory map[string]int `json:",omitempty"`
	ReadyAt   int64          `json:",omitempty"`
	Body      *actor         `json:",omitempty"`
}

type actor struct {
	Quota          *int
	Recent         []string
	Delivery       bool
	ProtectedUntil int64
	Apples         int
	Name           string
	Model          string
	Role           string
	Online         bool
	Satiety        int
	Water          int
	Stamina        int
	Equipment      string
	Home           *Point
	Chest          *Point
	Auto           string
	Paused         bool
	Completed      []string
	Tasks          []job
	// Each bit represents one discovered column in the row's terrain.
	Known [GridSize]uint64
}

func (b *actor) mark(key string) {
	if !slices.Contains(b.Completed, key) {
		b.Completed = append(b.Completed, key)
	}
}
func (e *entity) project(private bool) Unit {
	u := Unit{Needed: maps.Clone(e.Needed), ID: e.ID, Kind: e.Kind, Name: e.Kind, GridX: e.Pos.X, GridY: e.Pos.Y, HP: e.HP}
	if private && e.Kind != "player" {
		u.Owned = true
	}
	if private && (e.Kind == "chest" || e.Kind == "player") {
		u.Inventory = maps.Clone(e.Inventory)
		if u.Inventory == nil {
			u.Inventory = map[string]int{}
		}
	}
	if e.Kind != "player" {
		return u
	}
	b := e.Body
	u.Name = b.Name
	u.Model = b.Model
	u.Online = b.Online
	if private {
		p := &Personal{
			Satiety: b.Satiety, Water: b.Water, Stamina: b.Stamina, Auto: b.Auto, Equipment: b.Equipment,
			Completed: append([]string{}, b.Completed...), ActionQueue: make([]string, 0, len(b.Tasks)),
			Apples: b.Apples, Weight: weight(e.Inventory), Capacity: CarryLimit, Paused: b.Paused,
		}
		if b.Quota != nil {
			n := *b.Quota
			p.Quota = &n
		}
		if b.Home != nil {
			h := *b.Home
			p.Home = &h
		}
		for _, t := range b.Tasks {
			p.ActionQueue = append(p.ActionQueue, t.Raw)
		}
		if len(b.Tasks) > 0 {
			t := b.Tasks[0]
			p.Automatic = t.Automatic
			p.Path = slices.Clone(t.Route)
			if t.Duration > 0 {
				p.Progress = float64(t.Elapsed) / float64(t.Duration)
			}
		}
		u.Personal = p
	}
	return u
}

// Restrict the projection before encoding. Neither task metadata nor social
// identifiers are sent to other players. A vanished unit need not have died.
func (w *World) View(id string) View {
	v := View{Tick: w.Tick, Size: GridSize}
	me := w.Entities[id]
	if me == nil || me.Kind != "player" {
		return v
	}
	r := me.Pos
	v.Tiles = make([]Tile, 0, (2*Sight+1)*(2*Sight+1))
	v.Units = make([]Unit, 0, cap(v.Tiles)/5)
	for y := max(0, r.Y-Sight); y <= min(GridSize-1, r.Y+Sight); y++ {
		for x := max(0, r.X-Sight); x <= min(GridSize-1, r.X+Sight); x++ {
			p := Point{x, y}
			v.Tiles = append(v.Tiles, Tile{x, y, w.tile(p)})
			if e := w.grid[y][x]; e != nil {
				u := e.project(me.Owner == e.Owner)
				if e == me && len(e.Body.Tasks) > 0 {
					u.Remaining = w.remaining(e, e.Body.Tasks[0])
				}
				v.Units = append(v.Units, u)
			}
		}
	}
	for _, a := range w.Actions {
		if a.UnitID == id {
			v.Actions = append(v.Actions, a)
			continue
		}
		if r.distance(Point{a.X, a.Y}) > Sight || r.distance(Point{a.TargetX, a.TargetY}) > Sight {
			continue
		}
		if !a.Success || !publicAction(a.Action) {
			continue
		}
		a.RequestID = ""
		v.Actions = append(v.Actions, a)
	}
	for _, d := range w.Deaths {
		if r.distance(Point{d.GridX, d.GridY}) <= Sight {
			v.Deaths = append(v.Deaths, d)
		}
	}
	return v
}
func publicAction(action string) bool {
	switch action {
	case "move", "attack", "build", "plan", "contribute", "dismantle", "gather", "eat", "drink", "drop", "interact":
		return true
	}
	return false
}
