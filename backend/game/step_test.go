package game

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
)

// Stage explicit fixtures away from water and the roaming wolf pack.
func arena(t testing.TB, positions ...Point) (*World, []*entity) {
	t.Helper()
	w := NewWorld(42)
	for _, e := range w.Entities {
		if e.Kind == "wolf" || e.Pos.distance(Point{21, 21}) <= 8 {
			w.Remove(e.ID)
		}
	}
	var players []*entity
	for i, p := range positions {
		e := spawn(t, w, fmt.Sprintf("p%d", i))
		w.grid[e.Pos.Y][e.Pos.X] = nil
		if !w.free(p) {
			t.Fatalf("bad fixture: %v", p)
		}
		e.Pos = p
		w.grid[p.Y][p.X] = e
		e.Body.Known = [GridSize]uint64{}
		w.discover(e)
		players = append(players, e)
	}
	return w, players
}

func TestCommandSafetyAndControl(t *testing.T) {
	w, players := arena(t, Point{20, 20})
	e := players[0]
	for _, cmd := range []string{"", "walk up", "goto -1 2", "goto 0 64", "gather stone -4", "gather apple 0", "gather stone 101", "attack 0", "eat meat", "build axe", "plan farm", "auto wolf", "remove -1", "move ne x", "move ne\nmove west"} {
		if _, code := w.Enqueue(e.ID, cmd, "bad"); code != "invalid_command" {
			t.Fatalf("%q: %s", cmd, code)
		}
	}
	queue(t, w, e, `move(direction="right", text="Hello!")`)
	advance(w, 3)
	queue(t, w, e, "pause")
	advance(w, 30)
	if e.Pos.X != 20 || e.Body.Tasks[0].Elapsed != 3 {
		t.Fatal("pause did not preserve progress")
	}
	queue(t, w, e, "resume")
	advance(w, 2)
	if e.Pos.X != 21 || len(w.Actions) != 1 || w.Actions[0].Text != "Hello!" || w.Actions[0].RequestID == "" {
		t.Fatalf("missing movement or bubble: %+v", w.Actions)
	}
	for i := 0; i < MaxActionQueueLength; i++ {
		queue(t, w, e, "move_up")
	}
	if n, code := w.Enqueue(e.ID, "move west", "overflow"); code != "queue_full" || n != 10 {
		t.Fatal(code)
	}
	queue(t, w, e, "remove 2")
	if len(e.Body.Tasks) != 9 {
		t.Fatal("remove failed")
	}
	queue(t, w, e, "cancel")
	w.Step()
	canceled := 0
	for _, a := range w.Actions {
		if !a.Success && a.Message == "canceled" && a.RequestID != "" {
			canceled++
		}
	}
	if len(e.Body.Tasks) != 0 || canceled != 10 {
		t.Fatalf("missing terminal signals: %d", canceled)
	}
}

func TestDuplicateRequestAfterReconnect(t *testing.T) {
	w := NewWorld(42)
	e := spawn(t, w, "a")
	if _, code := w.Enqueue(e.ID, "move north", "req"); code != "queued" {
		t.Fatal(code)
	}
	advance(w, 2)
	w = restore(t, save(t, w))
	w.ResetSessions()
	w.SetOnline(e.ID, true)
	if n, code := w.Enqueue(e.ID, "move west", "req"); code != "duplicate_request" || n != 1 {
		t.Fatal(n, code)
	}
	advance(w, 3)
	for i := 0; i < 128; i++ {
		if _, code := w.Enqueue(e.ID, "resume", fmt.Sprint(i)); code != "queued" {
			t.Fatal(code)
		}
	}
	if _, code := w.Enqueue(e.ID, "move north", "req"); code != "queued" {
		t.Fatal("request cache never evicts")
	}
}

func TestTimedTravelAndReplanning(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	queue(t, w, e, "move ne")
	advance(w, 6)
	if e.Pos != (Point{20, 20}) {
		t.Fatal("diagonal movement too fast")
	}
	w.Step()
	if e.Pos != (Point{21, 19}) {
		t.Fatal("bad compass")
	}
	*w.cell(Point{22, 19}) = water
	if a := result(t, w, e, "move se"); a.Message != "blocked" {
		t.Fatal("cut a water corner")
	}
	if a := result(t, w, e, "goto 22 19"); a.Message != "no_path" {
		t.Fatal("path on water")
	}
	id := queue(t, w, e, "goto 24 19")
	w.Step()
	route := e.Body.Tasks[0].Route
	if len(route) < 3 {
		t.Fatal(route)
	}
	w.addObject("tree", route[0], "")
	arrived := false
	for i := 0; i < 100; i++ {
		w.Step()
		for _, a := range w.Actions {
			if a.RequestID == id && a.Message == "arrived" {
				arrived = true
			}
			if a.Action == "move" && a.RequestID != "" {
				t.Fatal("intermediate step settled request")
			}
		}
	}
	if e.Pos != (Point{24, 19}) || !arrived {
		t.Fatal("failed to reroute")
	}
}

