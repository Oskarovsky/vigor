// Package db otwiera SQLite (modernc, bez CGO) i trzyma schemat Vigora:
// konta, odbyte treningi z ćwiczeniami, plany treningowe i notatki.
//
// Prywatność: każdy odczyt/zmiana treningu, planu i notatki filtruje po user_id.
package db

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func Open(path string) (*sqlx.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", path)
	database, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	database.SetMaxOpenConns(1)
	if err := database.Ping(); err != nil {
		return nil, err
	}
	if _, err := database.Exec(schema); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(database); err != nil {
		return nil, fmt.Errorf("migracja: %w", err)
	}
	return database, nil
}

// columns: kolumny dodawane do istniejących tabel (produkcja ma już dane — tylko ADD COLUMN).
// Nowa kolumna = nowy wpis tutaj (a w `schema` dla świeżych baz).
var columns = []struct{ table, name, ddl string }{
	{"workouts", "status", "TEXT NOT NULL DEFAULT 'done'"}, // done | live (trening w toku)
	{"workouts", "started_at", "TEXT NOT NULL DEFAULT ''"}, // RFC3339, tryb „Trenuję teraz"
	{"workouts", "ended_at", "TEXT NOT NULL DEFAULT ''"},
	{"workout_exercises", "catalog_id", "TEXT NOT NULL DEFAULT ''"}, // id z katalogu ćwiczeń
	{"workout_exercises", "volume_kg", "REAL NOT NULL DEFAULT 0"},   // tonaż (z serii albo serie×powt.×kg)
}

