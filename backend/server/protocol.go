package server

import (
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"promptcraft/backend/game"
)

type frame struct {
	Type string `json:"type"`
	Seq  int64  `json:"seq"`
	game.View
	Removed []string `json:"removed,omitempty"`
}

func (c *client) publish(full bool) {
	current := c.world.View(c.unit)
	if full {
		current.Actions = nil
		current.Deaths = nil
	}
	update := frame{Type: "snapshot", Seq: c.seq + 1, View: current}
	if !full && !c.legacy {
		update.Type = "delta"
		if slices.Equal(c.previous.Tiles, current.Tiles) {
			update.Tiles = nil
		}
		old := make(map[string]*game.Unit, len(c.previous.Units))
		for i := range c.previous.Units {
			u := &c.previous.Units[i]
			old[u.ID] = u
		}
		update.Units = nil
		for i := range current.Units {
			u := &current.Units[i]
			if !reflect.DeepEqual(old[u.ID], u) {
				update.Units = append(update.Units, *u)
			}
			delete(old, u.ID)
		}
		for id := range old {
			update.Removed = append(update.Removed, id)
		}
		if len(update.Actions)+len(update.Deaths)+len(update.Removed)+len(update.Units)+len(update.Tiles) == 0 && current.Tick-c.previous.Tick < game.TickRate {
			return
		}
	}
	if c.legacy && !full && len(current.Actions)+len(current.Deaths) == 0 && current.Tick-c.previous.Tick < game.TickRate && reflect.DeepEqual(c.previous.Units, current.Units) {
		return
	}
	c.seq++
	c.previous = current
	c.send(update)
}

func (c *client) start(model string) {
	if model != "" && !game.ValidModel(model) {
		c.fail("invalid_model")
		return
	}
	id := uuid.NewString()
	if err := c.world.Spawn(id, c.uid, c.role, c.name, model); err != nil {
		c.fail("spawn_failed")
		return
	}
	c.unit = id
	c.ready()
}
func (c *client) ready() {
	c.world.SetOnline(c.unit, true)
	c.send(map[string]string{"type": "auth_ok", "unit_id": c.unit})
	c.publish(true)
}

func (c *client) command(req request) {
	if req.RequestID == "" {
		req.RequestID = uuid.NewString()
	}
	command := strings.TrimSpace(req.Command)
	count := 0
	code := "invalid_command"
	switch {
	case c.budget < 0:
		code = "rate_limited"
	case c.unit == "":
		code = "unit_not_found"
	case req.UnitID != "" && req.UnitID != c.unit:
		code = "unit_mismatch"
	case len(req.RequestID) > 128 || len(req.Command) > 512:
		code = "malformed_message"
	case command == "query_state" || command == "query_world":
		if c.queries <= 0 {
			code = "rate_limited"
			break
		}
		c.queries--
		v := c.world.View(c.unit)
		v.Actions = nil
		v.Deaths = nil
		if command == "query_world" {
			c.send(map[string]any{"type": "query_world_result", "request_id": req.RequestID, "world": v})
			return
		}
		for _, unit := range v.Units {
			if unit.ID == c.unit {
				result := map[string]any{"type": "query_result", "request_id": req.RequestID, "unit": unit, "tick": v.Tick}
				if c.legacy {
					result["id"], result["hp"], result["satiety"] = unit.ID, unit.HP, unit.Satiety
					result["grid_x"], result["grid_y"], result["stack_level"], result["online"] = unit.GridX, unit.GridY, unit.StackLevel, unit.Online
				}
				c.send(result)
				return
			}
		}
		code = "unit_not_found"
	case c.paused:
		code = "practice_paused"
	default:
		count, code = c.world.Enqueue(c.unit, command, req.RequestID)
	}
	status := "rejected"
	if code == "queued" {
		status = "accepted"
	}
	c.send(map[string]any{"type": "command_result", "request_id": req.RequestID, "unit_id": c.unit, "command": command, "tick": c.world.Tick, "code": code, "message": code, "status": status, "queue_length": count, "queue_limit": game.MaxActionQueueLength})
}

func (c *client) handle(req request) {
	switch req.Type {
	case "query_world", "query_state":
		req.Command = req.Type
		c.command(req)
	case "command":
		c.command(req)
	case "create_character":
		if c.unit != "" {
			c.fail("character_exists")
			return
		}
		c.start(req.Model)
	case "sync":
		if c.unit == "" {
			c.fail("unit_not_found")
			return
		}
		if c.queries <= 0 {
			c.fail("rate_limited")
			return
		}
		c.queries--
		c.publish(true)
	default:
		c.fail("malformed_message")
	}
}
