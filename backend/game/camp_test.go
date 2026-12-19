package game

import (
	"fmt"
	"slices"
	"testing"
)

// Same challenge as tests/camp.py, executed without the network or wall clock.
func TestFirstCamp(t *testing.T) {
	for seed := 0; seed < 100; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			w := NewWorld(int64(seed))
			e := spawn(t, w, "a")
			for _, cmd := range []string{
				"move north", "gather apple 3", "eat", "drink", "gather wood 2",
				"gather stone", "gather fiber", "craft axe", "gather wood 3",
				"gather stone 2", "build campfire", "gather wood 4", "home",
				"build chest", "gather wood 6", "gather fiber 2", "home",
				"build shelter", "auto wood",
			} {
				perform(t, w, e, cmd)
			}
			for i := 0; i < 900 && !slices.Contains(e.Body.Completed, "auto_store"); i++ {
				w.Step()
			}
			for _, key := range []string{"move", "gather_apple", "eat", "drink", "gather_wood", "gather_stone", "gather_fiber", "craft_axe", "build_campfire", "build_chest", "build_shelter", "auto_store"} {
				if !slices.Contains(e.Body.Completed, key) {
					t.Fatalf("missing guide checkpoint %s, pos=%v, home=%v, chest=%v, tasks=%+v", key, e.Pos, e.Body.Home, e.Body.Chest, e.Body.Tasks)
				}
			}
			if w.at(*e.Body.Chest).Inventory["wood"] < 1 || e.Body.Equipment != "axe" {
				t.Fatal("automatic delivery lost wood or tool")
			}
		})
	}
}

func TestCollaborativeConstruction(t *testing.T) {
	w, p := arena(t, Point{20, 20}, Point{22, 20}, Point{21, 19})
	a, b, c := p[0], p[1], p[2]
	a.Inventory["wood"] = 2
	if got := result(t, w, a, "build shelter 21 20"); got.Message != "missing_materials" {
		t.Fatal(got)
	}
	if got := result(t, w, a, "plan shelter 21 20"); got.Message != "planned" {
		t.Fatal(got)
	}
	if got := result(t, w, b, "interact 21 20"); got.Message != "not_ready" {
		t.Fatal("unfinished shelter usable")
	}
	if got := result(t, w, b, "dismantle 21 20"); got.Message != "private" {
		t.Fatal("another player dismantled a site")
	}
	site := w.at(Point{21, 20})
	if a.Body.Home != nil || site.Needed["wood"] != 4 || site.Needed["fiber"] != 2 {
		t.Fatal("wrong blueprint")
	}
	seen := false
	for _, u := range w.View(b.ID).Units {
		if u.ID == site.ID {
			seen = true
			if u.Needed["wood"] != 4 || u.Owned {
				t.Fatal("shared progress unavailable")
			}
			u.Needed["wood"] = 10
		}
	}
	if !seen || site.Needed["wood"] != 4 {
		t.Fatal("invalid read projection")
	}
	w = restore(t, save(t, w))
	a, b, c = w.Entities[a.ID], w.Entities[b.ID], w.Entities[c.ID]
	b.Inventory["wood"] = 3
	c.Inventory["wood"] = 3
	queue(t, w, b, "contribute 21 20")
	queue(t, w, c, "contribute 21 20")
	advance(w, 40)
	if len(w.Actions) != 2 || b.Inventory["wood"]+c.Inventory["wood"] != 2 {
		t.Fatal("overpayment")
	}
	c.Inventory["fiber"] = 4
	if got := result(t, w, c, "contribute 21 20"); got.Message != "built" {
		t.Fatal(got)
	}
	if c.Inventory["fiber"] != 2 || a.Body.Home == nil || *a.Body.Home != site.Pos || b.Body.Home != nil || c.Body.Home != nil || len(w.at(site.Pos).Needed) != 0 {
		t.Fatal("completion failed")
	}
	if got := result(t, w, b, "contribute 21 20"); got.Message != "no_target" {
		t.Fatal("contributed twice")
	}
	perform(t, w, b, "interact 21 20")
	perform(t, w, a, "dismantle 21 20")
	if a.Inventory["wood"] != 3 || a.Inventory["fiber"] != 1 || a.Body.Home != nil || w.at(site.Pos) != nil {
		t.Fatal("bad refund")
	}
	a.Inventory["wood"] = 1
	perform(t, w, a, "plan workbench 21 20")
	perform(t, w, a, "dismantle 21 20")
	if a.Inventory["wood"] != 0 {
		t.Fatal("unfinished workbench created free wood")
	}
}

