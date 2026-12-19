package game

import "slices"

// Only permit navigation on terrain the character has observed. Beyond the
// current view the planner cannot discover newly erected obstacles.
func (w *World) passable(e *entity, p Point) bool {
	if !p.valid() || (e.Kind == "player" && e.Body.Known[p.Y]&(1<<p.X) == 0) || !w.dry(p) {
		return false
	}
	return p.distance(e.Pos) > Sight || w.at(p) == nil || p == e.Pos
}
func (w *World) diagonalOpen(e *entity, from, to Point) bool {
	return from.X == to.X || from.Y == to.Y || (w.passable(e, Point{from.X, to.Y}) && w.passable(e, Point{to.X, from.Y}))
}

// Search standing positions, never through a resource. The predicate returns
// the corresponding interaction cell (which can be occupied or water).
func (w *World) route(e *entity, t *job, goal func(Point) (Point, bool)) bool {
	var seen [GridSize][GridSize]bool
	var prior [GridSize][GridSize]Point
	q := []Point{e.Pos}
	seen[e.Pos.Y][e.Pos.X] = true
	for len(q) > 0 {
		p := q[0]
		q = q[1:]
		if dest, ok := goal(p); ok {
			t.Target = dest
			t.Route = nil
			for p != e.Pos {
				t.Route = append(t.Route, p)
				p = prior[p.Y][p.X]
			}
			slices.Reverse(t.Route)
			return true
		}
		for _, d := range directions {
			next := p.add(d)
			if !next.valid() || seen[next.Y][next.X] || !w.passable(e, next) || !w.diagonalOpen(e, p, next) {
				continue
			}
			seen[next.Y][next.X] = true
			prior[next.Y][next.X] = p
			q = append(q, next)
		}
	}
	return false
}
func (w *World) adjacent(e *entity, t *job, target Point) bool {
	return w.route(e, t, func(p Point) (Point, bool) { return target, p.distance(target) == 1 })
}
func (w *World) nearest(e *entity, t *job, match func(Point) bool) bool {
	return w.route(e, t, func(p Point) (Point, bool) {
		for _, d := range directions {
			n := p.add(d)
			if n.valid() && n.distance(e.Pos) <= Sight && match(n) {
				return n, true
			}
		}
		return Point{}, false
	})
}
func (w *World) exitAfter(e *entity, site Point) bool {
	for _, i := range []int{0, 2, 4, 6} {
		p := e.Pos.add(directions[i])
		if p != site && w.free(p) {
			return true
		}
	}
	return false
}
func (w *World) placement(e *entity) (Point, bool) {
	for _, d := range directions {
		p := e.Pos.add(d)
		if w.free(p) && w.exitAfter(e, p) {
			return p, true
		}
	}
	return Point{}, false
}
func isResource(kind string) bool {
	return kind == "tree" || kind == "apple" || kind == "stone" || kind == "fiber" || kind == "wood"
}
func (w *World) plan(e *entity, t *job) string {
	t.Target = e.Pos
	t.Effect = t.Verb
	t.Object = ""
	t.Route = nil
	if t.Location != nil && t.Location.distance(e.Pos) > Sight {
		return "out_of_range"
	}
	switch t.Verb {
	case "move":
		p := e.Pos.add(t.Heading)
		if !w.dry(p) || !w.diagonalOpen(e, e.Pos, p) {
			return "blocked"
		}
		t.Route = []Point{p}
		t.Target = p
		t.Effect = ""
	case "goto":
		t.Effect = ""
		if !w.route(e, t, func(p Point) (Point, bool) { return p, p == *t.Location }) {
			return "no_path"
		}
	case "home":
		if e.Body.Home == nil {
			return "no_target"
		}
		t.Effect = ""
		if !w.adjacent(e, t, *e.Body.Home) {
			return "no_path"
		}
	case "interact", "attack", "carry", "dismantle", "contribute":
		p := e.Pos.add(t.Heading)
		if t.Location != nil {
			p = *t.Location
		}
		if !p.valid() {
			return "out_of_range"
		}
		obj := w.at(p)
		switch {
		case t.Verb == "contribute":
			if obj == nil || len(obj.Needed) == 0 {
				return "no_target"
			}
			if !canContribute(e, obj.Needed) {
				return "missing_materials"
			}
		case t.Verb == "dismantle":
			if obj == nil || !isStructure(obj.Kind) {
				return "no_target"
			}
			if obj.Owner != e.Owner {
				return "private"
			}
		case t.Verb == "attack":
			t.Effect = "attack"
			if obj == nil || (obj.Kind != "wolf" && obj.Kind != "player") || obj == e {
				return "no_target"
			}
		case t.Verb == "carry":
			if obj == nil || (!isResource(obj.Kind) && obj.Kind != "drop") {
				return "no_target"
			}
			t.Effect = "gather"
			if obj.Kind == "drop" {
				t.Effect = "pickup"
			}
		case !w.dry(p):
			t.Effect = "drink"
		case obj == nil:
			t.Effect = ""
			if !w.route(e, t, func(q Point) (Point, bool) { return q, q == p }) {
				return "no_path"
			}
			return ""
		case len(obj.Needed) > 0:
			return "not_ready"
		case obj.Kind == "wolf":
			t.Effect = "attack"
		case obj.Kind == "player":
			return "no_target"
		case isResource(obj.Kind):
			t.Effect = "gather"
		case obj.Kind == "drop":
			t.Effect = "pickup"
		case obj.Kind == "chest":
			t.Effect = "store"
		case obj.Kind == "farm":
			t.Effect = "farm"
		default:
			t.Effect = "rest"
		}
		if t.Effect == "attack" {
			if obj.Kind == "player" {
				e.Body.ProtectedUntil = 0
			}
			if !w.route(e, t, func(from Point) (Point, bool) { return p, w.reach(e, from, p) }) {
				return "no_path"
			}
		} else if !w.adjacent(e, t, p) {
			return "no_path"
		}
		if obj != nil {
			t.Object = obj.ID
		}
	case "gather":
		if !w.nearest(e, t, func(p Point) bool {
			obj := w.at(p)
			return obj != nil && (obj.Kind == t.Item || (obj.Kind == "tree" && t.Item == "wood"))
		}) {
			return "no_target"
		}
		t.Object = w.at(t.Target).ID
	case "drink":
		// A known shore is safe to remember outside the current view, since
		// water is static. Actor and resource locations remain visibility-bound.
		if !w.route(e, t, func(p Point) (Point, bool) {
			for _, d := range directions {
				n := p.add(d)
				if n.valid() && e.Body.Known[n.Y]&(1<<n.X) != 0 && !w.dry(n) {
					return n, true
				}
			}
			return Point{}, false
		}) {
			return "no_target"
		}
	case "build", "plan":
		if !canStart(e, t) {
			return "missing_materials"
		}
		if t.Location == nil {
			p, ok := w.placement(e)
			if !ok {
				return "no_space"
			}
			t.Target = p
		} else {
			if !w.free(*t.Location) {
				return "blocked"
			}
			if !w.adjacent(e, t, *t.Location) {
				return "no_path"
			}
		}
	case "store", "take":
		if !w.nearest(e, t, func(p Point) bool {
			obj := w.at(p)
			return obj != nil && obj.Kind == "chest" && obj.Owner == e.Owner
		}) {
			if e.Body.Chest == nil {
				return "no_target"
			}
			if !w.adjacent(e, t, *e.Body.Chest) {
				return "no_path"
			}
		}
		if t.Target.distance(e.Pos) <= Sight {
			obj := w.at(t.Target)
			if obj == nil || obj.Kind != "chest" || obj.Owner != e.Owner {
				return "no_target"
			}
			t.Object = obj.ID
		}
	}
	return ""
}
