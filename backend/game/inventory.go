package game

import "maps"

// Only half-unit weights are used, so capacities are exactly representable.
var itemWeight = map[string]float64{
	"wood": 1, "stone": 1, "fiber": 0.5, "apple": 0.5, "axe": 2, "spear": 2,
}
var recipes = map[string]map[string]int{
	"axe":       {"wood": 2, "stone": 1, "fiber": 1},
	"spear":     {"wood": 2, "stone": 1},
	"campfire":  {"wood": 3, "stone": 2},
	"chest":     {"wood": 4},
	"shelter":   {"wood": 6, "fiber": 2},
	"workbench": {"wood": 4, "stone": 2},
	"farm":      {"wood": 3, "fiber": 1},
}

func isStructure(item string) bool { return recipes[item] != nil && item != "axe" && item != "spear" }
func weight(items map[string]int) float64 {
	var total float64
	for k, v := range items {
		total += itemWeight[k] * float64(v)
	}
	return total
}
func room(e *entity, item string) int {
	return int((CarryLimit - weight(e.Inventory)) / itemWeight[item])
}
func hasMaterials(e *entity, cost map[string]int) bool {
	for k, n := range cost {
		if e.Inventory[k] < n {
			return false
		}
	}
	return true
}
func consume(e *entity, item string, n int) {
	e.Inventory[item] -= n
	if e.Inventory[item] == 0 {
		delete(e.Inventory, item)
		if e.Kind == "player" && e.Body.Equipment == item {
			e.Body.Equipment = ""
		}
	}
}
func spend(e *entity, item string) {
	for k, n := range recipes[item] {
		consume(e, k, n)
	}
}
func transfer(from, to *entity, item string, n int) {
	consume(from, item, n)
	to.Inventory[item] += n
}

func (e *entity) collect(item string, n int) {
	e.Inventory[item] += n
	if item == "apple" {
		e.Body.Apples = min(3, e.Body.Apples+n)
		if e.Body.Apples < 3 {
			return
		}
	}
	e.Body.mark("gather_" + item)
}

func (w *World) gather(e, obj *entity, t *job) (string, string) {
	if obj == nil || !isResource(obj.Kind) {
		return "", "no_target"
	}
	item, n := obj.Kind, 1
	switch item {
	case "tree":
		item = "wood"
		n = 3
	case "stone", "fiber":
		n = 2
	}
	if obj.Stock > 0 {
		n = obj.Stock
	}
	available := n
	n = min(n, room(e, item))
	if t.Production && e.Body.Quota != nil {
		n = min(n, *e.Body.Quota)
	}
	if n <= 0 {
		return "", "full"
	}
	e.collect(item, n)
	if t.Production {
		b := e.Body
		b.Delivery = true
		if b.Quota != nil {
			*b.Quota -= n
			if b.Chest == nil && (*b.Quota == 0 || room(e, item) == 0) {
				b.stopAuto()
			}
		}
	}
	t.Count -= n
	if n < available {
		obj.Stock = available - n
		return "gathered", ""
	}
	w.Remove(obj.ID)
	w.Growth = append(w.Growth, growth{w.Tick + 180*TickRate, obj.Pos, obj.Kind})
	return "gathered", ""
}

func canContribute(e *entity, needed map[string]int) bool {
	for item := range needed {
		if e.Inventory[item] > 0 {
			return true
		}
	}
	return false
}
func canStart(e *entity, t *job) bool {
	if t.Verb == "plan" {
		return canContribute(e, recipes[t.Item])
	}
	return hasMaterials(e, recipes[t.Item])
}

// Costs and ownership are checked at commit time. Concurrent contributions
// consume only what the previous contributor has not already supplied.
func (w *World) contribute(e, site *entity, initial bool) (string, string) {
	if site == nil || len(site.Needed) == 0 {
		return "", "no_target"
	}
	if !canContribute(e, site.Needed) {
		return "", "missing_materials"
	}
	for item, due := range site.Needed {
		n := min(e.Inventory[item], due)
		if n == 0 {
			continue
		}
		consume(e, item, n)
		site.Needed[item] -= n
		if site.Needed[item] == 0 {
			delete(site.Needed, item)
		}
	}
	if len(site.Needed) > 0 {
		if initial {
			return "planned", ""
		}
		return "contributed", ""
	}
	site.Needed = nil
	if owner := w.Entities[w.FindPlayer(site.Owner)]; owner != nil {
		p := site.Pos
		if owner.Body.Home == nil || site.Kind == "shelter" {
			owner.Body.Home = &p
		}
		if site.Kind == "chest" {
			owner.Body.Chest = &p
		}
		owner.Body.mark("build_" + site.Kind)
	}
	return "built", ""
}
func (w *World) build(e *entity, t *job) (string, string) {
	if !w.free(t.Target) {
		return "", "blocked"
	}
	if !canStart(e, t) {
		return "", "missing_materials"
	}
	// Keep an exit open, including after the diagonal corner rule.
	if !w.exitAfter(e, t.Target) {
		return "", "no_space"
	}
	site := w.addObject(t.Item, t.Target, e.Owner)
	site.Needed = maps.Clone(recipes[t.Item])
	return w.contribute(e, site, true)
}