func TestBenchToolsFarmAndStorage(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Inventory = map[string]int{"wood": 8, "stone": 4, "fiber": 1}
	perform(t, w, e, "build workbench 20 19")
	start := w.Tick
	perform(t, w, e, "craft axe")
	perform(t, w, e, "craft spear")
	if w.Tick-start != 20 || e.Body.Equipment != "spear" || weight(e.Inventory) != 4 {
		t.Fatal("tool cost or bench bonus")
	}
	perform(t, w, e, "equip axe")
	w.addObject("tree", Point{21, 20}, "")
	start = w.Tick
	perform(t, w, e, "interact 21 20")
	if w.Tick-start != 40 || e.Inventory["wood"] != 3 {
		t.Fatal("axe bonus")
	}
	e.Inventory["fiber"] = 1
	perform(t, w, e, "build farm 21 20")
	if got := result(t, w, e, "interact 21 20"); got.Message != "not_ready" {
		t.Fatal("premature harvest")
	}
	advance(w, 300*TickRate)
	perform(t, w, e, "interact 21 20")
	if e.Inventory["apple"] != 3 || e.Body.Apples != 3 {
		t.Fatal("missing harvest")
	}
	e.Inventory["wood"] = 4
	perform(t, w, e, "build chest 20 21")
	perform(t, w, e, "store")
	if e.Inventory["apple"] != 0 || e.Inventory["axe"] != 1 || w.at(Point{20, 21}).Inventory["apple"] != 3 {
		t.Fatal("storage transfer")
	}
	if got := result(t, w, e, "dismantle 20 21"); got.Message != "full" {
		t.Fatal("nonempty storage destroyed")
	}
	perform(t, w, e, "take apple")
	if e.Inventory["apple"] != 1 || w.at(Point{20, 21}).Inventory["apple"] != 2 {
		t.Fatal("retrieval")
	}
	perform(t, w, e, "drop axe")
	if e.Body.Equipment != "" || e.Inventory["axe"] != 0 {
		t.Fatal("dropping equipped tool")
	}
}

func TestFullInventoryAndRenewal(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Inventory["stone"] = CarryLimit
	pos := Point{21, 20}
	apple := w.addObject("apple", pos, "")
	if got := result(t, w, e, "gather apple"); got.Message != "full" || w.at(pos) != apple {
		t.Fatal("destroyed fruit when full")
	}
	perform(t, w, e, "drop stone")
	perform(t, w, e, "gather apple")
	if weight(e.Inventory) != 19.5 || w.at(pos) != nil {
		t.Fatal(e.Inventory)
	}
	advance(w, 181*TickRate)
	if obj := w.at(pos); obj == nil || obj.Kind != "apple" || obj.ID == apple.ID {
		t.Fatal("harvest failed to renew")
	}
}

func TestNightReturnAndFlee(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Inventory["wood"] = 4
	perform(t, w, e, "build chest 19 20")
	perform(t, w, e, "goto 25 20")
	w.Tick = 12 * 120 * TickRate
	e.Body.Water, e.Body.Satiety = 100, 100
	perform(t, w, e, "auto wood")
	advance(w, 100)
	if e.Pos.distance(*e.Body.Home) != 1 || e.Inventory["wood"] != 0 {
		t.Fatal("night return failed")
	}
	wolf := w.addObject("wolf", e.Pos.add(Point{1, 0}), "")
	advance(w, TickRate)
	w = restore(t, save(t, w))
	if w.Entities[e.ID].Pos.distance(w.Entities[wolf.ID].Pos) <= 1 {
		t.Fatal("failed to flee")
	}
}

