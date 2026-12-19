package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
)

const dayTicks = 48 * 60 * TickRate

func spawn(t testing.TB, w *World, id string) *entity {
	t.Helper()
	if err := w.Spawn(id, "owner-"+id, "user", "tester-"+id, ""); err != nil {
		t.Fatal(err)
	}
	return w.Entities[id]
}

func advance(w *World, ticks int) {
	for i := 0; i < ticks; i++ {
		w.Step()
	}
}
func queue(t testing.TB, w *World, e *entity, command string) string {
	t.Helper()
	reqID := fmt.Sprintf("test-%s-%d-%d", command, w.Tick, len(w.Entities[e.ID].Body.Recent))
	if _, code := w.Enqueue(e.ID, command, reqID); code != "queued" {
		t.Fatalf("enqueue %q: %s", command, code)
	}
	return reqID
}
func result(t testing.TB, w *World, e *entity, command string) Action {
	t.Helper()
	reqID := queue(t, w, e, command)
	for i := 0; i < 3000; i++ {
		w.Step()
		for _, a := range w.Actions {
			if a.UnitID == e.ID && a.RequestID == reqID {
				return a
			}
		}
	}
	t.Fatalf("timeout on %q at %v: %+v", command, e.Pos, e.Body.Tasks)
	return Action{}
}
func perform(t testing.TB, w *World, e *entity, command string) {
	t.Helper()
	if a := result(t, w, e, command); !a.Success {
		t.Fatalf("seed=%d %q failed: %s at %v inv=%v", w.Seed, command, a.Message, e.Pos, e.Inventory)
	}
}
func save(t testing.TB, w *World) []byte {
	t.Helper()
	data, err := w.Save()
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func restore(t testing.TB, data []byte) *World {
	t.Helper()
	w, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSpawnAndPrivacy(t *testing.T) {
	w := NewWorld(17)
	a, b := spawn(t, w, "a"), spawn(t, w, "b")
	if !ValidModel(a.Body.Model) || ValidModel("../animals/animal-cat.glb") || ValidModel("") {
		t.Fatal("invalid model policy")
	}
	if err := w.Spawn("c", a.Owner, "user", "duplicate", ""); err == nil {
		t.Fatal("one avatar per owner")
	}
	if err := w.Spawn("c", "c", "user", "invalid model", "user.glb"); err == nil {
		t.Fatal("unknown model")
	}
	a.Inventory["wood"] = 2
	p, _ := w.placement(a)
	chest := w.addObject("chest", p, a.Owner)
	chest.Inventory["fiber"] = 6
	queue(t, w, a, "pause")
	queue(t, w, a, "gather wood")
	v := w.View(a.ID)
	if len(v.Tiles) != (Sight*2+1)*(Sight*2+1) {
		t.Fatalf("got %d tiles", len(v.Tiles))
	}
	kinds := map[string]bool{}
	for _, tile := range v.Tiles {
		kinds[tile.Kind] = true
	}
	for _, u := range v.Units {
		kinds[u.Kind] = true
		if u.ID == a.ID {
			if u.Personal == nil || u.Weight != 2 || len(u.ActionQueue) != 1 || !u.Paused {
				t.Fatal("own projection missing")
			}
			u.Inventory["wood"] = 100
			u.ActionQueue[0] = "forged"
		}
		if u.ID == chest.ID && (!u.Owned || u.Inventory["fiber"] != 6) {
			t.Fatal("cannot see own storage")
		}
	}
	if a.Inventory["wood"] != 2 || a.Body.Tasks[0].Raw != "gather wood" {
		t.Fatal("projection aliases live data")
	}
	for _, k := range []string{"apple", "wood", "stone", "fiber", "tree", "water"} {
		if !kinds[k] {
			t.Fatalf("missing %s", k)
		}
	}
	w.Step()
	other := w.View(b.ID)
	for _, u := range other.Units {
		if (u.ID == a.ID || u.ID == chest.ID) && (u.Personal != nil || u.Owned || u.Inventory != nil) {
			t.Fatal("leaked private data")
		}
	}
	data, _ := json.Marshal(other)
	for _, secret := range []string{"owner-a", "test-pause", "gather wood"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatal("leaked " + secret)
		}
	}
	if len(w.View("unknown").Units) != 0 {
		t.Fatal("unknown observer could read world")
	}
	if a := result(t, w, b, fmt.Sprintf("interact %d %d", p.X, p.Y)); a.Message != "private" {
		t.Fatalf("private chest: %+v", a)
	}
	if a := result(t, w, b, "interact 63 0"); a.Message != "out_of_range" {
		t.Fatal(a)
	}
}

func TestSurvivalTiming(t *testing.T) {
	for _, mode := range []string{"thirst", "hunger"} {
		t.Run(mode, func(t *testing.T) {
			w := NewWorld(1)
			e := spawn(t, w, "a")
			advance(w, 600*TickRate)
			if e.HP != MaxHP || e.Body.Satiety != 52 || e.Body.Water != 43 {
				t.Fatalf("dangerous first 10 minutes: %+v", e.Body)
			}
			minTicks, maxTicks := dayTicks, dayTicks*2
			if mode == "hunger" {
				minTicks, maxTicks = dayTicks*3, dayTicks*5
			}
			for w.Tick <= int64(maxTicks) && w.Entities[e.ID] != nil {
				if mode == "hunger" {
					e.Body.Water = 100
				} else {
					e.Body.Satiety = 100
				}
				w.Step()
			}
			if w.Tick < int64(minTicks) || w.Tick > int64(maxTicks) || len(w.Deaths) != 1 || w.Deaths[0].Cause != mode {
				t.Fatalf("unexpected death at %d: %+v", w.Tick, w.Deaths)
			}
		})
	}
}

func TestSurvivalSeeds(t *testing.T) {
	n := 2
	if os.Getenv("PROMPTCRAFT_SOAK") == "1" {
		n = 100
	}
	survived := 0
	for seed := 0; seed < n; seed++ {
		w := NewWorld(int64(seed))
		e := spawn(t, w, "a")
		queue(t, w, e, "auto survive")
		advance(w, dayTicks*7)
		if w.Entities[e.ID] != nil && slices.Contains(e.Body.Completed, "eat") && slices.Contains(e.Body.Completed, "drink") {
			survived++
		} else {
			t.Logf("seed %d died or did not eat and drink", seed)
		}
	}
	t.Logf("%d/%d survived 7 simulated days", survived, n)
	if survived*10 < n*9 {
		t.Fatal("fewer than 90% survived")
	}
}

func TestSnapshotReplay(t *testing.T) {
	w := NewWorld(12345)
	a, b := spawn(t, w, "a"), spawn(t, w, "b")
	perform(t, w, a, "gather wood 4")
	perform(t, w, a, "build chest")
	queue(t, w, a, "auto wood")
	queue(t, w, b, "auto survive")
	advance(w, 99990-int(w.Tick))
	queue(t, w, b, "gather apple 2")
	advance(w, 10)
	queue(t, w, b, "pause")
	data := save(t, w)
	copy := restore(t, data)
	if !bytes.Equal(data, save(t, copy)) {
		t.Fatal("round trip changed state")
	}
	for tick := 1; tick <= 10_000; tick++ {
		for _, world := range []*World{w, copy} {
			switch tick {
			case 200:
				queue(t, world, b, "resume")
			case 1000:
				queue(t, world, a, "auto apple")
			case 1500:
				queue(t, world, b, "drink")
			case 4000:
				queue(t, world, a, "auto wood")
			case 6000:
				queue(t, world, b, "gather stone 4")
			}
			world.Step()
		}
		if !reflect.DeepEqual(w.Actions, copy.Actions) || !reflect.DeepEqual(w.Deaths, copy.Deaths) {
			t.Fatalf("first event difference at tick %d: %+v vs %+v", w.Tick, w.Actions, copy.Actions)
		}
		if tick%1000 == 0 && !bytes.Equal(save(t, w), save(t, copy)) {
			t.Fatalf("state diverged by tick %d", w.Tick)
		}
	}
	if first := w.Entities[a.ID]; first == nil || !slices.Contains(first.Body.Completed, "auto_store") {
		t.Fatal("replay did not exercise production")
	}
}

func TestLoadRejectsCorruption(t *testing.T) {
	w := NewWorld(10)
	a := spawn(t, w, "a")
	data := save(t, w)
	if _, err := Load(data[:len(data)-1]); err == nil {
		t.Fatal("truncated snapshot accepted")
	}
	corrupt := bytes.Replace(data, []byte("tester-a"), []byte("tester-b"), 1)
	if _, err := Load(corrupt); err == nil {
		t.Fatal("corrupt snapshot accepted")
	}
	a.Pos = Point{-1, 1}
	if _, err := Load(save(t, w)); err == nil {
		t.Fatal("bad coordinates accepted")
	}
}

func TestResetSessions(t *testing.T) {
	w := NewWorld(5)
	a := spawn(t, w, "a")
	if err := w.Spawn("guest", "anon", "guest", "guest", ""); err != nil {
		t.Fatal(err)
	}
	guest := w.Entities["guest"]
	guest.Inventory["wood"] = 4
	perform(t, w, guest, "build chest")
	p := *guest.Body.Chest
	w.kill(guest, "combat")
	loaded := restore(t, save(t, w))
	loaded.ResetSessions()
	if loaded.at(p) != nil || loaded.FindPlayer(a.Owner) != a.ID || loaded.Entities[a.ID].Body.Online {
		t.Fatal("guest cleanup or registered state")
	}
	advance(loaded, 300)
	b := loaded.Entities[a.ID].Body
	if !slices.Contains(b.Completed, "eat") || !slices.Contains(b.Completed, "drink") {
		t.Fatal("offline survival inactive")
	}
}
