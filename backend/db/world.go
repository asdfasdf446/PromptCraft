package db

import (
	"database/sql"
	"errors"
	"time"
)

// Replace both slots in one transaction so a failed save cannot erase the
// latest committed checkpoint. Never silently roll a corrupt world back.
func SaveWorld(db *sql.DB, tick int64, data []byte) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT OR REPLACE INTO world_checkpoints SELECT 1,tick,saved_at,payload FROM world_checkpoints WHERE slot=0`); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT OR REPLACE INTO world_checkpoints VALUES (0,?,?,?)`, tick, time.Now().Unix(), data); err != nil {
		return err
	}
	return tx.Commit()
}

func LoadWorld(db *sql.DB) ([]byte, error) {
	var data []byte
	err := db.QueryRow("SELECT payload FROM world_checkpoints WHERE slot=0").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		var n int
		if err = db.QueryRow("SELECT count(*) FROM world_checkpoints").Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, nil
		}
		return nil, errors.New("missing current checkpoint")
	}
	if err == nil && len(data) == 0 {
		return nil, errors.New("empty checkpoint")
	}
	return data, err
}
