package game

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
)

type chunk [ChunkSize][ChunkSize]uint8

var terrainNames = []string{"grass", "forest", "rock", "water"}

const (
	grass = iota
	forest
	rock
	water
)

type growth struct {
	At   int64
	Pos  Point
	Kind string
}

type World struct {
	Seed     int64
	Tick     int64
	Chunks   [GridSize / ChunkSize][GridSize / ChunkSize]chunk
	Entities map[string]*entity
	NextID   int64
	Growth   []growth
	Guests   map[string]bool
	Pending  []Action
	Actions  []Action `json:"-"`
	Deaths   []Death  `json:"-"`
	// Rebuilt when loading a saved world. Actors are always processed in ID order.
	grid   [GridSize][GridSize]*entity
	actors []*entity
}

func (w *World) cell(p Point) *uint8 {
	return &w.Chunks[p.Y/ChunkSize][p.X/ChunkSize][p.Y%ChunkSize][p.X%ChunkSize]
}
func (w *World) tile(p Point) string { return terrainNames[*w.cell(p)] }
func (w *World) at(p Point) *entity  { return w.grid[p.Y][p.X] }
func (w *World) dry(p Point) bool    { return p.valid() && *w.cell(p) != water }
func (w *World) free(p Point) bool   { return w.dry(p) && w.at(p) == nil }

// A ford every 16 rows connects both banks. Keep new arrivals along the
// west bank and wolves in the outer hills.
func bank(y int) int  { return GridSize/2 + abs(16-y%32)/2 - 3 }
func ford(y int) bool { return y%16 <= 1 }

func NewWorld(seed int64) *World {
	w := &World{Seed: seed, Guests: map[string]bool{}, Entities: make(map[string]*entity)}
	rng := rand.New(rand.NewSource(seed))
	for y := 0; y < GridSize; y++ {
		for x := 0; x < GridSize; x++ {
			p := Point{x, y}
			delta := x - bank(y)
			k := grass
			switch {
			case delta >= 0 && delta < 2 && !ford(y):
				k = water
			case abs(delta) <= 2 || (abs(delta) < 6 && ford(y)):
				k = grass
			case (x < 13 || x > 52) && (x+y/3)%8 < 5:
				k = rock
			case ((x+y/4)/8+(y+x/6)/7)%3 == 1:
				k = forest
			}
			*w.cell(p) = uint8(k)
			if k == water || abs(delta) <= 1 || ford(y) || x%7 == 0 || y%7 == 0 {
				continue
			}
			n := rng.Intn(100)
			var kind string
			switch {
			case n < 6:
				kind = "tree"
			case n < 10:
				kind = "apple"
			case n < 14:
				kind = "stone"
			case n < 18:
				kind = "wood"
			case n < 21:
				kind = "fiber"
			case k == forest && n < 34:
				kind = "tree"
			case k == rock && n < 28:
				kind = "stone"
			default:
				continue
			}
			w.addObject(kind, p, "")
		}
	}
	// Supply patches guarantee all first-camp ingredients, preserving a clear
	// corridor for walking. Never generate fresh resources when a guest rejoins.
	for y := 4; y < GridSize-3; y += 6 {
		center := Point{bank(y) - 5, y}
		for i, dir := range directions {
			p := center.add(dir)
			if old := w.at(p); old != nil {
				w.Remove(old.ID)
			}
			if i%2 == 1 {
				w.addObject([]string{"apple", "wood", "stone", "fiber"}[i/2], p, "")
			}
		}
		if e := w.at(center); e != nil {
			w.Remove(e.ID)
		}
		for _, offset := range []Point{{-3, -1}, {2, 3}} {
			p := center.add(offset)
			if w.free(p) {
				w.addObject("tree", p, "")
			}
		}
	}
	for _, x := range []int{6, GridSize - 7} {
		for y := 8; y < GridSize; y += 16 {
			p := Point{x, y}
			if old := w.at(p); old != nil {
				w.Remove(old.ID)
			}
			w.addObject("wolf", p, "")
		}
	}
	return w
}

