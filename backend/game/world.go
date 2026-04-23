package game

import (
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	GridSize             = 30
	MaxPlayers           = 10
	MaxStackLevels       = 2
	ObstacleHP           = 1000
	FoodGrowthInterval   = 50
	PlayerStackYOffset   = 1
)

var availableModels = []string {
	"animals/animal-bunny.glb",
	"animals/animal-caterpillar.glb",
	"animals/animal-cat.glb",
	"animals/animal-chick.glb",
	"animals/animal-cow.glb",
	"animals/animal-dog.glb",
	"animals/animal-elephant.glb",
	"animals/animal-fish.glb",
	"animals/animal-giraffe.glb",
	"animals/animal-hog.glb",
	"animals/animal-lion.glb",
	"animals/animal-monkey.glb",
	"animals/animal-parrot.glb",
	"animals/animal-pig.glb",
	"animals/animal-tiger.glb",
}

var foodModels = []string{
	"nature/crops_leafsStageA.glb",
	"nature/crops_leafsStageB.glb",
	"nature/crops_cornStageA.glb",
	"nature/crops_cornStageB.glb",
	"nature/crops_wheatStageA.glb",
	"nature/crops_wheatStageB.glb",
}

type EnqueueCommandResultCode string

const (
	EnqueueCommandResultQueued         EnqueueCommandResultCode = "queued"
	EnqueueCommandResultInvalidCommand EnqueueCommandResultCode = "invalid_command"
	EnqueueCommandResultQueueFull      EnqueueCommandResultCode = "queue_full"
	EnqueueCommandResultUnitNotFound   EnqueueCommandResultCode = "unit_not_found"
	EnqueueCommandResultWrongUnitKind  EnqueueCommandResultCode = "wrong_unit_kind"
)

type EnqueueCommandResult struct {
	Accepted    bool
	Code        EnqueueCommandResultCode
	QueueLength int
	QueueLimit  int
}

type Tile struct {
	Kind             TileKind
	NextFoodSpawnTick int64
}

type ActionEvent struct {
	UnitID           string `json:"unit_id"`
	Action           string `json:"action"`
	X                int    `json:"x"`
	Y                int    `json:"y"`
	StackLevel       int    `json:"stack_level"`
	TargetX          int    `json:"target_x"`
	TargetY          int    `json:"target_y"`
	TargetStackLevel int    `json:"target_stack_level"`
	Success          bool   `json:"success"`
	Text             string `json:"text,omitempty"`
	Message          string `json:"message,omitempty"`
}

type DeathEvent struct {
	UnitID     string
	Kind       UnitKind
	GridX      int
	GridY      int
	StackLevel int
	Model      string
}

type World struct {
	mu          sync.RWMutex
	Tiles       [GridSize][GridSize]Tile
	Stacks      [GridSize][GridSize][MaxStackLevels]*Unit
	Units       map[string]*Unit
	Tick        int64
	rng         *rand.Rand
	LastActions []ActionEvent
	LastDeaths  []DeathEvent
}

type moveIntent struct {
	unit      *Unit
	carried   *Unit
	command   string
	direction string
	text      string
	targetX   int
	targetY   int
	payload   int
}

