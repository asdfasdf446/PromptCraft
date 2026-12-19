package game

import "math/rand/v2"

// Every actor makes a decision against the same world. A fixed seed and tick
// break ties independently of network arrival order and map iteration.
func (w *World) Step() {
	w.Tick++
	w.Actions, w.Pending = w.Pending, nil
	w.Deaths = nil
	if w.Tick%TickRate == 0 {
		w.regrow()
	}

	var moves, effects []*entity
	for _, e := range w.actors {
		b := e.Body
		if b.Paused {
			continue
		}
		if e.Kind == "player" && w.Tick%5 == 0 && (b.Auto != "off" || !b.Online) && w.closest(e, "wolf", 3) != nil {
			if len(b.Tasks) == 1 && b.Tasks[0].Automatic && b.Tasks[0].Verb != "move" {
				b.Tasks = nil
			}
			e.ReadyAt = w.Tick
		}
		if len(b.Tasks) == 0 && w.Tick >= e.ReadyAt {
			if e.Kind == "wolf" {
				w.wolf(e)
			} else if b.Auto != "off" || (!b.Online && b.Role == "user") {
				w.autopilot(e)
			}
		}
		if len(b.Tasks) == 0 {
			continue
		}
		t := &b.Tasks[0]
		if !t.Planned {
			if reason := w.plan(e, t); reason != "" {
				w.finish(e, false, reason)
				continue
			}
			t.Planned = true
		}
		if t.Duration == 0 {
			t.Duration = w.duration(e, t)
		}
		t.Elapsed++
		if t.Elapsed < t.Duration {
			continue
		}
		if len(t.Route) > 0 {
			moves = append(moves, e)
		} else {
			effects = append(effects, e)
		}
	}

	rng := rand.New(rand.NewPCG(uint64(w.Seed), uint64(w.Tick)))
	rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })
	rng.Shuffle(len(effects), func(i, j int) { effects[i], effects[j] = effects[j], effects[i] })
	if len(moves) > 0 {
		w.resolveMoves(moves)
	}
	if len(effects) > 0 {
		w.resolveEffects(effects)
	}
	// Completed meals and drinks take effect before natural needs this tick.
	if w.Tick%TickRate == 0 {
		w.survival()
	}
}

func walkDuration(from, to Point) int {
	if from.X != to.X && from.Y != to.Y {
		return 7
	}
	return 5
}

// Estimate a single action cycle. Subsequent harvests are not yet planned.
func (w *World) remaining(e *entity, t job) int {
	if !t.Planned {
		return 0
	}
	ticks := -t.Elapsed
	from := e.Pos
	for _, p := range t.Route {
		ticks += walkDuration(from, p)
		from = p
	}
	if len(t.Route) == 0 && t.Duration > 0 {
		return t.Duration - t.Elapsed
	}
	if t.Effect != "" && e.Pos.distance(t.Target) <= Sight {
		t.Route = nil
		ticks += w.duration(e, &t)
	}
	return ticks
}
func (w *World) duration(e *entity, t *job) int {
	if len(t.Route) > 0 {
		return walkDuration(e.Pos, t.Route[0])
	}
	switch t.Effect {
	case "gather":
		if obj := w.at(t.Target); obj != nil {
			switch obj.Kind {
			case "tree":
				if e.Body.Equipment == "axe" {
					return 40
				}
				return 80
			case "apple":
				return 30
			}
		}
	case "attack", "drink":
		return 10
	case "eat", "rest", "farm":
		return 20
	case "craft":
		for _, d := range directions {
			p := e.Pos.add(d)
			if p.valid() {
				if obj := w.at(p); obj != nil && obj.Kind == "workbench" && len(obj.Needed) == 0 {
					return 10
				}
			}
		}
		return 20
	case "build", "plan", "contribute", "dismantle":
		return 40
	case "":
		return 1
	}
	return 5
}

func (w *World) finish(e *entity, ok bool, message string) {
	b := e.Body
	t := b.Tasks[0]
	if !ok && t.Automatic {
		e.ReadyAt = w.Tick + 5*TickRate
	}
	w.Actions = append(w.Actions, event(e, t, ok, message, t.Target))
	b.Tasks = b.Tasks[1:]
}

