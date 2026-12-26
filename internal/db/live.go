package db

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

// Tryb „Trenuję teraz": trening ze statusem 'live', do którego na bieżąco dopisuje się
// ćwiczenia i serie. Jeden trwający trening na osobę.

var ErrNotLive = errors.New("trening nie jest w toku")

// LiveWorkout zwraca trwający trening użytkownika (nil, gdy brak).
func LiveWorkout(d *sqlx.DB, userID int64) *models.Workout {
	var w models.Workout
	if err := d.Get(&w, workoutSelect+` WHERE w.user_id = ? AND w.status = 'live' ORDER BY w.id DESC LIMIT 1`, userID); err != nil {
		return nil
	}
	return &w
}

// StartLive zaczyna trening (albo zwraca już trwający). `ex` — ćwiczenia z planu (bez serii).
func StartLive(d *sqlx.DB, w models.Workout, ex []models.Exercise) (int64, error) {
	if cur := LiveWorkout(d, w.UserID); cur != nil {
		return cur.ID, nil
	}
	tx, err := d.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO workouts (user_id, date, title, kind, plan_id, plan_day, status, started_at)
		VALUES (?, ?, ?, ?, ?, ?, 'live', ?)`,
		w.UserID, w.Date, w.Title, w.Kind, planForUser(tx, w.UserID, w.PlanID), w.PlanDay, w.StartedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := insertExercises(tx, id, ex); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// liveOwned sprawdza, że trening należy do użytkownika i trwa.
func liveOwned(tx *sqlx.Tx, userID, workoutID int64) error {
	var status string
	err := tx.Get(&status, `SELECT status FROM workouts WHERE id = ? AND user_id = ?`, workoutID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "live" {
		return ErrNotLive
	}
	return nil
}

// AddLiveExercise dopisuje ćwiczenie na koniec trwającego treningu; zwraca jego id.
func AddLiveExercise(d *sqlx.DB, userID, workoutID int64, name, catalogID string) (int64, error) {
	tx, err := d.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := liveOwned(tx, userID, workoutID); err != nil {
		return 0, err
	}
	var pos int
	_ = tx.Get(&pos, `SELECT COALESCE(MAX(position), -1) + 1 FROM workout_exercises WHERE workout_id = ?`, workoutID)
	res, err := tx.Exec(`INSERT INTO workout_exercises (workout_id, position, name, catalog_id) VALUES (?, ?, ?, ?)`,
		workoutID, pos, name, catalogID)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, tx.Commit()
}

// exerciseOfLive sprawdza, że ćwiczenie należy do trwającego treningu użytkownika.
func exerciseOfLive(tx *sqlx.Tx, userID, workoutID, exerciseID int64) error {
	if err := liveOwned(tx, userID, workoutID); err != nil {
		return err
	}
	var n int
	_ = tx.Get(&n, `SELECT COUNT(*) FROM workout_exercises WHERE id = ? AND workout_id = ?`, exerciseID, workoutID)
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// refreshExercise przelicza podsumowanie ćwiczenia z jego serii.
func refreshExercise(tx *sqlx.Tx, exerciseID int64) error {
	var sets []models.Set
	if err := tx.Select(&sets, `SELECT * FROM workout_sets WHERE exercise_id = ? ORDER BY position, id`, exerciseID); err != nil {
		return err
	}
	n, reps, kg, vol := models.SummarizeSets(sets)
	_, err := tx.Exec(`UPDATE workout_exercises SET sets = ?, reps = ?, weight_kg = ?, volume_kg = ? WHERE id = ?`,
		n, reps, kg, vol, exerciseID)
	return err
}

func AddSet(d *sqlx.DB, userID, workoutID, exerciseID int64, reps int, kg float64) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := exerciseOfLive(tx, userID, workoutID, exerciseID); err != nil {
		return err
	}
	var pos int
	_ = tx.Get(&pos, `SELECT COALESCE(MAX(position), -1) + 1 FROM workout_sets WHERE exercise_id = ?`, exerciseID)
	if _, err := tx.Exec(`INSERT INTO workout_sets (exercise_id, position, reps, weight_kg) VALUES (?, ?, ?, ?)`,
		exerciseID, pos, reps, kg); err != nil {
		return err
	}
	if err := refreshExercise(tx, exerciseID); err != nil {
		return err
	}
	return tx.Commit()
}

func DeleteSet(d *sqlx.DB, userID, workoutID, setID int64) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exID int64
	if err := tx.Get(&exID, `SELECT exercise_id FROM workout_sets WHERE id = ?`, setID); err != nil {
		return ErrNotFound
	}
	if err := exerciseOfLive(tx, userID, workoutID, exID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM workout_sets WHERE id = ?`, setID); err != nil {
		return err
	}
	if err := refreshExercise(tx, exID); err != nil {
		return err
	}
	return tx.Commit()
}

