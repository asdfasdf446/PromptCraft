package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
	"promptcraft/backend/game"
)

//go:embed schema.sql
var schema string

type User struct {
	ID           string
	Username     string
	PasswordHash string
}

type Snapshot struct {
	UserID     string
	UnitID     string
	Name       string
	Kind       string
	Role       string
	HP         int
	Qi         int
	Satiety    int
	Attack     int
	Model      string
	GridX      int
	GridY      int
	StackLevel int
	Online     bool
}

func Open(path string) *sql.DB {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		panic(fmt.Sprintf("sqlite open: %v", err))
	}
	if _, err := db.Exec(schema); err != nil {
		panic(fmt.Sprintf("sqlite schema: %v", err))
	}
	return db
}

func CreateUser(db *sql.DB, username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	_, err = db.Exec(
		`INSERT INTO users (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		uuid.New().String(), username, string(hash), time.Now().Unix(),
	)
	return err
}

func GetUserByUsername(db *sql.DB, username string) (*User, error) {
	var u User
	err := db.QueryRow(
		`SELECT id, username, password_hash FROM users WHERE username = ?`, username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func GetUserByID(db *sql.DB, userID string) (*User, error) {
	var u User
	err := db.QueryRow(
		`SELECT id, username, password_hash FROM users WHERE id = ?`, userID,
	).Scan(&u.ID, &u.Username, &u.PasswordHash)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func UpdateLastLogin(db *sql.DB, userID string) {
	db.Exec(`UPDATE users SET last_login = ? WHERE id = ?`, time.Now().Unix(), userID)
}

func UpsertSnapshot(db *sql.DB, userID string, unit *game.Unit) error {
	if unit == nil {
		return fmt.Errorf("unit is nil")
	}
	_, err := db.Exec(
		`INSERT INTO unit_snapshots (user_id, unit_id, name, kind, role, hp, qi, satiety, attack, model, grid_x, grid_y, stack_level, online, updated_at)
		         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		         ON CONFLICT(user_id) DO UPDATE SET
		             unit_id = excluded.unit_id,
		             name = excluded.name,
		             kind = excluded.kind,
		             role = excluded.role,
		             hp = excluded.hp,
		             qi = excluded.qi,
		             satiety = excluded.satiety,
		             attack = excluded.attack,
		             model = excluded.model,
		             grid_x = excluded.grid_x,
		             grid_y = excluded.grid_y,
		             stack_level = excluded.stack_level,
		             online = excluded.online,
		             updated_at = excluded.updated_at`,
		userID, unit.ID, unit.Name, unit.Kind, unit.Role, unit.HP, unit.Qi, unit.Satiety, unit.Attack, unit.Model, unit.GridX, unit.GridY, unit.StackLevel, boolToInt(unit.Online), time.Now().Unix(),
	)
	return err
}

func GetSnapshotByUserID(db *sql.DB, userID string) (*Snapshot, error) {
	var s Snapshot
	err := db.QueryRow(
		`SELECT user_id, unit_id, name, kind, role, hp, qi, satiety, attack, model, grid_x, grid_y, stack_level, online
		 FROM unit_snapshots WHERE user_id = ?`, userID,
	).Scan(&s.UserID, &s.UnitID, &s.Name, &s.Kind, &s.Role, &s.HP, &s.Qi, &s.Satiety, &s.Attack, &s.Model, &s.GridX, &s.GridY, &s.StackLevel, &s.Online)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
