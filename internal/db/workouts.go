package db

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

// ErrNotFound: rekord nie istnieje albo należy do kogoś innego.
var ErrNotFound = errors.New("nie znaleziono")

const workoutSelect = `
SELECT w.*, p.title AS plan_title,
       (SELECT COUNT(*) FROM workout_exercises e WHERE e.workout_id = w.id) AS ex_count,
       (SELECT COALESCE(SUM(e.volume_kg), 0) FROM workout_exercises e WHERE e.workout_id = w.id) AS volume_kg
FROM workouts w LEFT JOIN plans p ON p.id = w.plan_id`

// planForUser zwraca plan_id tylko, jeśli plan należy do użytkownika (inaczej NULL).
func planForUser(tx *sqlx.Tx, userID int64, planID sql.NullInt64) sql.NullInt64 {
	if !planID.Valid {
		return planID
	}
	var n int
	_ = tx.Get(&n, `SELECT COUNT(*) FROM plans WHERE id = ? AND user_id = ?`, planID.Int64, userID)
	if n == 0 {
		return sql.NullInt64{}
	}
	return planID
}

func insertExercises(tx *sqlx.Tx, workoutID int64, ex []models.Exercise) error {
	for i, e := range ex {
		vol := float64(e.Sets*e.Reps) * e.WeightKg
		if len(e.SetList) > 0 {
			_, _, _, vol = models.SummarizeSets(e.SetList)
		}
		res, err := tx.Exec(`INSERT INTO workout_exercises (workout_id, position, name, sets, reps, weight_kg, note,
			from_plan, planned_sets, planned_reps, planned_weight_kg, catalog_id, volume_kg)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			workoutID, i, e.Name, e.Sets, e.Reps, e.WeightKg, e.Note,
			e.FromPlan, e.PlannedSets, e.PlannedReps, e.PlannedWeightKg, e.CatalogID, vol)
		if err != nil {
			return err
		}
		exID, _ := res.LastInsertId()
		for j, s := range e.SetList {
			if _, err := tx.Exec(`INSERT INTO workout_sets (exercise_id, position, reps, weight_kg) VALUES (?, ?, ?, ?)`,
				exID, j, s.Reps, s.WeightKg); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadSets dopina serie do ćwiczeń.
func loadSets(d *sqlx.DB, ex []models.Exercise) {
	if len(ex) == 0 {
		return
	}
	idx := map[int64]int{}
	ids := make([]any, len(ex))
	for i, e := range ex {
		idx[e.ID] = i
		ids[i] = e.ID
	}
	q, args, err := sqlx.In(`SELECT * FROM workout_sets WHERE exercise_id IN (?) ORDER BY position, id`, ids)
	if err != nil {
		return
	}
	var sets []models.Set
	if err := d.Select(&sets, d.Rebind(q), args...); err != nil {
		return
	}
	for _, s := range sets {
		i := idx[s.ExerciseID]
		ex[i].SetList = append(ex[i].SetList, s)
	}
}

func CreateWorkout(d *sqlx.DB, w models.Workout, ex []models.Exercise) (int64, error) {
	tx, err := d.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO workouts (user_id, date, title, kind, duration_min, work_min, feeling, notes,
		weight_before, weight_after, calories, calories_auto, plan_id, plan_day)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.UserID, w.Date, w.Title, w.Kind, w.DurationMin, w.WorkMin, w.Feeling, w.Notes,
		w.WeightBefore, w.WeightAfter, w.Calories, w.CaloriesAuto, planForUser(tx, w.UserID, w.PlanID), w.PlanDay)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := insertExercises(tx, id, ex); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func UpdateWorkout(d *sqlx.DB, w models.Workout, ex []models.Exercise) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE workouts SET date = ?, title = ?, kind = ?, duration_min = ?, work_min = ?, feeling = ?,
		notes = ?, weight_before = ?, weight_after = ?, calories = ?, calories_auto = ?, plan_id = ?, plan_day = ?
		WHERE id = ? AND user_id = ?`,
		w.Date, w.Title, w.Kind, w.DurationMin, w.WorkMin, w.Feeling, w.Notes, w.WeightBefore, w.WeightAfter,
		w.Calories, w.CaloriesAuto, planForUser(tx, w.UserID, w.PlanID), w.PlanDay, w.ID, w.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(`DELETE FROM workout_exercises WHERE workout_id = ?`, w.ID); err != nil {
		return err
	}
	if err := insertExercises(tx, w.ID, ex); err != nil {
		return err
	}
	return tx.Commit()
}

func GetWorkout(d *sqlx.DB, userID, id int64) (*models.Workout, []models.Exercise, error) {
	var w models.Workout
	if err := d.Get(&w, workoutSelect+` WHERE w.id = ? AND w.user_id = ?`, id, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	var ex []models.Exercise
	err := d.Select(&ex, `SELECT * FROM workout_exercises WHERE workout_id = ? ORDER BY position, id`, id)
	loadSets(d, ex)
	return &w, ex, err
}

func ListWorkouts(d *sqlx.DB, userID int64, limit int) ([]models.Workout, error) {
	var ws []models.Workout
	err := d.Select(&ws, workoutSelect+` WHERE w.user_id = ? AND w.status = 'done' ORDER BY w.date DESC, w.id DESC LIMIT ?`, userID, limit)
	return ws, err
}

func DeleteWorkout(d *sqlx.DB, userID, id int64) error {
	res, err := d.Exec(`DELETE FROM workouts WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// WorkoutStats liczy podsumowanie względem dnia `today` (czas lokalny).
func WorkoutStats(d *sqlx.DB, userID int64, today time.Time) models.Stats {
	var s models.Stats
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	wd := int(today.Weekday()+6) % 7 // poniedziałek = 0
	weekStart := day(today.AddDate(0, 0, -wd))
	monthStart := day(time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()))

	_ = d.Get(&s.Total, `SELECT COUNT(*) FROM workouts WHERE user_id = ? AND status = 'done'`, userID)
	_ = d.QueryRow(`SELECT COUNT(*), COALESCE(SUM(duration_min), 0) FROM workouts WHERE user_id = ? AND status = 'done' AND date >= ? AND date <= ?`,
		userID, weekStart, day(today)).Scan(&s.WeekCount, &s.WeekMinutes)
	_ = d.Get(&s.MonthCount, `SELECT COUNT(*) FROM workouts WHERE user_id = ? AND status = 'done' AND date >= ? AND date <= ?`,
		userID, monthStart, day(today))

	var dates []string
	_ = d.Select(&dates, `SELECT DISTINCT date FROM workouts WHERE user_id = ? AND status = 'done' AND status = 'done' AND date <= ? ORDER BY date DESC LIMIT 400`,
		userID, day(today))
	has := map[string]bool{}
	for _, x := range dates {
		has[x] = true
	}
	cur := today
	if !has[day(cur)] {
		cur = cur.AddDate(0, 0, -1) // seria trwa, jeśli wczoraj był trening
	}
	for has[day(cur)] {
		s.Streak++
		cur = cur.AddDate(0, 0, -1)
	}
	return s
}
