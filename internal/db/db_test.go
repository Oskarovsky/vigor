package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

func testDB(t *testing.T) *sqlx.DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func mkUser(t *testing.T, d *sqlx.DB, email string) int64 {
	t.Helper()
	id, err := CreateUser(d, email, "x", "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Dane jednego użytkownika są niewidoczne i nieedytowalne dla drugiego.
func TestOwnershipIsolation(t *testing.T) {
	d := testDB(t)
	a, b := mkUser(t, d, "a@x.pl"), mkUser(t, d, "b@x.pl")

	pid, err := CreatePlan(d, models.Plan{UserID: a, Title: "Plan A"}, []models.PlanItem{{DayLabel: "A", Exercise: "Przysiad"}})
	if err != nil {
		t.Fatal(err)
	}
	wid, err := CreateWorkout(d, models.Workout{UserID: a, Date: "2026-12-20", Title: "T", Kind: "sila",
		PlanID: sql.NullInt64{Int64: pid, Valid: true}}, []models.Exercise{{Name: "Przysiad", Sets: 3, Reps: 5}})
	if err != nil {
		t.Fatal(err)
	}
	nid, _ := CreateNote(d, models.Note{UserID: a, Date: "2026-12-20", Kind: "trener", Body: "x", Pinned: true})

	if _, _, err := GetWorkout(d, b, wid); err != ErrNotFound {
		t.Errorf("B widzi trening A: %v", err)
	}
	if _, _, err := GetPlan(d, b, pid); err != ErrNotFound {
		t.Errorf("B widzi plan A: %v", err)
	}
	if _, err := GetNote(d, b, nid); err != ErrNotFound {
		t.Errorf("B widzi notatkę A: %v", err)
	}
	if ws, _ := ListWorkouts(d, b, 10); len(ws) != 0 {
		t.Errorf("lista B zawiera cudze treningi")
	}
	if ps, _ := ListPlans(d, b); len(ps) != 0 {
		t.Errorf("lista B zawiera cudze plany")
	}
	if ns, _ := ListNotes(d, b, ""); len(ns) != 0 {
		t.Errorf("lista B zawiera cudze notatki")
	}
	if err := UpdateWorkout(d, models.Workout{ID: wid, UserID: b, Date: "2026-12-20", Kind: "sila"}, nil); err != ErrNotFound {
		t.Errorf("B edytuje trening A: %v", err)
	}
	if err := UpdatePlan(d, models.Plan{ID: pid, UserID: b, Title: "hack"}, nil); err != ErrNotFound {
		t.Errorf("B edytuje plan A: %v", err)
	}
	if err := DeleteWorkout(d, b, wid); err != ErrNotFound {
		t.Errorf("B usuwa trening A: %v", err)
	}
	if err := DeletePlan(d, b, pid); err != ErrNotFound {
		t.Errorf("B usuwa plan A: %v", err)
	}
	if err := DeleteNote(d, b, nid); err != ErrNotFound {
		t.Errorf("B usuwa notatkę A: %v", err)
	}
	// B nie może podpiąć swojego treningu pod plan A.
	bw, _ := CreateWorkout(d, models.Workout{UserID: b, Date: "2026-12-20", Kind: "sila",
		PlanID: sql.NullInt64{Int64: pid, Valid: true}}, nil)
	if w, _, _ := GetWorkout(d, b, bw); w.PlanID.Valid {
		t.Errorf("trening B podpięty pod cudzy plan")
	}

	// A nadal ma wszystko.
	w, ex, err := GetWorkout(d, a, wid)
	if err != nil || len(ex) != 1 || w.PlanTitle.String != "Plan A" {
		t.Fatalf("A traci dane: %v %v %+v", err, ex, w)
	}
}

func TestWorkoutStatsStreak(t *testing.T) {
	d := testDB(t)
	u := mkUser(t, d, "s@x.pl")
	today := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) // sobota
	for _, day := range []string{"2026-12-25", "2026-12-24", "2026-12-23", "2026-12-20"} {
		if _, err := CreateWorkout(d, models.Workout{UserID: u, Date: day, Kind: "sila", DurationMin: 30}, nil); err != nil {
			t.Fatal(err)
		}
	}
	s := WorkoutStats(d, u, today)
	if s.Streak != 3 {
		t.Errorf("seria = %d, chcę 3 (wczoraj, przedwczoraj, 3 dni temu)", s.Streak)
	}
	if s.WeekCount != 3 || s.WeekMinutes != 90 { // tydzień od pon. 21.12
		t.Errorf("tydzień = %d / %d min", s.WeekCount, s.WeekMinutes)
	}
	if s.MonthCount != 4 || s.Total != 4 {
		t.Errorf("miesiąc = %d, razem = %d", s.MonthCount, s.Total)
	}
}

func TestUpdateWorkoutReplacesExercises(t *testing.T) {
	d := testDB(t)
	u := mkUser(t, d, "e@x.pl")
	id, _ := CreateWorkout(d, models.Workout{UserID: u, Date: "2026-12-01", Kind: "sila"},
		[]models.Exercise{{Name: "A"}, {Name: "B"}})
	if err := UpdateWorkout(d, models.Workout{ID: id, UserID: u, Date: "2026-12-02", Kind: "bieganie", Title: "Bieg"},
		[]models.Exercise{{Name: "C", WeightKg: 82.5}}); err != nil {
		t.Fatal(err)
	}
	w, ex, _ := GetWorkout(d, u, id)
	if w.Date != "2026-12-02" || w.Kind != "bieganie" || len(ex) != 1 || ex[0].Name != "C" || ex[0].WeightKg != 82.5 {
		t.Fatalf("po edycji: %+v %+v", w, ex)
	}
}