func NewWorld() *World {
	w := &World{
		Units: make(map[string]*Unit),
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	w.initializeTiles()
	return w
}

func (w *World) initializeTiles() {
	for x := 0; x < GridSize; x++ {
		for y := 0; y < GridSize; y++ {
			roll := w.rng.Intn(10)
			kind := TileKindNormal
			switch {
			case roll == 0:
				kind = TileKindObstacle
			case roll <= 4:
				kind = TileKindFertile
			}

			tile := Tile{Kind: kind, NextFoodSpawnTick: FoodGrowthInterval + int64(w.rng.Intn(3))}
			w.Tiles[x][y] = tile
			if kind == TileKindObstacle {
				bottom := NewObstacleUnit(uuid.NewString(), x, y, 0)
				top := NewObstacleUnit(uuid.NewString(), x, y, 1)
				w.placeUnit(bottom, x, y, 0)
				w.placeUnit(top, x, y, 1)
				continue
			}
			if kind == TileKindFertile {
				food := NewFoodUnit(uuid.NewString(), x, y, 0, foodModels[w.rng.Intn(len(foodModels))])
				w.placeUnit(food, x, y, 0)
			}
		}
	}
}

func (w *World) placeUnit(unit *Unit, x, y, stackLevel int) {
	unit.GridX = x
	unit.GridY = y
	unit.StackLevel = stackLevel
	w.Stacks[x][y][stackLevel] = unit
	w.Units[unit.ID] = unit
}

func (w *World) removeUnitFromStack(unit *Unit) {
	if unit == nil {
		return
	}
	if unit.GridX >= 0 && unit.GridX < GridSize && unit.GridY >= 0 && unit.GridY < GridSize && unit.StackLevel >= 0 && unit.StackLevel < MaxStackLevels {
		if w.Stacks[unit.GridX][unit.GridY][unit.StackLevel] == unit {
			w.Stacks[unit.GridX][unit.GridY][unit.StackLevel] = nil
		}
	}
}

func (w *World) getStackCount(x, y int) int {
	count := 0
	for level := 0; level < MaxStackLevels; level++ {
		if w.Stacks[x][y][level] != nil {
			count++
		}
	}
	return count
}

func (w *World) processCarryPhase() {
	for id, unit := range w.Units {
		if !unit.CanMove() || len(unit.ActionQueue) == 0 {
			continue
		}

		cmdRaw := unit.ActionQueue[0]
		parsed, ok := ParseCommand(cmdRaw)
		if !ok || parsed.Kind != "carry" {
			continue
		}

		// Initial Qi check (will be deducted later if any action succeeds or final fail)
		if unit.Qi < 2 {
			unit.ActionQueue = unit.ActionQueue[1:]
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: id, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				Success: false, Text: parsed.Text, Message: "insufficient qi",
			})
			continue
		}

		targetX, targetY := unit.GridX, unit.GridY
		switch parsed.Direction {
		case "north":
			targetY--
		case "south":
			targetY++
		case "west":
			targetX--
		case "east":
			targetX++
		}

		success := false
		message := "failed"

		// 1. Swap layer with item above head/underfoot
		if !success {
			top := w.Stacks[unit.GridX][unit.GridY][1]
			bottom := w.Stacks[unit.GridX][unit.GridY][0]
			if top != nil && bottom != nil && top != unit && bottom != unit {
				w.Stacks[unit.GridX][unit.GridY][0] = top
				w.Stacks[unit.GridX][unit.GridY][1] = bottom
				top.StackLevel = 0
				bottom.StackLevel = 1
				success = true
				message = "swapped layers"
			}
		}

		// 2. Send item above head/underfoot to the specified direction
		if !success {
			// Try sending what's NOT the unit
			var item *Unit
			if unit.StackLevel == 0 {
				item = w.Stacks[unit.GridX][unit.GridY][1]
			} else {
				item = w.Stacks[unit.GridX][unit.GridY][0]
			}

			if item != nil && item != unit && targetX >= 0 && targetX < GridSize && targetY >= 0 && targetY < GridSize {
				targetCount := w.getStackCount(targetX, targetY)
				if targetCount < MaxStackLevels && w.Tiles[targetX][targetY].Kind != TileKindObstacle {
					w.removeUnitFromStack(item)
					w.placeUnit(item, targetX, targetY, targetCount)
					success = true
					message = "sent item"
				}
			}
		}

		// 3. Grab item from the specified direction to above head
		if !success {
			if targetX >= 0 && targetX < GridSize && targetY >= 0 && targetY < GridSize {
				targetCount := w.getStackCount(targetX, targetY)
				if targetCount > 0 {
					item := w.Stacks[targetX][targetY][targetCount-1]
					if item != nil && item.Kind != UnitKindObstacle {
						selfColCount := w.getStackCount(unit.GridX, unit.GridY)
						if selfColCount < MaxStackLevels {
							w.removeUnitFromStack(item)
							w.placeUnit(item, unit.GridX, unit.GridY, selfColCount)
							success = true
							message = "grabbed item"
						}
					}
				}
			}
		}

		unit.Qi -= 2
		unit.ActionQueue = unit.ActionQueue[1:]
		w.LastActions = append(w.LastActions, ActionEvent{
			UnitID: id, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
			TargetX: targetX, TargetY: targetY, Success: success, Text: parsed.Text, Message: message,
		})
	}
}

type SimplifiedTile struct {
	Kind      string `json:"kind"`
	UnitCount int    `json:"unit_count"`
}

