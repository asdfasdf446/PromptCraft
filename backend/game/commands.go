package game

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type job struct {
	Production bool
	Raw        string
	RequestID  string
	Automatic  bool
	Verb       string
	Item       string
	Count      int
	Heading    Point
	Location   *Point
	Text       string

	// A job runs zero or more movement segments and at most one interaction
	// per cycle. Multi-harvest requests plan a fresh cycle after each harvest.
	Retries  int
	Planned  bool
	Route    []Point
	Target   Point
	Object   string
	Effect   string
	Duration int
	Elapsed  int
}

var directions = []Point{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}
var compass = map[string]int{
	"north": 0, "up": 0, "n": 0,
	"northeast": 1, "ne": 1,
	"east": 2, "right": 2, "e": 2,
	"southeast": 3, "se": 3,
	"south": 4, "down": 4, "s": 4,
	"southwest": 5, "sw": 5,
	"west": 6, "left": 6, "w": 6,
	"northwest": 7, "nw": 7,
}

var legacyCall = regexp.MustCompile(`^(move|bite|attack|carry)\(\s*(?:dir|direction)\s*=\s*"?([a-z]+)"?(?:\s*,\s*text\s*=\s*"([^"]*)")?\s*\)$`)

// Parse only executable actions. Queries are handled by the gateway.
// A misspelled verb must never enter the queue and block later commands.
func parse(raw string) (job, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 256 || strings.ContainsAny(raw, "\n\r\x00") {
		return job{}, false
	}
	t := job{Raw: raw, Count: 1}
	words := strings.Fields(strings.ToLower(raw))
	if matches := legacyCall.FindStringSubmatch(raw); matches != nil {
		words = matches[1:3]
		t.Text = matches[3]
	} else if len(words) == 1 {
		for _, verb := range []string{"move", "attack", "bite", "carry"} {
			if arg, ok := strings.CutPrefix(words[0], verb+"_"); ok {
				words = []string{verb, arg}
				break
			}
		}
	}
	t.Verb = words[0]
	args := words[1:]
	if len(args) > 0 {
		t.Item = args[0]
	}
	if t.Verb == "bite" {
		t.Verb = "attack"
	}
	location := func(parts []string) bool {
		if len(parts) != 2 {
			return false
		}
		x, errX := strconv.Atoi(parts[0])
		y, errY := strconv.Atoi(parts[1])
		t.Location = &Point{x, y}
		return errX == nil && errY == nil && t.Location.valid()
	}
	switch t.Verb {
	case "move", "attack", "carry":
		if t.Verb == "attack" && len(args) == 2 {
			ok := location(args)
			return t, ok
		}
		i, ok := compass[t.Item]
		if !ok || len(args) != 1 {
			return t, false
		}
		t.Heading = directions[i]
		return t, true
	case "goto", "interact", "dismantle", "contribute":
		ok := location(args)
		return t, ok
	case "gather":
		if len(args) < 1 || len(args) > 2 {
			return t, false
		}
		if t.Item == "tree" {
			t.Item = "wood"
		}
		if len(args) == 2 {
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 1 || n > 100 {
				return t, false
			}
			t.Count = n
		}
		return t, t.Item == "apple" || t.Item == "wood" || t.Item == "stone" || t.Item == "fiber"
	case "eat":
		return t, len(args) == 0 || (len(args) == 1 && t.Item == "apple")
	case "drink", "home", "store", "pause", "resume", "cancel":
		return t, len(args) == 0
	case "take", "drop":
		return t, len(args) == 1 && itemWeight[t.Item] > 0
	case "craft", "equip":
		return t, len(args) == 1 && (t.Item == "axe" || t.Item == "spear")
	case "build", "plan":
		if !isStructure(t.Item) || (t.Verb == "plan" && t.Item != "shelter" && t.Item != "workbench") {
			return t, false
		}
		ok := len(args) == 1 || location(args[1:])
		return t, ok
	case "auto":
		t.Count = 0
		production := t.Item == "wood" || t.Item == "apple"
		if len(args) == 2 && production {
			n, err := strconv.Atoi(args[1])
			t.Count = n
			return t, err == nil && n >= 1 && n <= 100
		}
		return t, len(args) == 1 && (production || t.Item == "off" || t.Item == "survive")
	case "remove":
		n, err := strconv.Atoi(t.Item)
		t.Count = n
		return t, len(args) == 1 && err == nil && n >= 0 && n < MaxActionQueueLength
	}
	return t, false
}

func event(e *entity, t job, ok bool, message string, target Point) Action {
	return Action{UnitID: e.ID, RequestID: t.RequestID, Action: t.Verb, X: e.Pos.X, Y: e.Pos.Y, TargetX: target.X, TargetY: target.Y, Success: ok, Text: t.Text, Message: message}
}

func (w *World) Enqueue(id, command, requestID string) (int, string) {
	e := w.Entities[id]
	if e == nil || e.Kind != "player" {
		return 0, "unit_not_found"
	}
	b := e.Body
	if requestID != "" && slices.Contains(b.Recent, requestID) {
		return len(b.Tasks), "duplicate_request"
	}
	t, ok := parse(command)
	if !ok || len(requestID) > 256 {
		return len(b.Tasks), "invalid_command"
	}
	t.RequestID = requestID
	accepted := func() (int, string) {
		if requestID != "" {
			if len(b.Recent) >= 128 {
				b.Recent = b.Recent[1:]
			}
			b.Recent = append(b.Recent, requestID)
		}
		return len(b.Tasks), "queued"
	}
	interrupt := func(i int) {
		if !b.Tasks[i].Automatic {
			w.Pending = append(w.Pending, event(e, b.Tasks[i], false, "canceled", e.Pos))
		}
		b.Tasks = append(b.Tasks[:i], b.Tasks[i+1:]...)
	}
	stopAutomatic := func() {
		if len(b.Tasks) > 0 && b.Tasks[0].Automatic {
			interrupt(0)
		}
	}
	var message string
	switch t.Verb {
	case "pause":
		b.Paused = true
		message = "paused"
	case "resume":
		b.Paused = false
		message = "resumed"
	case "cancel":
		for len(b.Tasks) > 0 {
			interrupt(0)
		}
		b.stopAuto()
		b.Paused = false
		message = "canceled"
	case "remove":
		if t.Count >= len(b.Tasks) {
			return len(b.Tasks), "invalid_command"
		}
		interrupt(t.Count)
		message = "removed"
	case "auto":
		stopAutomatic()
		b.stopAuto()
		b.Auto = t.Item
		if t.Count > 0 {
			n := t.Count
			b.Quota = &n
		}
		b.Paused = false
		e.ReadyAt = 0
		message = "auto"
	default:
		stopAutomatic()
		if len(b.Tasks) >= MaxActionQueueLength {
			return len(b.Tasks), "queue_full"
		}
		b.Tasks = append(b.Tasks, t)
		return accepted()
	}
	// Emit control acknowledgements on the next world step, even if that step
	// only advances time while all work is paused.
	w.Pending = append(w.Pending, event(e, t, true, message, e.Pos))
	return accepted()
}
