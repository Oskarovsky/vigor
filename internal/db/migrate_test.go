package db

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

// Baza z pierwszej wersji (bez nowych kolumn) dostaje kolumny i przeliczony tonaż.
func TestMigrateOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sqlx.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`
CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL,
	name TEXT NOT NULL DEFAULT '', is_coach INTEGER NOT NULL DEFAULT 0, ai_prefs TEXT NOT NULL DEFAULT '',
	weight_kg REAL NOT NULL DEFAULT 0, created_at TEXT NOT NULL DEFAULT (datetime('now')));
CREATE TABLE plans (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, title TEXT NOT NULL,
	goal TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT 'manual',
	active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL DEFAULT (datetime('now')), updated_at TEXT NOT NULL DEFAULT (datetime('now')));
CREATE TABLE workouts (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, date TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL DEFAULT 'sila', duration_min INTEGER NOT NULL DEFAULT 0,
	work_min INTEGER NOT NULL DEFAULT 0, feeling INTEGER NOT NULL DEFAULT 0, notes TEXT NOT NULL DEFAULT '',
	weight_before REAL NOT NULL DEFAULT 0, weight_after REAL NOT NULL DEFAULT 0, calories INTEGER NOT NULL DEFAULT 0,
	calories_auto INTEGER NOT NULL DEFAULT 1, plan_id INTEGER, plan_day TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now')));
CREATE TABLE workout_exercises (id INTEGER PRIMARY KEY AUTOINCREMENT, workout_id INTEGER NOT NULL,
	position INTEGER NOT NULL DEFAULT 0, name TEXT NOT NULL, sets INTEGER NOT NULL DEFAULT 0, reps INTEGER NOT NULL DEFAULT 0,
	weight_kg REAL NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', from_plan INTEGER NOT NULL DEFAULT 0,
	planned_sets INTEGER NOT NULL DEFAULT 0, planned_reps INTEGER NOT NULL DEFAULT 0, planned_weight_kg REAL NOT NULL DEFAULT 0);
INSERT INTO users (email, password_hash) VALUES ('a@x.pl', 'x');
INSERT INTO workouts (user_id, date) VALUES (1, '2026-12-20');
INSERT INTO workout_exercises (workout_id, name, sets, reps, weight_kg) VALUES (1, 'Przysiad', 5, 5, 80);`)
	if err != nil {
		t.Fatal(err)
	}
	old.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("migracja: %v", err)
	}
	defer d.Close()
	w, ex, err := GetWorkout(d, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if w.Status != "done" || ex[0].VolumeKg != 2000 || w.VolumeKg != 2000 {
		t.Fatalf("po migracji: status=%q volume=%v/%v", w.Status, ex[0].VolumeKg, w.VolumeKg)
	}
	// Drugie otwarcie nic nie psuje.
	d.Close()
	if d2, err := Open(path); err != nil {
		t.Fatalf("ponowne otwarcie: %v", err)
	} else {
		d2.Close()
	}
}