func (w *World) QueryWorld() [GridSize][GridSize]SimplifiedTile {
	w.mu.RLock()
	defer w.mu.RUnlock()

	var result [GridSize][GridSize]SimplifiedTile
	for x := 0; x < GridSize; x++ {
		for y := 0; y < GridSize; y++ {
			count := 0
			for l := 0; l < MaxStackLevels; l++ {
				if w.Stacks[x][y][l] != nil {
					count++
				}
			}
			result[x][y] = SimplifiedTile{
				Kind:      string(w.Tiles[x][y].Kind),
				UnitCount: count,
			}
		}
	}
	return result
}

func (w *World) GetWorldCSV() string {
	w.mu.RLock()
	defer w.mu.RUnlock()

	var sb strings.Builder
	sb.WriteString("x,y,tile_kind,units\n")

	for y := 0; y < GridSize; y++ {
		for x := 0; x < GridSize; x++ {
			tile := w.Tiles[x][y]
			unitsAtTile := ""
			for level := 0; level < MaxStackLevels; level++ {
				u := w.Stacks[x][y][level]
				if u != nil {
					if unitsAtTile != "" {
						unitsAtTile += "|"
					}
					unitsAtTile += fmt.Sprintf("%s:%s", u.Kind, u.ID)
				}
			}
			if unitsAtTile == "" {
				unitsAtTile = "none"
			}
			sb.WriteString(fmt.Sprintf("%d,%d,%s,%s\n", x, y, tile.Kind, unitsAtTile))
		}
	}
	return sb.String()
}

func (w *World) normalizeTile(x, y int) {
	if w.Stacks[x][y][0] == nil && w.Stacks[x][y][1] != nil {
		w.Stacks[x][y][0] = w.Stacks[x][y][1]
		w.Stacks[x][y][1] = nil
		w.Stacks[x][y][0].StackLevel = 0
	}
}

func (w *World) CreateCharacter(id, ownerUID, role, name, model string) (*Unit, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	playerCount := 0
	for _, unit := range w.Units {
		if unit.Kind == UnitKindPlayer {
			playerCount++
		}
	}
	if playerCount >= MaxPlayers {
		return nil, fmt.Errorf("world full")
	}

	attempts := 0
	for attempts < 500 {
		x := w.rng.Intn(GridSize)
		y := w.rng.Intn(GridSize)
		if w.Tiles[x][y].Kind == TileKindObstacle {
			attempts++
			continue
		}

		count := w.getStackCount(x, y)
		if count < MaxStackLevels {
			unit := NewPlayerUnit(id, ownerUID, role, name, model, x, y, count)
			w.placeUnit(unit, x, y, count)
			log.Printf("Unit %s created with model %s at (%d, %d, %d)\n", name, model, x, y, count)
			return unit, nil
		}
		attempts++
	}

	return nil, fmt.Errorf("no available stack slot")
}

func (w *World) SpawnUnit(id, ownerUID, role, name string) (*Unit, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	playerCount := 0
	for _, unit := range w.Units {
		if unit.Kind == UnitKindPlayer {
			playerCount++
		}
	}
	if playerCount >= MaxPlayers {
		return nil, fmt.Errorf("world full")
	}

	attempts := 0
	for attempts < 500 {
		x := w.rng.Intn(GridSize)
		y := w.rng.Intn(GridSize)
		if w.Tiles[x][y].Kind == TileKindObstacle {
			attempts++
			continue
		}

		count := w.getStackCount(x, y)
		if count < MaxStackLevels {
			model := w.selectLeastUsedPlayerModel()
			unit := NewPlayerUnit(id, ownerUID, role, name, model, x, y, count)
			w.placeUnit(unit, x, y, count)
			log.Printf("Unit %s spawned with model %s at (%d, %d, %d)\n", name, model, x, y, count)
			return unit, nil
		}
		attempts++
	}

	return nil, fmt.Errorf("no available stack slot")
}

func (w *World) selectLeastUsedPlayerModel() string {
	modelCounts := make(map[string]int)
	for _, model := range availableModels {
		modelCounts[model] = 0
	}
	for _, unit := range w.Units {
		if unit.Kind == UnitKindPlayer {
			modelCounts[unit.Model]++
		}
	}
	minCount := len(w.Units) + 1
	var leastUsed []string
	for _, model := range availableModels {
		count := modelCounts[model]
		if count < minCount {
			minCount = count
			leastUsed = []string{model}
		} else if count == minCount {
			leastUsed = append(leastUsed, model)
		}
	}
	if len(leastUsed) > 0 {
		return leastUsed[w.rng.Intn(len(leastUsed))]
	}
	return availableModels[w.rng.Intn(len(availableModels))]
}