func migrate(d *sqlx.DB) error {
	for _, c := range columns {
		var n int
		if err := d.Get(&n, `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, c.table, c.name); err != nil {
			return err
		}
		if n == 0 {
			if _, err := d.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, c.table, c.name, c.ddl)); err != nil {
				return fmt.Errorf("%s.%s: %w", c.table, c.name, err)
			}
			if c.name == "volume_kg" {
				_, _ = d.Exec(`UPDATE workout_exercises SET volume_kg = sets * reps * weight_kg`)
			}
		}
	}
	_, err := d.Exec(schemaAfterMigrate)
	return err
}

// Indeksy/tabele zależne od kolumn z migracji.
const schemaAfterMigrate = `
CREATE INDEX IF NOT EXISTS idx_workouts_live ON workouts(user_id, status);
`

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	email         TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	name          TEXT NOT NULL DEFAULT '',
	is_coach      INTEGER NOT NULL DEFAULT 0,
	ai_prefs      TEXT NOT NULL DEFAULT '',     -- ostatni profil do generatora AI (JSON)
	weight_kg     REAL NOT NULL DEFAULT 0,      -- waga ciała z profilu (zapas do kalorii)
	created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS plans (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	title       TEXT NOT NULL,
	goal        TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	source      TEXT NOT NULL DEFAULT 'manual', -- manual | ai
	active      INTEGER NOT NULL DEFAULT 1,
	created_at  TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_plans_user ON plans(user_id);

CREATE TABLE IF NOT EXISTS plan_items (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	plan_id   INTEGER NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
	position  INTEGER NOT NULL DEFAULT 0,
	day_label TEXT NOT NULL DEFAULT '',
	exercise  TEXT NOT NULL,
	sets      INTEGER NOT NULL DEFAULT 0,
	reps      INTEGER NOT NULL DEFAULT 0,
	weight_kg REAL NOT NULL DEFAULT 0,
	note      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_plan_items_plan ON plan_items(plan_id);

CREATE TABLE IF NOT EXISTS workouts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	date         TEXT NOT NULL,                 -- YYYY-MM-DD
	title        TEXT NOT NULL DEFAULT '',
	kind         TEXT NOT NULL DEFAULT 'sila',
	duration_min INTEGER NOT NULL DEFAULT 0,    -- cały trening
	work_min     INTEGER NOT NULL DEFAULT 0,    -- czas pracy (bez przerw)
	feeling      INTEGER NOT NULL DEFAULT 0,    -- 0 brak, 1..5
	notes        TEXT NOT NULL DEFAULT '',
	weight_before REAL NOT NULL DEFAULT 0,      -- waga ciała przed (kg, 0 = brak)
	weight_after  REAL NOT NULL DEFAULT 0,      -- waga ciała po
	calories     INTEGER NOT NULL DEFAULT 0,    -- kcal
	calories_auto INTEGER NOT NULL DEFAULT 1,   -- 1 = szacunek aplikacji, 0 = wpisane ręcznie
	plan_id      INTEGER REFERENCES plans(id) ON DELETE SET NULL,
	plan_day     TEXT NOT NULL DEFAULT '',      -- dzień planu, z którego startował trening
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_workouts_user_date ON workouts(user_id, date);

CREATE TABLE IF NOT EXISTS workout_exercises (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	workout_id INTEGER NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
	position   INTEGER NOT NULL DEFAULT 0,
	name       TEXT NOT NULL,
	sets       INTEGER NOT NULL DEFAULT 0,
	reps       INTEGER NOT NULL DEFAULT 0,
	weight_kg  REAL NOT NULL DEFAULT 0,
	note       TEXT NOT NULL DEFAULT '',
	-- Co było w planie (gdy trening startował z planu) — do porównania plan vs wykonanie.
	from_plan         INTEGER NOT NULL DEFAULT 0,
	planned_sets      INTEGER NOT NULL DEFAULT 0,
	planned_reps      INTEGER NOT NULL DEFAULT 0,
	planned_weight_kg REAL NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_wex_name ON workout_exercises(name COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_wex_workout ON workout_exercises(workout_id);

-- Pojedyncze serie (tryb „Trenuję teraz"); workout_exercises trzyma podsumowanie.
CREATE TABLE IF NOT EXISTS workout_sets (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	exercise_id INTEGER NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
	position    INTEGER NOT NULL DEFAULT 0,
	reps        INTEGER NOT NULL DEFAULT 0,
	weight_kg   REAL NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_sets_ex ON workout_sets(exercise_id);

-- Miejsca do trenowania (OpenStreetMap + dodane przez użytkowników). Wspólne dla wszystkich.
CREATE TABLE IF NOT EXISTS places (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	osm_key       TEXT UNIQUE,                  -- "node/123", NULL dla dodanych ręcznie
	name          TEXT NOT NULL DEFAULT '',
	kind          TEXT NOT NULL DEFAULT 'inne', -- silownia | boisko | hala | basen | stadion | bieznia | inne
	sport         TEXT NOT NULL DEFAULT '',
	lat           REAL NOT NULL,
	lon           REAL NOT NULL,
	address       TEXT NOT NULL DEFAULT '',
	website       TEXT NOT NULL DEFAULT '',
	phone         TEXT NOT NULL DEFAULT '',
	opening_hours TEXT NOT NULL DEFAULT '',
	created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
	created_at    TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_places_geo ON places(lat, lon);

CREATE TABLE IF NOT EXISTS place_reviews (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	place_id   INTEGER NOT NULL REFERENCES places(id) ON DELETE CASCADE,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	rating     INTEGER NOT NULL,               -- 1..5
	body       TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	UNIQUE (place_id, user_id)
);

-- Obszary już pobrane z OpenStreetMap (siatka ~5 km), żeby nie pytać Overpass za każdym razem.
CREATE TABLE IF NOT EXISTS place_tiles (
	tile       TEXT PRIMARY KEY,
	fetched_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	date       TEXT NOT NULL,
	kind       TEXT NOT NULL DEFAULT 'notatka', -- notatka | trener | cel
	title      TEXT NOT NULL DEFAULT '',
	body       TEXT NOT NULL DEFAULT '',
	pinned     INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_notes_user ON notes(user_id, date);
`
