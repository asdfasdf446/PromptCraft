package game

type hit struct {
	victim *entity
	amount int
	cause  string
}

func (w *World) reach(e *entity, from, to Point) bool {
	distance := from.distance(to)
	if distance == 1 {
		return true
	}
	if distance != 2 || e.Body.Equipment != "spear" {
		return false
	}
	mid := Point{(to.X + from.X) / 2, (to.Y + from.Y) / 2}
	return w.free(mid) || mid == e.Pos
}

// Wind-up is spent as a timed job. Validate the target again on impact,
// after all movement, so a player can dodge or run from a charging wolf.
func (w *World) strike(e *entity, t *job) (hit, string) {
	victim := w.at(t.Target)
	if victim == nil || victim.ID != t.Object || victim == e || victim.Body == nil {
		return hit{}, "no_target"
	}
	if !w.reach(e, e.Pos, t.Target) {
		return hit{}, "out_of_range"
	}
	if e.Kind == "wolf" {
		e.ReadyAt = w.Tick + 10
		return hit{victim, 5, "wolf"}, ""
	}
	if victim.Kind == "player" && victim.Body.ProtectedUntil > w.Tick {
		return hit{}, "protected"
	}
	if e.Body.Stamina < 5 {
		return hit{}, "exhausted"
	}
	e.Body.Stamina -= 5
	amount := 8
	switch e.Body.Equipment {
	case "axe":
		amount = 14
	case "spear":
		amount = 18
	}
	return hit{victim, amount, "combat"}, ""
}

func (w *World) kill(e *entity, cause string) {
	w.Deaths = append(w.Deaths, Death{UnitID: e.ID, Kind: e.Kind, GridX: e.Pos.X, GridY: e.Pos.Y, Cause: cause})
	for _, t := range e.Body.Tasks {
		w.Actions = append(w.Actions, event(e, t, false, "dead", e.Pos))
	}
	w.Remove(e.ID)
	if len(e.Inventory) > 0 {
		w.addObject("drop", e.Pos, "").Inventory = e.Inventory
	}
	if e.Kind == "wolf" {
		w.Growth = append(w.Growth, growth{w.Tick + 600*TickRate, *e.Body.Home, "wolf"})
	}
}