func (w *World) PlaceExistingPlayer(unit *Unit) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if unit == nil {
		return fmt.Errorf("unit is nil")
	}
	if unit.GridX < 0 || unit.GridX >= GridSize || unit.GridY < 0 || unit.GridY >= GridSize || unit.StackLevel < 0 || unit.StackLevel >= MaxStackLevels {
		return fmt.Errorf("invalid saved unit position")
	}
	if w.Tiles[unit.GridX][unit.GridY].Kind == TileKindObstacle || w.Stacks[unit.GridX][unit.GridY][unit.StackLevel] != nil {
		for attempts := 0; attempts < 500; attempts++ {
			x := w.rng.Intn(GridSize)
			y := w.rng.Intn(GridSize)
			if w.Tiles[x][y].Kind == TileKindObstacle {
				continue
			}
			count := w.getStackCount(x, y)
			if count < MaxStackLevels {
				w.placeUnit(unit, x, y, count)
				return nil
			}
		}
		return fmt.Errorf("no available stack slot")
	}
	w.placeUnit(unit, unit.GridX, unit.GridY, unit.StackLevel)
	return nil
}

func (w *World) GetUnit(id string) *Unit {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.Units[id]
}

func (w *World) SetPlayerOnline(id string, online bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if unit, ok := w.Units[id]; ok && unit.Kind == UnitKindPlayer {
		unit.Online = online
	}
}

func (w *World) MarkOffline(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	unit, ok := w.Units[id]
	if !ok {
		return
	}
	unit.Online = false
	w.removeUnitFromStack(unit)
	w.normalizeTile(unit.GridX, unit.GridY)
}

func (w *World) RemoveUnit(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	unit, ok := w.Units[id]
	if !ok {
		return
	}
	w.removeUnitFromStack(unit)
	delete(w.Units, id)
	w.normalizeTile(unit.GridX, unit.GridY)
}

func (w *World) ProcessTick() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.Tick++
	w.LastActions = []ActionEvent{}
	w.LastDeaths = []DeathEvent{}
	w.processSurvivalPhase()
	w.restoreObstacleHP()
	w.processMovementPhase()
	w.processCarryPhase()
	w.normalizeAllTiles()
	w.processAttackPhase()
	w.normalizeAllTiles()
	w.spawnFoodOnFertileTiles()
}

func (w *World) processSurvivalPhase() {
	for id, unit := range w.Units {
		if unit.Kind != UnitKindPlayer {
			continue
		}

		// Natural Satiety Consumption: 1 per 2 ticks
		if w.Tick%2 == 0 && unit.Satiety > 0 {
			unit.Satiety -= NaturalSatietyCost
			if unit.Satiety < 0 {
				unit.Satiety = 0
			}
		}

		// Death Penalty (Satiety is 0)
		if unit.Satiety == 0 {
			unit.HP -= 1
		} else if unit.HP > 0 && unit.HP < MaxHP && w.Tick%2 == 0 {
			// HP Recovery
			unit.HP += 1
		}

		// Check for death
		if unit.HP <= 0 {
			w.LastDeaths = append(w.LastDeaths, DeathEvent{
				UnitID:     unit.ID,
				Kind:       unit.Kind,
				GridX:      unit.GridX,
				GridY:      unit.GridY,
				StackLevel: unit.StackLevel,
				Model:      unit.Model,
			})
			w.removeUnitFromStack(unit)
			delete(w.Units, id)
			w.normalizeTile(unit.GridX, unit.GridY)
		}
	}
}

func (w *World) restoreObstacleHP() {
	for _, unit := range w.Units {
		if unit.Kind == UnitKindObstacle {
			unit.HP = ObstacleHP
		}
	}
}

