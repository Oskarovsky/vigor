// Package models: struktury danych Vigora (dziennik, plany, notatki).
package models

import (
	"database/sql"
	"strconv"
	"strings"
)

type User struct {
	ID           int64  `db:"id"`
	Email        string `db:"email"`
	PasswordHash string `db:"password_hash"`
	Name         string `db:"name"`
	IsCoach      bool   `db:"is_coach"`
	AIPrefs      string `db:"ai_prefs"`
	CreatedAt    string `db:"created_at"`
}

func (u User) DisplayName() string {
	if u.Name != "" {
		return u.Name
	}
	if i := strings.Index(u.Email, "@"); i > 0 {
		return u.Email[:i]
	}
	return u.Email
}

// Rodzaje treningu (klucz → etykieta + ikona).
var WorkoutKinds = []Kind{
	{"sila", "Siłownia", "🏋️"},
	{"bieganie", "Bieganie", "🏃"},
	{"rower", "Rower", "🚴"},
	{"plywanie", "Pływanie", "🏊"},
	{"sport", "Gra / sport", "⚽"},
	{"mobilnosc", "Mobilność / joga", "🧘"},
	{"inne", "Inne", "✨"},
}

// Rodzaje notatek.
var NoteKinds = []Kind{
	{"notatka", "Notatka", "📝"},
	{"trener", "Od trenera", "📣"},
	{"cel", "Cel", "🎯"},
}

type Kind struct {
	Key, Label, Icon string
}

func findKind(list []Kind, key string) Kind {
	for _, k := range list {
		if k.Key == key {
			return k
		}
	}
	return list[len(list)-1]
}

func ValidWorkoutKind(k string) string { return findKind(WorkoutKinds, k).Key }
func ValidNoteKind(k string) string {
	for _, n := range NoteKinds {
		if n.Key == k {
			return k
		}
	}
	return "notatka"
}

type Workout struct {
	ID          int64         `db:"id"`
	UserID      int64         `db:"user_id"`
	Date        string        `db:"date"`
	Title       string        `db:"title"`
	Kind        string        `db:"kind"`
	DurationMin int           `db:"duration_min"`
	Feeling     int           `db:"feeling"` // 0 = brak, 1..5
	Notes       string        `db:"notes"`
	PlanID      sql.NullInt64 `db:"plan_id"`
	CreatedAt   string        `db:"created_at"`

	// Pola wyliczane (z JOIN/podzapytań).
	PlanTitle sql.NullString `db:"plan_title"`
	ExCount   int            `db:"ex_count"`
}

func (w Workout) KindInfo() Kind { return findKind(WorkoutKinds, w.Kind) }

func (w Workout) FeelingIcon() string {
	if l := w.FeelingLabel(); l != "" {
		return strings.Fields(l)[0]
	}
	return ""
}

func (w Workout) FeelingLabel() string {
	switch w.Feeling {
	case 1:
		return "😫 ciężko"
	case 2:
		return "😕 słabo"
	case 3:
		return "🙂 ok"
	case 4:
		return "😀 dobrze"
	case 5:
		return "🔥 świetnie"
	}
	return ""
}

// Exercise: ćwiczenie w odbytym treningu.
type Exercise struct {
	ID        int64   `db:"id"`
	WorkoutID int64   `db:"workout_id"`
	Position  int     `db:"position"`
	Name      string  `db:"name"`
	Sets      int     `db:"sets"`
	Reps      int     `db:"reps"`
	WeightKg  float64 `db:"weight_kg"`
	Note      string  `db:"note"`
}

func (e Exercise) Summary() string { return setsSummary(e.Sets, e.Reps, e.WeightKg) }

type Plan struct {
	ID          int64  `db:"id"`
	UserID      int64  `db:"user_id"`
	Title       string `db:"title"`
	Goal        string `db:"goal"`
	Description string `db:"description"`
	Source      string `db:"source"` // manual | ai
	Active      bool   `db:"active"`
	CreatedAt   string `db:"created_at"`
	UpdatedAt   string `db:"updated_at"`

	ItemCount int `db:"item_count"`
	DayCount  int `db:"day_count"`
}

// PlanItem: ćwiczenie w planie, pogrupowane etykietą dnia („Dzień A", „Poniedziałek").
type PlanItem struct {
	ID       int64   `db:"id"`
	PlanID   int64   `db:"plan_id"`
	Position int     `db:"position"`
	DayLabel string  `db:"day_label"`
	Exercise string  `db:"exercise"`
	Sets     int     `db:"sets"`
	Reps     int     `db:"reps"`
	WeightKg float64 `db:"weight_kg"`
	Note     string  `db:"note"`
}

func (p PlanItem) Summary() string { return setsSummary(p.Sets, p.Reps, p.WeightKg) }

// PlanDay: elementy planu z jednym DayLabel (do wyświetlania).
type PlanDay struct {
	Label string
	Items []PlanItem
}

func GroupPlanDays(items []PlanItem) []PlanDay {
	var days []PlanDay
	idx := map[string]int{}
	for _, it := range items {
		i, ok := idx[it.DayLabel]
		if !ok {
			i = len(days)
			idx[it.DayLabel] = i
			days = append(days, PlanDay{Label: it.DayLabel})
		}
		days[i].Items = append(days[i].Items, it)
	}
	return days
}

type Note struct {
	ID        int64  `db:"id"`
	UserID    int64  `db:"user_id"`
	Date      string `db:"date"`
	Kind      string `db:"kind"`
	Title     string `db:"title"`
	Body      string `db:"body"`
	Pinned    bool   `db:"pinned"`
	CreatedAt string `db:"created_at"`
}

func (n Note) KindInfo() Kind { return findKind(NoteKinds, n.Kind) }

// Stats: podsumowanie na ekranie dziennika.
type Stats struct {
	WeekCount   int
	WeekMinutes int
	MonthCount  int
	Total       int
	Streak      int // dni z rzędu z treningiem (kończąc dziś lub wczoraj)
}

// FormatKg: 80 → "80", 82.5 → "82,5".
func FormatKg(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return strings.Replace(s, ".", ",", 1)
}

func setsSummary(sets, reps int, kg float64) string {
	var parts []string
	switch {
	case sets > 0 && reps > 0:
		parts = append(parts, strconv.Itoa(sets)+" × "+strconv.Itoa(reps))
	case sets > 0:
		parts = append(parts, strconv.Itoa(sets)+" "+plural(sets, "seria", "serie", "serii"))
	case reps > 0:
		parts = append(parts, strconv.Itoa(reps)+" powt.")
	}
	if kg > 0 {
		parts = append(parts, FormatKg(kg)+" kg")
	}
	return strings.Join(parts, " · ")
}

// plural: polska odmiana (1 seria, 2 serie, 5 serii, 22 serie).
func plural(n int, one, few, many string) string {
	if n == 1 {
		return one
	}
	if d, h := n%10, n%100; d >= 2 && d <= 4 && (h < 12 || h > 14) {
		return few
	}
	return many
}