func (w *World) dismantle(e, obj *entity) (string, string) {
	if obj == nil || !isStructure(obj.Kind) {
		return "", "no_target"
	}
	if obj.Owner != e.Owner {
		return "", "private"
	}
	if len(obj.Inventory) > 0 {
		return "", "full"
	}
	if len(obj.Needed) > 0 {
		w.Remove(obj.ID)
		return "dismantled", ""
	}
	refund := map[string]int{}
	for k, n := range recipes[obj.Kind] {
		refund[k] = (n + 1) / 2
	}
	if weight(refund)+weight(e.Inventory) > CarryLimit {
		return "", "full"
	}
	for k, n := range refund {
		e.Inventory[k] += n
	}
	b := e.Body
	if b.Home != nil && *b.Home == obj.Pos {
		b.Home = nil
	}
	if b.Chest != nil && *b.Chest == obj.Pos {
		b.Chest = nil
	}
	w.Remove(obj.ID)
	return "dismantled", ""
}

var cargo = []string{"wood", "stone", "fiber", "apple"}

func cargoCount(e *entity) int {
	var count int
	for _, item := range cargo {
		count += e.Inventory[item]
	}
	return count
}

// Productive effects are committed atomically after movement resolution.
// The target identity must still match even if the same cell is reused.
func (w *World) apply(e *entity, t *job) (string, string) {
	p := t.Target
	obj := w.at(p)
	if e.Pos.distance(p) > 1 {
		return "", "out_of_range"
	}
	if t.Object != "" && (obj == nil || obj.ID != t.Object) {
		return "", "no_target"
	}
	b := e.Body
	switch t.Effect {
	case "gather":
		return w.gather(e, obj, t)
	case "pickup":
		if obj == nil || obj.Kind != "drop" {
			return "", "no_target"
		}
		any := false
		for _, k := range []string{"axe", "spear", "apple", "wood", "stone", "fiber"} {
			if n := min(obj.Inventory[k], room(e, k)); n > 0 {
				transfer(obj, e, k, n)
				any = true
			}
		}
		if !any {
			return "", "full"
		}
		if len(obj.Inventory) == 0 {
			w.Remove(obj.ID)
		}
		return "gathered", ""
	case "eat":
		if e.Inventory["apple"] == 0 {
			return "", "missing_item"
		}
		consume(e, "apple", 1)
		b.Satiety = min(100, b.Satiety+35)
		b.mark("eat")
		return "ate", ""
	case "drink":
		if w.dry(p) {
			return "", "no_target"
		}
		b.Water = min(100, b.Water+30)
		b.mark("drink")
		return "drank", ""
	case "craft":
		if !hasMaterials(e, recipes[t.Item]) {
			return "", "missing_materials"
		}
		spend(e, t.Item)
		e.Inventory[t.Item]++
		b.Equipment = t.Item
		b.mark("craft_" + t.Item)
		return "crafted", ""
	case "equip":
		if e.Inventory[t.Item] == 0 {
			return "", "missing_item"
		}
		b.Equipment = t.Item
		return "equipped", ""
	case "build", "plan":
		return w.build(e, t)
	case "contribute":
		return w.contribute(e, obj, false)
	case "dismantle":
		return w.dismantle(e, obj)
	case "store", "take":
		if obj == nil || obj.Kind != "chest" {
			return "", "no_target"
		}
		if obj.Owner != e.Owner {
			return "", "private"
		}
		b.Chest = &p
		if t.Effect == "take" {
			if obj.Inventory[t.Item] == 0 {
				return "", "empty"
			}
			if room(e, t.Item) < 1 {
				return "", "full"
			}
			transfer(obj, e, t.Item, 1)
			return "taken", ""
		}
		if cargoCount(e) == 0 {
			return "", "empty"
		}
		for _, item := range cargo {
			if n := e.Inventory[item]; n > 0 {
				transfer(e, obj, item, n)
			}
		}
		if t.Automatic && b.Delivery {
			b.mark("auto_store")
		}
		b.Delivery = false
		if b.Quota != nil && *b.Quota == 0 {
			b.stopAuto()
		}
		return "stored", ""
	case "drop":
		if e.Inventory[t.Item] == 0 {
			return "", "missing_item"
		}
		pos, ok := w.placement(e)
		if !ok {
			return "", "no_space"
		}
		t.Target = pos
		transfer(e, w.addObject("drop", pos, ""), t.Item, 1)
		return "dropped", ""
	case "rest":
		if obj == nil {
			return "", "no_target"
		}
		if obj.Kind == "shelter" && obj.Owner == e.Owner {
			b.Home = &p
		}
		if obj.Kind == "campfire" || obj.Kind == "shelter" {
			e.HP = min(MaxHP, e.HP+15)
		}
		b.Stamina = 100
		return "rested", ""
	case "farm":
		if obj == nil || obj.Kind != "farm" {
			return "", "no_target"
		}
		if obj.Owner != e.Owner {
			return "", "private"
		}
		if obj.ReadyAt > w.Tick {
			return "", "not_ready"
		}
		if room(e, "apple") < 3 {
			return "", "full"
		}
		obj.ReadyAt = w.Tick + 300*TickRate
		e.collect("apple", 3)
		return "harvested", ""
	}
	return "", "invalid_command"
}