func DeleteLiveExercise(d *sqlx.DB, userID, workoutID, exerciseID int64) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := exerciseOfLive(tx, userID, workoutID, exerciseID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM workout_exercises WHERE id = ?`, exerciseID); err != nil {
		return err
	}
	return tx.Commit()
}

// LastSetsOf: ostatnie wykonanie ćwiczenia (poza danym treningiem) — podpowiedź powtórzeń i ciężaru.
func LastSetsOf(d *sqlx.DB, userID, excludeWorkoutID int64, name string) *models.Exercise {
	var e models.Exercise
	err := d.Get(&e, `SELECT e.* FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
		WHERE w.user_id = ? AND w.status = 'done' AND w.id <> ? AND LOWER(TRIM(e.name)) = LOWER(TRIM(?)) AND e.sets > 0
		ORDER BY w.date DESC, w.id DESC LIMIT 1`, userID, excludeWorkoutID, name)
	if err != nil {
		return nil
	}
	ex := []models.Exercise{e}
	loadSets(d, ex)
	return &ex[0]
}

// RecentExerciseNames: ostatnio robione ćwiczenia (do szybkiego wyboru).
func RecentExerciseNames(d *sqlx.DB, userID int64, limit int) []struct {
	Name      string `db:"name"`
	CatalogID string `db:"catalog_id"`
} {
	var out []struct {
		Name      string `db:"name"`
		CatalogID string `db:"catalog_id"`
	}
	_ = d.Select(&out, `SELECT MIN(e.name) AS name, MAX(e.catalog_id) AS catalog_id
		FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
		WHERE w.user_id = ? GROUP BY LOWER(TRIM(e.name)) ORDER BY MAX(w.date) DESC, MAX(e.id) DESC LIMIT ?`, userID, limit)
	return out
}

// FinishLive kończy trening: czas z zegara, dane z ekranu podsumowania.
func FinishLive(d *sqlx.DB, w models.Workout) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := liveOwned(tx, w.UserID, w.ID); err != nil {
		return err
	}
	// Puste ćwiczenia (bez serii) z treningu bez planu nic nie wnoszą.
	_, _ = tx.Exec(`DELETE FROM workout_exercises WHERE workout_id = ? AND sets = 0 AND from_plan = 0`, w.ID)
	if _, err := tx.Exec(`UPDATE workouts SET status = 'done', ended_at = ?, title = ?, kind = ?, duration_min = ?,
		work_min = ?, feeling = ?, notes = ?, weight_before = ?, weight_after = ?, calories = ?, calories_auto = ?
		WHERE id = ? AND user_id = ?`,
		w.EndedAt, w.Title, w.Kind, w.DurationMin, w.WorkMin, w.Feeling, w.Notes, w.WeightBefore, w.WeightAfter,
		w.Calories, w.CaloriesAuto, w.ID, w.UserID); err != nil {
		return err
	}
	return tx.Commit()
}

// LiveWorkMinutes: szacowany czas pracy — ok. 1 min na każdą zapisaną serię (bez przerw).
func LiveWorkMinutes(ex []models.Exercise) int {
	total := 0.0
	for _, e := range ex {
		if len(e.SetList) == 0 {
			continue
		}
		total += float64(len(e.SetList)) * 1.0
	}
	return int(total + 0.5)
}

// MinutesSince: pełne minuty od chwili `startedAt` (RFC3339).
func MinutesSince(startedAt string, now time.Time) int {
	t, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		return 0
	}
	m := int(now.Sub(t).Minutes() + 0.5)
	if m < 0 {
		return 0
	}
	return m
}