func TestQuotaReturnsFinalDeliveryAfterReload(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Body.Satiety, e.Body.Water = 100, 100
	for _, bad := range []string{"auto survive 5", "auto off 3", "auto apple -1", "auto wood 0", "auto wood 101", "auto apple 4 5"} {
		if _, code := w.Enqueue(e.ID, bad, ""); code != "invalid_command" {
			t.Fatal("accepted", bad)
		}
	}
	e.Inventory["wood"] = 6
	perform(t, w, e, "build chest 20 19")
	chest := *e.Body.Chest
	w.addObject("tree", Point{21, 20}, "")
	w.addObject("tree", Point{19, 20}, "")
	perform(t, w, e, "auto wood 4")
	advance(w, 15)
	ui := e.project(true)
	if ui.Quota == nil || *ui.Quota != 4 || !ui.Automatic {
		t.Fatal("missing quota progress")
	}
	*ui.Quota = 0
	perform(t, w, e, "pause")
	w = restore(t, save(t, w))
	e = w.Entities[e.ID]
	if !e.Body.Paused || e.Body.Quota == nil || *e.Body.Quota != 4 {
		t.Fatal("quota not preserved")
	}
	perform(t, w, e, "resume")
	final := false
	for i := 0; i < 300; i++ {
		w.Step()
		if e.Body.Quota != nil && *e.Body.Quota == 0 {
			final = true
			if e.Body.Auto != "wood" || e.Inventory["wood"] == 0 {
				t.Fatal("stopped before returning")
			}
			w = restore(t, save(t, w))
			e = w.Entities[e.ID]
		}
		if e.Body.Auto == "off" {
			break
		}
	}
	if !final || e.Body.Quota != nil || e.Body.Auto != "off" || e.Inventory["wood"] != 0 || w.at(chest).Inventory["wood"] != 6 {
		t.Fatalf("bad delivery: state=%+v inventory=%v chest=%v", e.Body, e.Inventory, w.at(chest).Inventory)
	}
	// The last tree had a partial yield. Its remaining wood is still present.
	perform(t, w, e, "gather wood")
	if e.Inventory["wood"] != 2 {
		t.Fatal("partial harvest lost wood")
	}
	advance(w, 200)
	if e.Inventory["wood"] != 2 {
		t.Fatal("automatic work did not stop")
	}
}

func TestQuotaWithoutChestStopsAtCapacity(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Body.Water, e.Body.Satiety = 100, 100
	e.Inventory["stone"] = 19
	w.addObject("tree", Point{21, 20}, "")
	perform(t, w, e, "auto wood 100")
	advance(w, 100)
	if e.Body.Auto != "off" || e.Inventory["wood"] != 1 || weight(e.Inventory) != CarryLimit {
		t.Fatal("over capacity or stuck")
	}
}

func TestQuotaExcludesSurvivalFood(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.Body.Water = 100
	for _, pos := range []Point{{20, 19}, {21, 20}, {19, 20}} {
		w.addObject("apple", pos, "")
	}
	perform(t, w, e, "auto apple 2")
	advance(w, 150)
	if e.Body.Auto != "off" || e.Body.Satiety != 100 || e.Inventory["apple"] != 2 || e.Body.Apples != 3 {
		t.Fatal("survival fruit was counted toward quota")
	}
}

func TestKnownWaterAndRemainingTime(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	for y := range GridSize {
		for x := range GridSize {
			pt := Point{x, y}
			if !w.dry(pt) {
				*w.cell(pt) = grass
			}
		}
	}
	shore := Point{33, 20}
	*w.cell(shore) = water
	if got := result(t, w, e, "drink"); got.Message != "no_target" {
		t.Fatal("visited unknown water")
	}
	e.Body.Known[shore.Y] |= 1 << shore.X
	queue(t, w, e, "drink")
	w.Step()
	found := false
	for _, u := range w.View(e.ID).Units {
		if u.ID == e.ID {
			found = true
			if u.Remaining < 59 || !u.Automatic && len(u.Path) == 0 {
				t.Fatal("missing travel estimate")
			}
		}
	}
	if !found {
		t.Fatal("missing own projection")
	}
	advance(w, 200)
	if e.Body.Water != 90 {
		t.Fatal("known water unreachable")
	}
}
