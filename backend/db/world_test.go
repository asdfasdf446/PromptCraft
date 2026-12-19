package db

import (
	"path/filepath"
	"testing"
)

func TestCheckpointsAtomic(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "world.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	data, err := LoadWorld(d)
	if err != nil || data != nil {
		t.Fatal(err, data)
	}
	for i := 1; i < 3; i++ {
		if err := SaveWorld(d, int64(i), []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveWorld(d, 3, nil); err == nil {
		t.Fatal("NULL payload accepted")
	}
	data, err = LoadWorld(d)
	if err != nil || len(data) != 1 || data[0] != 2 {
		t.Fatal("lost latest commit", err, data)
	}
	var tick int
	if err := d.QueryRow("SELECT tick FROM world_checkpoints WHERE slot=1").Scan(&tick); err != nil || tick != 1 {
		t.Fatal("lost previous commit", tick, err)
	}
	if _, err := d.Exec("DELETE FROM world_checkpoints WHERE slot=0"); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadWorld(d); err == nil {
		t.Fatal("partial checkpoint accepted as new world")
	}
}