func (w *World) put(e *entity) {
	w.Entities[e.ID] = e
	w.grid[e.Pos.Y][e.Pos.X] = e
	if e.Body != nil {
		idx, _ := slices.BinarySearchFunc(w.actors, e.ID, func(a *entity, id string) int { return strings.Compare(a.ID, id) })
		w.actors = slices.Insert(w.actors, idx, e)
	}
}
func (w *World) addObject(kind string, p Point, owner string) *entity {
	w.NextID++
	e := &entity{ID: fmt.Sprintf("object-%d", w.NextID), Kind: kind, Pos: p, HP: MaxHP, Owner: owner}
	switch kind {
	case "wolf":
		e.HP = 45
		e.Body = &actor{Home: &p}
		e.ReadyAt = w.Tick + 10
	case "farm":
		e.ReadyAt = w.Tick + 300*TickRate
	case "chest", "drop":
		e.Inventory = map[string]int{}
	}
	w.put(e)
	return e
}
func (w *World) Remove(id string) {
	if e := w.Entities[id]; e != nil {
		w.grid[e.Pos.Y][e.Pos.X] = nil
		delete(w.Entities, id)
		if e.Body != nil {
			idx := slices.Index(w.actors, e)
			w.actors = slices.Delete(w.actors, idx, idx+1)
		}
	}
}

var animals = []string{"bunny", "cat", "dog", "cow", "caterpillar", "chick", "elephant", "fish", "giraffe", "hog", "lion", "monkey", "parrot", "pig", "tiger"}

func modelPath(species string) string { return "animals/animal-" + species + ".glb" }
func ValidModel(model string) bool {
	for _, species := range animals {
		if modelPath(species) == model {
			return true
		}
	}
	return false
}
func (w *World) FindPlayer(uid string) string {
	for _, e := range w.actors {
		if e.Kind == "player" && e.Owner == uid {
			return e.ID
		}
	}
	return ""
}
func (w *World) Spawn(id, uid, role, name, model string) error {
	if id == "" || w.Entities[id] != nil || uid == "" || w.FindPlayer(uid) != "" || strings.HasPrefix(id, "object-") {
		return errors.New("invalid or duplicate player")
	}
	if role != "user" && role != "guest" {
		return errors.New("invalid role")
	}
	if model == "" {
		model = modelPath(animals[(w.NextID+1)%int64(len(animals))])
	}
	if !ValidModel(model) {
		return errors.New("unknown animal")
	}
	// Closest available starting patch first, then nearby open ground.
	for ring := 0; ring <= 8; ring++ {
		for _, y := range []int{28, 34, 22, 40, 16, 46, 10, 52, 4, 58} {
			start := Point{bank(y) - 5, y}
			for dy := -ring; dy <= ring; dy++ {
				for dx := -ring; dx <= ring; dx++ {
					p := start.add(Point{dx, dy})
					if !w.free(p) || start.distance(p) != ring {
						continue
					}
					if !slices.ContainsFunc(directions, func(d Point) bool { return w.free(p.add(d)) }) {
						continue
					}
					b := &actor{ProtectedUntil: w.Tick + 120*TickRate, Name: name, Role: role, Model: model, Online: true, Satiety: 65, Water: 60, Stamina: 100, Auto: "off"}
					e := &entity{ID: id, Owner: uid, Kind: "player", Pos: p, HP: MaxHP, Body: b, Inventory: map[string]int{}}
					if role == "guest" {
						w.Guests[uid] = true
					}
					w.put(e)
					w.discover(e)
					return nil
				}
			}
		}
	}
	return errors.New("no open spawn position")
}
func (w *World) SetOnline(id string, online bool) {
	if e := w.Entities[id]; e != nil && e.Kind == "player" {
		e.Body.Online = online
	}
}
func (w *World) ResetSessions() {
	for uid := range w.Guests {
		w.ExpireGuest(uid)
	}
	for _, e := range w.actors {
		if e.Kind == "player" {
			e.Body.Online = false
		}
	}
}
func (w *World) discover(e *entity) {
	for y := max(0, e.Pos.Y-Sight); y <= min(GridSize-1, e.Pos.Y+Sight); y++ {
		for x := max(0, e.Pos.X-Sight); x <= min(GridSize-1, e.Pos.X+Sight); x++ {
			e.Body.Known[y] |= 1 << x
		}
	}
}

// Expiration also covers a guest who has died and has no live avatar.
func (w *World) ExpireGuest(uid string) {
	if !w.Guests[uid] {
		return
	}
	for _, e := range w.Entities {
		if e.Owner == uid {
			w.Remove(e.ID)
		}
	}
	delete(w.Guests, uid)
}