func TestSimultaneousMovement(t *testing.T) {
	for _, test := range []struct {
		name     string
		starts   []Point
		commands []string
		ends     []Point
	}{
		{"swap", []Point{{20, 20}, {21, 20}}, []string{"move east", "move west"}, []Point{{21, 20}, {20, 20}}},
		{"chain", []Point{{20, 20}, {21, 20}, {22, 20}}, []string{"move east", "move east", "move east"}, []Point{{21, 20}, {22, 20}, {23, 20}}},
		{"blocked chain", []Point{{20, 20}, {21, 20}, {22, 20}}, []string{"move east", "move east"}, []Point{{20, 20}, {21, 20}, {22, 20}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p := arena(t, test.starts...)
			for i, cmd := range test.commands {
				queue(t, w, p[i], cmd)
			}
			advance(w, 5)
			for i, want := range test.ends {
				if p[i].Pos != want || w.at(want) != p[i] {
					t.Fatalf("actor %d: %v, want %v", i, p[i].Pos, want)
				}
			}
		})
	}
}

func TestCompetitionIndependentOfSubmissionOrder(t *testing.T) {
	for _, scenario := range []string{"claim", "gather", "build", "duel"} {
		t.Run(scenario, func(t *testing.T) {
			var reference []byte
			for _, order := range [][]int{{0, 1}, {1, 0}} {
				w, p := arena(t, Point{20, 20}, Point{22, 20})
				mid := Point{21, 20}
				commands := []string{"move east", "move west"}
				ticks := 5
				switch scenario {
				case "gather":
					w.addObject("wood", mid, "")
					commands = []string{"interact 21 20", "interact 21 20"}
				case "build":
					ticks = 40
					for _, e := range p {
						e.Inventory["wood"] = 4
					}
					commands = []string{"build chest 21 20", "build chest 21 20"}
				case "duel":
					ticks = 10
					for _, e := range p {
						e.HP = 15
						e.Inventory["spear"] = 1
						e.Body.Equipment = "spear"
					}
					commands = []string{"attack 22 20", "attack 20 20"}
				}
				for _, i := range order {
					queue(t, w, p[i], commands[i])
				}
				advance(w, ticks)
				if len(w.Actions) != 2 {
					t.Fatalf("expected two resolutions: %+v", w.Actions)
				}
				if scenario != "duel" && w.Actions[0].Success == w.Actions[1].Success {
					t.Fatalf("expected one winner: %+v", w.Actions)
				}
				switch scenario {
				case "claim":
					if w.at(mid) == nil || p[0].Pos == p[1].Pos {
						t.Fatal("overlap")
					}
				case "gather":
					if p[0].Inventory["wood"]+p[1].Inventory["wood"] != 1 || w.at(mid) != nil {
						t.Fatal("item duplicated")
					}
				case "build":
					if p[0].Inventory["wood"]+p[1].Inventory["wood"] != 4 || w.at(mid).Kind != "chest" {
						t.Fatal("charged loser")
					}
				case "duel":
					if len(w.Deaths) != 2 || !w.Actions[0].Success || !w.Actions[1].Success {
						t.Fatal("asymmetric damage")
					}
					for _, e := range p {
						if w.Entities[e.ID] != nil || w.at(e.Pos).Inventory["spear"] != 1 {
							t.Fatal("loot loss")
						}
					}
					spawn(t, w, p[0].ID)
				}
				data := save(t, w)
				if reference != nil && !bytes.Equal(reference, data) {
					t.Fatal("outcome depends on network order")
				}
				reference = data
			}
		})
	}
}

func TestCombatTimingAndDeath(t *testing.T) {
	w, p := arena(t, Point{20, 20}, Point{21, 20})
	a, b := p[0], p[1]
	if result(t, w, a, "attack east").Message != "protected" {
		t.Fatal("new player vulnerability")
	}
	b.Body.ProtectedUntil = 0
	queue(t, w, a, "attack east")
	advance(w, 5)
	queue(t, w, b, "move east")
	advance(w, 5)
	if b.HP != 100 || !slices.ContainsFunc(w.Actions, func(a Action) bool { return a.Message == "no_target" }) {
		t.Fatalf("dodge failed: %+v", w.Actions)
	}
	wolf := w.addObject("wolf", Point{19, 20}, "")
	a.HP = 5
	a.Inventory["apple"] = 3
	advance(w, 18)
	if a.HP != 5 {
		t.Fatal("wolf attacked without wind-up")
	}
	w.Step()
	if len(w.Deaths) != 1 || w.Deaths[0].Cause != "wolf" || w.Entities[wolf.ID] == nil {
		t.Fatalf("wolf death event: %+v", w.Deaths)
	}
	perform(t, w, b, "interact 20 20")
	if b.Inventory["apple"] != 3 {
		t.Fatal("death drops not retrievable")
	}
}

func TestCompletedMealPrecedesNeedDamage(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	e.HP = 1
	e.Body.Satiety = 0
	e.Inventory["apple"] = 1
	w.Tick = 75*TickRate - 20
	perform(t, w, e, "eat")
	if e.HP <= 0 || len(w.Deaths) > 0 {
		t.Fatal("death despite meal")
	}
}

func TestAutomationYieldToManual(t *testing.T) {
	w, p := arena(t, Point{20, 20})
	e := p[0]
	w.addObject("tree", Point{20, 19}, "")
	e.Body.Satiety, e.Body.Water = 100, 100
	perform(t, w, e, "auto wood")
	advance(w, 5)
	if len(e.Body.Tasks) != 1 || !e.Body.Tasks[0].Automatic {
		t.Fatal("automation idle")
	}
	perform(t, w, e, "move east")
	if e.Pos.X != 21 || e.Inventory["wood"] != 0 {
		t.Fatal("manual order failed to interrupt")
	}
	perform(t, w, e, "auto off")
	advance(w, 150)
	if len(e.Body.Tasks) != 0 || e.Inventory["wood"] != 0 {
		t.Fatal("automation still active")
	}
}
