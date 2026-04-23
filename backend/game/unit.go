package game

import "sync"

const (
	MaxHP             = 10
	MaxQi             = 10
	InitialSatiety    = 10
	MaxSatiety        = 10
	BiteSatietyGain   = 10
	NaturalSatietyCost = 1
)

const MaxActionQueueLength = 10

type UnitKind string

type TileKind string

const (
	UnitKindPlayer   UnitKind = "player"
	UnitKindFood     UnitKind = "food"
	UnitKindObstacle UnitKind = "obstacle"
)

const (
	TileKindNormal   TileKind = "normal"
	TileKindFertile  TileKind = "fertile"
	TileKindObstacle TileKind = "obstacle"
)

type EnqueueResultCode string

const (
	EnqueueResultQueued         EnqueueResultCode = "queued"
	EnqueueResultInvalidCommand EnqueueResultCode = "invalid_command"
	EnqueueResultQueueFull      EnqueueResultCode = "queue_full"
	EnqueueResultWrongUnitKind  EnqueueResultCode = "wrong_unit_kind"
)

type EnqueueResult struct {
	Accepted    bool
	Code        EnqueueResultCode
	QueueLength int
	QueueLimit  int
}

type ParsedCommand struct {
	Kind      string
	Direction string
	Target    string
	Text      string
	Raw       string
}

func ParseCommand(raw string) (ParsedCommand, bool) {
	legacy := map[string]ParsedCommand{
		"move_up":     {Kind: "move", Direction: "north", Raw: raw},
		"move_down":   {Kind: "move", Direction: "south", Raw: raw},
		"move_left":   {Kind: "move", Direction: "west", Raw: raw},
		"move_right":  {Kind: "move", Direction: "east", Raw: raw},
		"attack_up":   {Kind: "bite", Direction: "north", Raw: raw},
		"attack_down": {Kind: "bite", Direction: "south", Raw: raw},
		"attack_left": {Kind: "bite", Direction: "west", Raw: raw},
		"attack_right": {Kind: "bite", Direction: "east", Raw: raw},
	}
	if parsed, ok := legacy[raw]; ok {
		return parsed, true
	}

	for _, prefix := range []string{"move", "bite", "carry", "query_state"} {
		if raw == prefix {
			if prefix == "query_state" {
				return ParsedCommand{Kind: prefix, Target: "self", Raw: raw}, true
			}
			return ParsedCommand{Kind: prefix, Raw: raw}, true
		}
		if len(raw) > len(prefix)+1 && raw[:len(prefix)+1] == prefix+"(" && raw[len(raw)-1] == ')' {
			parsed := ParsedCommand{Kind: prefix, Raw: raw}
			args := raw[len(prefix)+1 : len(raw)-1]
			for _, part := range splitArgs(args) {
				if len(part) == 0 {
					continue
				}
				kv := splitKeyValue(part)
				if len(kv) != 2 {
					// Fallback for simple positional arg if any
					continue
				}
				key, value := kv[0], trimQuotes(kv[1])
				switch key {
				case "dir", "direction":
					parsed.Direction = normalizeDirection(value)
				case "text":
					parsed.Text = value
				case "target":
					parsed.Target = value
				}
			}
			if parsed.Kind == "query_state" && parsed.Target == "" {
				parsed.Target = "self"
			}
			return parsed, true
		}
	}

	return ParsedCommand{}, false
}

func splitArgs(value string) []string {
	parts := []string{}
	current := ""
	inQuotes := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		switch ch {
		case '"':
			inQuotes = !inQuotes
			current += string(ch)
		case ',':
			if inQuotes {
				current += string(ch)
			} else {
				parts = append(parts, trimSpace(current))
				current = ""
			}
		default:
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, trimSpace(current))
	}
	return parts
}

func splitKeyValue(value string) []string {
	for i := 0; i < len(value); i++ {
		if value[i] == '=' {
			return []string{trimSpace(value[:i]), trimSpace(value[i+1:])}
		}
	}
	return []string{trimSpace(value)}
}