// Resolve a chain of moves atomically. First claim per destination wins.
// A path ending at an empty cell or a cycle (including a swap) succeeds.
// If the last participant cannot move, nobody can step onto their cell.
func (w *World) resolveMoves(moves []*entity) {
	claimed := make(map[Point]bool, len(moves))
	moving := make(map[*entity]bool, len(moves))
	for _, e := range moves {
		p := e.Body.Tasks[0].Route[0]
		if !claimed[p] && w.dry(p) && e.Pos.distance(p) == 1 && w.diagonalOpen(e, e.Pos, p) && (e.Kind != "player" || e.Body.Stamina >= 1) {
			claimed[p] = true
			moving[e] = true
		}
	}
	seen := map[*entity]bool{}
	var canMove func(*entity) bool
	canMove = func(e *entity) bool {
		if !moving[e] || seen[e] {
			return moving[e]
		}
		seen[e] = true
		other := w.at(e.Body.Tasks[0].Route[0])
		moving[e] = other == nil || canMove(other)
		return moving[e]
	}
	for _, e := range moves {
		canMove(e)
	}
	for _, e := range moves {
		if moving[e] {
			w.grid[e.Pos.Y][e.Pos.X] = nil
		}
	}
	for _, e := range moves {
		b := e.Body
		t := &b.Tasks[0]
		if !moving[e] {
			if e.Kind == "player" && b.Stamina < 1 {
				w.finish(e, false, "exhausted")
				continue
			}
			if t.Verb != "move" && t.Retries < 2 {
				t.Retries++
				t.Planned = false
				t.Duration, t.Elapsed = 0, 0
				continue
			}
			w.finish(e, false, "blocked")
			continue
		}
		p := t.Route[0]
		if t.Verb == "move" {
			w.finish(e, true, "moved")
		} else {
			w.Actions = append(w.Actions, event(e, job{Verb: "move"}, true, "moved", p))
			t.Route = t.Route[1:]
			t.Duration, t.Elapsed = 0, 0
		}
		e.Pos = p
		w.grid[p.Y][p.X] = e
		if e.Kind == "player" {
			b.Stamina--
			b.mark("move")
			w.discover(e)
		}
		if t.Verb != "move" && len(t.Route) == 0 && t.Effect == "" {
			w.finish(e, true, "arrived")
		}
	}
}

func (w *World) resolveEffects(effects []*entity) {
	var damage []hit
	for _, e := range effects {
		t := &e.Body.Tasks[0]
		var msg, reason string
		switch t.Effect {
		case "":
			msg = "arrived"
		case "attack":
			var h hit
			h, reason = w.strike(e, t)
			if reason == "" {
				damage = append(damage, h)
				msg = "hit"
			}
		default:
			msg, reason = w.apply(e, t)
		}
		if reason != "" {
			w.finish(e, false, reason)
			continue
		}
		if t.Verb == "gather" && t.Count > 0 {
			// Credit each harvest immediately, but only the final result settles
			// the request. Replan the next cycle from this new position.
			a := event(e, *t, true, msg, t.Target)
			a.RequestID = ""
			w.Actions = append(w.Actions, a)
			t.Planned = false
			t.Retries, t.Duration, t.Elapsed = 0, 0, 0
			continue
		}
		w.finish(e, true, msg)
	}
	for _, h := range damage {
		h.victim.HP -= h.amount
	}
	for _, h := range damage {
		if h.victim.HP <= 0 && w.Entities[h.victim.ID] != nil {
			w.kill(h.victim, h.cause)
		}
	}
}

func (w *World) regrow() {
	pending := w.Growth[:0]
	for _, g := range w.Growth {
		if w.Tick < g.At {
			pending = append(pending, g)
			continue
		}
		if w.free(g.Pos) {
			w.addObject(g.Kind, g.Pos, "")
		} else {
			g.At = w.Tick + 10*TickRate
			pending = append(pending, g)
		}
	}
	w.Growth = pending
}

func (w *World) survival() {
	// Natural depletion runs independently of frame rate and task activity.
	// At full health with tutorial supplies, thirst is fatal after ~85 minutes,
	// hunger alone after ~174 minutes. Each day lasts 48 minutes.
	for i := len(w.actors) - 1; i >= 0; i-- {
		e := w.actors[i]
		if e.Kind != "player" {
			continue
		}
		b := e.Body
		b.Stamina = min(100, b.Stamina+2)
		if w.Tick%(45*TickRate) == 0 {
			b.Satiety = max(0, b.Satiety-1)
		}
		if w.Tick%(35*TickRate) == 0 {
			b.Water = max(0, b.Water-1)
		}
		cause := ""
		switch {
		case b.Water == 0 && w.Tick%(30*TickRate) == 0:
			cause = "thirst"
		case b.Satiety == 0 && w.Tick%(75*TickRate) == 0:
			cause = "hunger"
		case b.Water >= 40 && b.Satiety >= 40 && w.Tick%(20*TickRate) == 0:
			e.HP = min(MaxHP, e.HP+1)
		}
		if cause != "" {
			e.HP--
			if e.HP <= 0 {
				w.kill(e, cause)
			}
		}
	}
}