func (w *World) processMovementPhase() {
	moveIntents := make(map[string]moveIntent)
	cellTargets := make(map[[2]int][]string)

	for id, unit := range w.Units {
		if !unit.CanMove() || len(unit.ActionQueue) == 0 {
			continue
		}

		cmdRaw := unit.ActionQueue[0]
		parsed, ok := ParseCommand(cmdRaw)
		if !ok || parsed.Kind != "move" {
			continue
		}

		if unit.Qi < 1 {
			unit.ActionQueue = unit.ActionQueue[1:]
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: id, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				Success: false, Text: parsed.Text, Message: "insufficient qi",
			})
			continue
		}

		targetX, targetY := unit.GridX, unit.GridY
		switch parsed.Direction {
		case "north":
			targetY--
		case "south":
			targetY++
		case "west":
			targetX--
		case "east":
			targetX++
		}

		if targetX < 0 || targetX >= GridSize || targetY < 0 || targetY >= GridSize {
			unit.Qi--
			unit.ActionQueue = unit.ActionQueue[1:]
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: id, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				TargetX: targetX, TargetY: targetY, Success: false, Text: parsed.Text, Message: "world boundary",
			})
			continue
		}

		payload := 1
		var carried *Unit
		if unit.StackLevel == 0 {
			carried = w.Stacks[unit.GridX][unit.GridY][1]
			if carried != nil && carried.Kind == UnitKindFood {
				payload = 2
			} else {
				carried = nil
			}
		}

		moveIntents[id] = moveIntent{unit: unit, carried: carried, command: parsed.Kind, direction: parsed.Direction, text: parsed.Text, targetX: targetX, targetY: targetY, payload: payload}
		cellTargets[[2]int{targetX, targetY}] = append(cellTargets[[2]int{targetX, targetY}], id)
	}

	for id, intent := range moveIntents {
		collision := len(cellTargets[[2]int{intent.targetX, intent.targetY}]) > 1
		destinationCount := w.getStackCount(intent.targetX, intent.targetY)
		obstacleTile := w.Tiles[intent.targetX][intent.targetY].Kind == TileKindObstacle

		if collision || obstacleTile || destinationCount+intent.payload > MaxStackLevels {
			intent.unit.Qi--
			intent.unit.ActionQueue = intent.unit.ActionQueue[1:]
			msg := "collision"
			if obstacleTile {
				msg = "obstacle"
			} else if destinationCount+intent.payload > MaxStackLevels {
				msg = "no space"
			}
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: id, Action: intent.command, X: intent.unit.GridX, Y: intent.unit.GridY, StackLevel: intent.unit.StackLevel,
				TargetX: intent.targetX, TargetY: intent.targetY, Success: false, Text: intent.text, Message: msg,
			})
			continue
		}

		originX, originY := intent.unit.GridX, intent.unit.GridY
		originLevel := intent.unit.StackLevel
		w.removeUnitFromStack(intent.unit)
		if intent.carried != nil {
			w.removeUnitFromStack(intent.carried)
		}

		if destinationCount == 0 {
			w.placeUnit(intent.unit, intent.targetX, intent.targetY, 0)
			if intent.carried != nil {
				w.placeUnit(intent.carried, intent.targetX, intent.targetY, 1)
			}
		} else {
			w.placeUnit(intent.unit, intent.targetX, intent.targetY, 1)
		}

		intent.unit.Qi--
		intent.unit.ActionQueue = intent.unit.ActionQueue[1:]
		w.LastActions = append(w.LastActions, ActionEvent{
			UnitID: id, Action: intent.command, X: originX, Y: originY, StackLevel: originLevel,
			TargetX: intent.targetX, TargetY: intent.targetY, TargetStackLevel: intent.unit.StackLevel,
			Success: true, Text: intent.text, Message: "moved",
		})
		if intent.carried != nil {
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: intent.carried.ID, Action: "carried_" + intent.command, X: originX, Y: originY, StackLevel: 1,
				TargetX: intent.targetX, TargetY: intent.targetY, TargetStackLevel: intent.carried.StackLevel,
				Success: true,
			})
		}
	}
}