func trimQuotes(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		return value[1 : len(value)-1]
	}
	return value
}

func trimSpace(value string) string {
	start, end := 0, len(value)
	for start < end && (value[start] == ' ' || value[start] == '\t' || value[start] == '\n') {
		start++
	}
	for end > start && (value[end-1] == ' ' || value[end-1] == '\t' || value[end-1] == '\n') {
		end--
	}
	return value[start:end]
}

func normalizeDirection(value string) string {
	switch value {
	case "up", "north":
		return "north"
	case "down", "south":
		return "south"
	case "left", "west":
		return "west"
	case "right", "east":
		return "east"
	default:
		return value
	}
}

func isQueuedCommand(kind string) bool {
	return kind == "move" || kind == "bite" || kind == "carry"
}

type Unit struct {
	ID          string
	OwnerUID    string
	Role        string
	Kind        UnitKind
	Name        string
	Model       string
	GridX       int
	GridY       int
	StackLevel  int
	HP          int
	Qi          int
	Satiety     int
	Attack      int
	Online      bool
	ActionQueue []string
	mu          sync.Mutex
}

func NewPlayerUnit(id, ownerUID, role, name, model string, gridX, gridY, stackLevel int) *Unit {
	return &Unit{
		ID:          id,
		OwnerUID:    ownerUID,
		Role:        role,
		Kind:        UnitKindPlayer,
		Name:        name,
		Model:       model,
		GridX:       gridX,
		GridY:       gridY,
		StackLevel:  stackLevel,
		HP:          MaxHP,
		Qi:          MaxQi,
		Satiety:     InitialSatiety,
		Attack:      1,
		Online:      true,
		ActionQueue: []string{},
	}
}

func NewFoodUnit(id string, gridX, gridY, stackLevel int, model string) *Unit {
	return &Unit{
		ID:         id,
		Kind:       UnitKindFood,
		Name:       "Food",
		Model:      model,
		GridX:      gridX,
		GridY:      gridY,
		StackLevel: stackLevel,
		HP:         3,
		Attack:     0,
	}
}

func NewObstacleUnit(id string, gridX, gridY, stackLevel int) *Unit {
	return &Unit{
		ID:         id,
		Kind:       UnitKindObstacle,
		Name:       "Obstacle",
		Model:      "",
		GridX:      gridX,
		GridY:      gridY,
		StackLevel: stackLevel,
		HP:         1000,
		Attack:     0,
	}
}

func (u *Unit) CanReceiveCommands() bool {
	return u.Kind == UnitKindPlayer
}

func (u *Unit) CanMove() bool {
	return u.Kind == UnitKindPlayer
}

func (u *Unit) CanAttack() bool {
	return u.Kind == UnitKindPlayer
}

func (u *Unit) EnqueueCommand(cmd string) EnqueueResult {
	if !u.CanReceiveCommands() {
		return EnqueueResult{
			Accepted:    false,
			Code:        EnqueueResultWrongUnitKind,
			QueueLength: len(u.ActionQueue),
			QueueLimit:  MaxActionQueueLength,
		}
	}

	_, ok := ParseCommand(cmd)
	if !ok {
		return EnqueueResult{
			Accepted:    false,
			Code:        EnqueueResultInvalidCommand,
			QueueLength: len(u.ActionQueue),
			QueueLimit:  MaxActionQueueLength,
		}
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.ActionQueue) >= MaxActionQueueLength {
		return EnqueueResult{
			Accepted:    false,
			Code:        EnqueueResultQueueFull,
			QueueLength: len(u.ActionQueue),
			QueueLimit:  MaxActionQueueLength,
		}
	}

	u.ActionQueue = append(u.ActionQueue, cmd)
	return EnqueueResult{
		Accepted:    true,
		Code:        EnqueueResultQueued,
		QueueLength: len(u.ActionQueue),
		QueueLimit:  MaxActionQueueLength,
	}
}
