package db

import (
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

// Wszystkie zapytania filtrują po user_id — statystyki tylko z własnych treningów.

// WeekPoint: jeden tydzień (od poniedziałku) w statystykach.
type WeekPoint struct {
	Start    string // YYYY-MM-DD (poniedziałek)
	Count    int
	Minutes  int
	Calories int
	VolumeKg float64
}

// Period: sumy za okres (np. miesiąc) — do porównania z poprzednim.
type Period struct {
	Count    int     `db:"cnt"`
	Minutes  int     `db:"minutes"`
	WorkMin  int     `db:"work_min"`
	Calories int     `db:"calories"`
	VolumeKg float64 `db:"volume"`
}

type KindCount struct {
	Kind    string `db:"kind"`
	Count   int    `db:"cnt"`
	Minutes int    `db:"minutes"`
}

func (k KindCount) Info() models.Kind {
	for _, x := range models.WorkoutKinds {
		if x.Key == k.Kind {
			return x
		}
	}
	return models.WorkoutKinds[len(models.WorkoutKinds)-1]
}

// ExerciseTop: najczęstsze ćwiczenia z rekordem ciężaru.
type ExerciseTop struct {
	Name     string  `db:"name"`
	Times    int     `db:"times"`
	BestKg   float64 `db:"best_kg"`
	LastDate string  `db:"last_date"`
}

// ExerciseEntry: jedno wykonanie ćwiczenia w historii.
type ExerciseEntry struct {
	models.Exercise
	Date      string `db:"date"`
	WorkoutID int64  `db:"wid"`
}

type WeightPoint struct {
	Date string  `db:"date"`
	Kg   float64 `db:"kg"`
}

func monday(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return t.AddDate(0, 0, -(int(t.Weekday()+6) % 7))
}

// WeeklySeries: ostatnie `weeks` tygodni (najstarszy pierwszy), także puste.
func WeeklySeries(d *sqlx.DB, userID int64, today time.Time, weeks int) []WeekPoint {
	start := monday(today).AddDate(0, 0, -7*(weeks-1))
	out := make([]WeekPoint, weeks)
	idx := map[string]int{}
	for i := range out {
		s := start.AddDate(0, 0, 7*i).Format("2006-01-02")
		out[i].Start = s
		idx[s] = i
	}
	rows := []struct {
		Date     string  `db:"date"`
		Minutes  int     `db:"duration_min"`
		Calories int     `db:"calories"`
		Volume   float64 `db:"volume"`
	}{}
	_ = d.Select(&rows, `SELECT w.date, w.duration_min, w.calories,
		(SELECT COALESCE(SUM(e.volume_kg),0) FROM workout_exercises e WHERE e.workout_id = w.id) AS volume
		FROM workouts w WHERE w.user_id = ? AND w.status = 'done' AND w.date >= ? AND w.date <= ?`,
		userID, start.Format("2006-01-02"), today.Format("2006-01-02"))
	for _, r := range rows {
		t, err := time.ParseInLocation("2006-01-02", r.Date, today.Location())
		if err != nil {
			continue
		}
		if i, ok := idx[monday(t).Format("2006-01-02")]; ok {
			out[i].Count++
			out[i].Minutes += r.Minutes
			out[i].Calories += r.Calories
			out[i].VolumeKg += r.Volume
		}
	}
	return out
}

// PeriodTotals: sumy w przedziale dat [from, to].
func PeriodTotals(d *sqlx.DB, userID int64, from, to string) Period {
	var p Period
	_ = d.Get(&p, `SELECT COUNT(*) AS cnt, COALESCE(SUM(duration_min),0) AS minutes, COALESCE(SUM(work_min),0) AS work_min,
		COALESCE(SUM(calories),0) AS calories,
		COALESCE(SUM((SELECT COALESCE(SUM(e.volume_kg),0) FROM workout_exercises e WHERE e.workout_id = w.id)),0) AS volume
		FROM workouts w WHERE w.user_id = ? AND w.status = 'done' AND w.date >= ? AND w.date <= ?`, userID, from, to)
	return p
}

func KindBreakdown(d *sqlx.DB, userID int64, from string) []KindCount {
	var out []KindCount
	_ = d.Select(&out, `SELECT kind, COUNT(*) AS cnt, COALESCE(SUM(duration_min),0) AS minutes FROM workouts
		WHERE user_id = ? AND status = 'done' AND date >= ? GROUP BY kind ORDER BY cnt DESC`, userID, from)
	return out
}

func TopExercises(d *sqlx.DB, userID int64, limit int) []ExerciseTop {
	var out []ExerciseTop
	_ = d.Select(&out, `SELECT MIN(e.name) AS name, COUNT(*) AS times, MAX(e.weight_kg) AS best_kg, MAX(w.date) AS last_date
		FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
		WHERE w.user_id = ? AND w.status = 'done' GROUP BY LOWER(TRIM(e.name)) ORDER BY times DESC, last_date DESC LIMIT ?`, userID, limit)
	return out
}

// ExerciseHistory: wszystkie wykonania ćwiczenia (bez względu na wielkość liter), najstarsze pierwsze.
func ExerciseHistory(d *sqlx.DB, userID int64, name string) []ExerciseEntry {
	var out []ExerciseEntry
	_ = d.Select(&out, `SELECT e.*, w.date AS date, w.id AS wid FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
		WHERE w.user_id = ? AND w.status = 'done' AND LOWER(TRIM(e.name)) = ? ORDER BY w.date, w.id, e.position`,
		userID, strings.ToLower(strings.TrimSpace(name)))
	return out
}

// PreviousExercises: dla każdej nazwy ćwiczenia — ostatnie wykonanie przed danym treningiem.
func PreviousExercises(d *sqlx.DB, userID int64, w *models.Workout, names []string) map[string]ExerciseEntry {
	out := map[string]ExerciseEntry{}
	for _, n := range names {
		key := strings.ToLower(strings.TrimSpace(n))
		if _, done := out[key]; done {
			continue
		}
		var e ExerciseEntry
		err := d.Get(&e, `SELECT e.*, w.date AS date, w.id AS wid FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
			WHERE w.user_id = ? AND w.status = 'done' AND LOWER(TRIM(e.name)) = ? AND w.id <> ? AND (w.date < ? OR (w.date = ? AND w.id < ?))
			ORDER BY w.date DESC, w.id DESC, e.position LIMIT 1`, userID, key, w.ID, w.Date, w.Date, w.ID)
		if err == nil {
			out[key] = e
		}
	}
	return out
}

// WeightSeries: waga ciała z treningów (przed, a gdy brak — po), max jeden punkt na dzień.
func WeightSeries(d *sqlx.DB, userID int64, from string) []WeightPoint {
	var out []WeightPoint
	_ = d.Select(&out, `SELECT date, MAX(CASE WHEN weight_before > 0 THEN weight_before ELSE weight_after END) AS kg
		FROM workouts WHERE user_id = ? AND status = 'done' AND date >= ? AND (weight_before > 0 OR weight_after > 0)
		GROUP BY date ORDER BY date`, userID, from)
	return out
}

// PlanDayItems: ćwiczenia z dnia planu (do wykrycia pominiętych) — tylko z własnego planu.
func PlanDayItems(d *sqlx.DB, userID, planID int64, day string) []models.PlanItem {
	var out []models.PlanItem
	_ = d.Select(&out, `SELECT i.* FROM plan_items i JOIN plans p ON p.id = i.plan_id
		WHERE p.user_id = ? AND i.plan_id = ? AND i.day_label = ? ORDER BY i.position`, userID, planID, day)
	return out
}
