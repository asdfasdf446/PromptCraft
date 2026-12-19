package game

// The controller emits ordinary jobs and uses the same travel, duration,
// capacity and arbitration code as a connected player.
func automatic(e *entity, command string) {
	t, ok := parse(command)
	if ok {
		t.Automatic = true
		e.Body.Tasks = []job{t}
	}
}

func (b *actor) stopAuto() {
	b.Auto = "off"
	b.Quota = nil
	b.Delivery = false
}

func (w *World) autopilot(e *entity) {
	b := e.Body
	if threat := w.closest(e, "wolf", 4); threat != nil {
		d := w.steer(e, threat.Pos, true)
		if d != (Point{}) {
			walk(e, d)
			return
		}
	}
	if b.Stamina < 12 {
		e.ReadyAt = w.Tick + 4*TickRate
		return
	}
	// A finite order settles only after returning its last haul. Automatic
	// meals and manually gathered items never reduce its remaining target.
	if b.Quota != nil {
		if b.Chest != nil && cargoCount(e) > 0 && (b.Delivery || room(e, b.Auto) == 0) {
			automatic(e, "store")
			return
		}
		if *b.Quota == 0 || room(e, b.Auto) == 0 {
			b.stopAuto()
			return
		}
	}
	switch {
	case b.Water <= 60:
		automatic(e, "drink")
	case b.Satiety <= 65 && e.Inventory["apple"] > 0:
		automatic(e, "eat")
	case b.Satiety <= 65 && room(e, "apple") > 0:
		automatic(e, "gather apple")
	case b.Chest != nil && cargoCount(e) > 0 && (b.Delivery || room(e, "apple") == 0):
		automatic(e, "store")
	case b.Satiety <= 65 && cargoCount(e) > 0:
		for _, item := range cargo {
			if e.Inventory[item] > 0 {
				automatic(e, "drop "+item)
				break
			}
		}
	case b.Home != nil && b.Quota == nil && (w.night() || b.Auto == "off"):
		if b.Home.distance(e.Pos) > 1 {
			automatic(e, "home")
		}
	case b.Auto == "wood" || b.Auto == "apple":
		if room(e, b.Auto) > 0 {
			automatic(e, "gather "+b.Auto)
			b.Tasks[0].Production = true
		}
	}
	if len(b.Tasks) == 0 {
		e.ReadyAt = w.Tick + TickRate
	}
}
func (w *World) night() bool {
	hour := (8 + w.Tick/(120*TickRate)) % 24
	return hour >= 20 || hour < 6
}

func (w *World) closest(e *entity, kind string, radius int) *entity {
	var result *entity
	for _, other := range w.actors {
		if other.Kind != kind {
			continue
		}
		if d := e.Pos.distance(other.Pos); d <= radius {
			result = other
			radius = d - 1
		}
	}
	return result
}

func (w *World) steer(e *entity, target Point, flee bool) Point {
	score := func(p Point) int {
		dx, dy := p.X-target.X, p.Y-target.Y
		n := dx*dx + dy*dy
		if flee {
			return -n
		}
		return n
	}
	var best Point
	val := score(e.Pos)
	for _, d := range directions {
		p := e.Pos.add(d)
		if w.free(p) && w.diagonalOpen(e, e.Pos, p) && score(p) < val {
			best = d
			val = score(p)
		}
	}
	return best
}
func walk(e *entity, d Point) {
	if e.Kind == "player" {
		automatic(e, "move "+headingName(d))
		return
	}
	e.Body.Tasks = []job{{Raw: "move " + headingName(d), Verb: "move", Heading: d, Automatic: true}}
}
func headingName(d Point) string {
	for i, delta := range directions {
		if d == delta {
			return []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest"}[i]
		}
	}
	return ""
}

func (w *World) wolf(e *entity) {
	b := e.Body
	home := *b.Home
	e.ReadyAt = w.Tick + TickRate
	if e.Pos.distance(home) < 8 {
		if prey := w.closest(e, "player", 5); prey != nil {
			if e.Pos.distance(prey.Pos) == 1 {
				b.Tasks = []job{{Verb: "attack", Automatic: true, Heading: Point{prey.Pos.X - e.Pos.X, prey.Pos.Y - e.Pos.Y}}}
				return
			}
			if d := w.steer(e, prey.Pos, false); d != (Point{}) {
				walk(e, d)
				return
			}
		}
	}
	if e.Pos.distance(home) > 2 {
		if d := w.steer(e, home, false); d != (Point{}) {
			walk(e, d)
		}
		return
	}
	// Alternate steps around the den. Local obstacles can interrupt a patrol.
	d := directions[(w.Tick/TickRate+int64(home.X+home.Y))%8]
	if p := e.Pos.add(d); w.free(p) && w.diagonalOpen(e, e.Pos, p) {
		walk(e, d)
	}
}