func (w *World) processAttackPhase() {
	for _, unit := range w.Units {
		if !unit.CanAttack() || len(unit.ActionQueue) == 0 {
			continue
		}
		cmdRaw := unit.ActionQueue[0]
		parsed, ok := ParseCommand(cmdRaw)
		if !ok || parsed.Kind != "bite" {
			continue
		}

		if unit.Qi < 2 {
			unit.ActionQueue = unit.ActionQueue[1:]
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: unit.ID, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				Success: false, Text: parsed.Text, Message: "insufficient qi",
			})
			continue
		}

		targetX, targetY := unit.GridX, unit.GridY
		switch parsed.Direction {
		case "north":
			targetY--
		case "south":
			targetY++
		case "west":
			targetX--
		case "east":
			targetX++
		}

		unit.Qi -= 2
		unit.ActionQueue = unit.ActionQueue[1:]
		targetLevel := 0

		if targetX < 0 || targetX >= GridSize || targetY < 0 || targetY >= GridSize {
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: unit.ID, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				TargetX: targetX, TargetY: targetY, Success: false, Text: parsed.Text, Message: "world boundary",
			})
			continue
		}

		target := w.Stacks[targetX][targetY][1]
		targetLevel = 1
		if target == nil {
			target = w.Stacks[targetX][targetY][0]
			targetLevel = 0
		}

		if target == nil {
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: unit.ID, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				TargetX: targetX, TargetY: targetY, Success: false, Text: parsed.Text, Message: "missed",
			})
			continue
		}

		if target.Kind == UnitKindObstacle {
			w.LastActions = append(w.LastActions, ActionEvent{
				UnitID: unit.ID, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
				TargetX: targetX, TargetY: targetY, TargetStackLevel: targetLevel,
				Success: false, Text: parsed.Text, Message: "hit obstacle",
			})
			continue
		}

		target.HP -= unit.Attack

		// Satiety Recovery on successful hit (Player or Food)
		unit.Satiety += BiteSatietyGain
		if unit.Satiety > MaxSatiety {
			unit.Satiety = MaxSatiety
		}
		log.Printf("Unit %s hit %s (%s). Satiety now %d\n", unit.Name, target.ID, target.Kind, unit.Satiety)

		w.LastActions = append(w.LastActions, ActionEvent{
			UnitID: unit.ID, Action: parsed.Kind, X: unit.GridX, Y: unit.GridY, StackLevel: unit.StackLevel,
			TargetX: targetX, TargetY: targetY, TargetStackLevel: targetLevel,
			Success: true, Text: parsed.Text, Message: "hit " + string(target.Kind),
		})

		if target.HP <= 0 {
			w.LastDeaths = append(w.LastDeaths, DeathEvent{UnitID: target.ID, Kind: target.Kind, GridX: target.GridX, GridY: target.GridY, StackLevel: target.StackLevel, Model: target.Model})
			w.removeUnitFromStack(target)
			delete(w.Units, target.ID)
			w.normalizeTile(targetX, targetY)
		}
	}
}

func (w *World) spawnFoodOnFertileTiles() {
	for x := 0; x < GridSize; x++ {
		for y := 0; y < GridSize; y++ {
			tile := &w.Tiles[x][y]
			if tile.Kind != TileKindFertile || w.Tick < tile.NextFoodSpawnTick {
				continue
			}
			count := w.getStackCount(x, y)
			if count < MaxStackLevels {
				food := NewFoodUnit(uuid.NewString(), x, y, count, foodModels[w.rng.Intn(len(foodModels))])
				w.placeUnit(food, x, y, count)
			}
			tile.NextFoodSpawnTick = w.Tick + FoodGrowthInterval + int64(w.rng.Intn(3))
		}
	}
}

func (w *World) normalizeAllTiles() {
	for x := 0; x < GridSize; x++ {
		for y := 0; y < GridSize; y++ {
			w.normalizeTile(x, y)
		}
	}
}

func (w *World) RegenerateQi() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, unit := range w.Units {
		if unit.Kind == UnitKindPlayer && unit.Qi < 10 {
			unit.Qi++
		}
	}
}

func getCommandKind(cmd string) string {
	parsed, ok := ParseCommand(cmd)
	if !ok {
		return ""
	}
	return parsed.Kind
}

func (w *World) EnqueueCommandForUnit(unitID, cmd string) EnqueueCommandResult {
	w.mu.RLock()
	unit, ok := w.Units[unitID]
	w.mu.RUnlock()
	if !ok {
		return EnqueueCommandResult{Accepted: false, Code: EnqueueCommandResultUnitNotFound, QueueLength: 0, QueueLimit: MaxActionQueueLength}
	}
	result := unit.EnqueueCommand(cmd)
	return EnqueueCommandResult{Accepted: result.Accepted, Code: EnqueueCommandResultCode(result.Code), QueueLength: result.QueueLength, QueueLimit: result.QueueLimit}
}
