package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"
)

// The envelope detects truncation and accidental byte changes. The snapshot
// includes active routes, partial timers, growth, and pending acknowledgements.
// Projected events are transient and must never fire a second time on load.
const snapshotVersion = 1

type snapshot struct {
	Version  int             `json:"version"`
	Checksum uint32          `json:"crc32"`
	Data     json.RawMessage `json:"world"`
}

func (w *World) Save() ([]byte, error) {
	data, err := json.Marshal(w)
	if err != nil {
		return nil, err
	}
	return json.Marshal(snapshot{snapshotVersion, crc32.ChecksumIEEE(data), data})
}

func Load(data []byte) (*World, error) {
	var s snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("decode snapshot: %w", err)
	}
	if s.Version != snapshotVersion {
		return nil, fmt.Errorf("unsupported snapshot version %d", s.Version)
	}
	if crc32.ChecksumIEEE(s.Data) != s.Checksum {
		return nil, errors.New("world checksum mismatch")
	}
	w := new(World)
	if err := json.Unmarshal(s.Data, w); err != nil {
		return nil, fmt.Errorf("decode world: %w", err)
	}
	if w.Entities == nil || w.Guests == nil || w.Tick < 0 || w.NextID < 0 {
		return nil, errors.New("invalid world header")
	}
	for y := 0; y < GridSize; y++ {
		for x := 0; x < GridSize; x++ {
			if int(*w.cell(Point{x, y})) >= len(terrainNames) {
				return nil, errors.New("invalid terrain")
			}
		}
	}
	for _, g := range w.Growth {
		if !w.dry(g.Pos) || (!isResource(g.Kind) && g.Kind != "wolf") {
			return nil, errors.New("invalid growth event")
		}
	}
	entities := w.Entities
	w.Entities = make(map[string]*entity, len(entities))
	for id, e := range entities {
		if e == nil || id == "" || id != e.ID || !w.free(e.Pos) || !w.validEntity(e) {
			return nil, fmt.Errorf("invalid entity %q", id)
		}
		if e.Kind == "player" || e.Kind == "chest" || e.Kind == "drop" {
			if e.Inventory == nil {
				e.Inventory = map[string]int{}
			}
		}
		w.put(e)
	}
	return w, nil
}

func (w *World) validEntity(e *entity) bool {
	if e.HP <= 0 || e.HP > MaxHP {
		return false
	}
	if e.Kind != "player" {
		raw, ok := strings.CutPrefix(e.ID, "object-")
		n, err := strconv.ParseInt(raw, 10, 64)
		if !ok || err != nil || n < 1 || n > w.NextID {
			return false
		}
	}
	for k, n := range e.Inventory {
		if itemWeight[k] == 0 || n <= 0 {
			return false
		}
	}
	if len(e.Needed) > 0 {
		if e.Kind != "shelter" && e.Kind != "workbench" {
			return false
		}
		for item, n := range e.Needed {
			if n <= 0 || n > recipes[e.Kind][item] {
				return false
			}
		}
	}
	b := e.Body
	switch e.Kind {
	case "player":
		if b == nil || e.Owner == "" || strings.HasPrefix(e.ID, "object-") || w.FindPlayer(e.Owner) != "" || !ValidModel(b.Model) {
			return false
		}
		if (b.Role != "user" && b.Role != "guest") || (b.Role == "guest") != w.Guests[e.Owner] {
			return false
		}
		if b.Satiety < 0 || b.Satiety > 100 || b.Water < 0 || b.Water > 100 || b.Stamina < 0 || b.Stamina > 100 || weight(e.Inventory) > CarryLimit {
			return false
		}
		if b.Equipment != "" && (e.Inventory[b.Equipment] == 0 || (b.Equipment != "axe" && b.Equipment != "spear")) {
			return false
		}
		if b.Quota != nil && (*b.Quota < 0 || *b.Quota > 100 || (b.Auto != "apple" && b.Auto != "wood")) {
			return false
		}
		if b.Auto != "off" && b.Auto != "wood" && b.Auto != "apple" && b.Auto != "survive" {
			return false
		}
	case "wolf":
		if b == nil || b.Home == nil {
			return false
		}
	default:
		return b == nil && (isStructure(e.Kind) || isResource(e.Kind) || e.Kind == "drop")
	}
	if b.Home != nil && !b.Home.valid() || b.Chest != nil && !b.Chest.valid() || len(b.Recent) > 128 || len(b.Tasks) > MaxActionQueueLength {
		return false
	}
	for _, t := range b.Tasks {
		if !t.Target.valid() || t.Duration < 0 || t.Elapsed < 0 || t.Elapsed > t.Duration {
			return false
		}
		if e.Kind == "player" {
			orig, ok := parse(t.Raw)
			if !ok || orig.Verb != t.Verb || orig.Item != t.Item || orig.Heading != t.Heading {
				return false
			}
			if (orig.Location == nil) != (t.Location == nil) || (orig.Location != nil && *orig.Location != *t.Location) {
				return false
			}
		} else if t.Verb != "attack" && t.Verb != "move" {
			return false
		}
		for _, p := range t.Route {
			if !p.valid() {
				return false
			}
		}
	}
	return true
}
