// Package models: struktury danych Vigora (dziennik, plany, notatki).
package models

import (
	"database/sql"
	"strconv"
	"strings"
)

type User struct {
	ID           int64   `db:"id"`
	Email        string  `db:"email"`
	PasswordHash string  `db:"password_hash"`
	Name         string  `db:"name"`
	IsCoach      bool    `db:"is_coach"`
	AIPrefs      string  `db:"ai_prefs"`
	WeightKg     float64 `db:"weight_kg"`
	CreatedAt    string  `db:"created_at"`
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
	ID           int64         `db:"id"`
	UserID       int64         `db:"user_id"`
	Date         string        `db:"date"`
	Title        string        `db:"title"`
	Kind         string        `db:"kind"`
	DurationMin  int           `db:"duration_min"`
	WorkMin      int           `db:"work_min"`
	Feeling      int           `db:"feeling"` // 0 = brak, 1..5
	Notes        string        `db:"notes"`
	WeightBefore float64       `db:"weight_before"`
	WeightAfter  float64       `db:"weight_after"`
	Calories     int           `db:"calories"`
	CaloriesAuto bool          `db:"calories_auto"`
	PlanID       sql.NullInt64 `db:"plan_id"`
	PlanDay      string        `db:"plan_day"`
	Status       string        `db:"status"` // done | live
	StartedAt    string        `db:"started_at"`
	EndedAt      string        `db:"ended_at"`
	CreatedAt    string        `db:"created_at"`

	// Pola wyliczane (z JOIN/podzapytań).
	PlanTitle sql.NullString `db:"plan_title"`
	ExCount   int            `db:"ex_count"`
	VolumeKg  float64        `db:"volume_kg"` // tonaż: suma serie × powt. × kg
}

// WeightDiff: zmiana wagi ciała po treningu (ujemna = spadek); ok=false, gdy brak danych.
func (w Workout) WeightDiff() (float64, bool) {
	if w.WeightBefore > 0 && w.WeightAfter > 0 {
		return w.WeightAfter - w.WeightBefore, true
	}
	return 0, false
}

func (w Workout) WeightDiffLabel() string {
	d, ok := w.WeightDiff()
	if !ok {
		return ""
	}
	sign := "+"
	if d < 0 {
		sign = "−"
		d = -d
	}
	return sign + FormatKg(d) + " kg"
}

// MET (wydatek energetyczny) dla rodzaju treningu — wartości z Compendium of Physical Activities.
var kindMET = map[string]float64{
	"sila": 5.0, "bieganie": 9.0, "rower": 7.5, "plywanie": 7.0, "sport": 7.0, "mobilnosc": 2.5, "inne": 4.5,
}

// DefaultBodyKg: waga przyjmowana do szacunku kalorii, gdy jej nie znamy.
const DefaultBodyKg = 75.0

// EstimateCalories: kcal ≈ MET × waga [kg] × czas [h]. Czas: cały trening (przerwy liczone
// niższym MET już w uśrednionej wartości). Zwraca 0, gdy brak czasu.
func EstimateCalories(kind string, minutes int, bodyKg float64) int {
	if minutes <= 0 {
		return 0
	}
	if bodyKg <= 0 {
		bodyKg = DefaultBodyKg
	}
	met, ok := kindMET[kind]
	if !ok {
		met = kindMET["inne"]
	}
	return int(met*bodyKg*float64(minutes)/60 + 0.5)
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

	FromPlan        bool    `db:"from_plan"`
	PlannedSets     int     `db:"planned_sets"`
	PlannedReps     int     `db:"planned_reps"`
	PlannedWeightKg float64 `db:"planned_weight_kg"`
	CatalogID       string  `db:"catalog_id"`
	VolumeKg        float64 `db:"volume_kg"`

	SetList []Set `db:"-"` // pojedyncze serie (gdy zapisywane na bieżąco)
}

// Set: jedna seria ćwiczenia.
type Set struct {
	ID         int64   `db:"id"`
	ExerciseID int64   `db:"exercise_id"`
	Position   int     `db:"position"`
	Reps       int     `db:"reps"`
	WeightKg   float64 `db:"weight_kg"`
	CreatedAt  string  `db:"created_at"`
}

func (s Set) Label() string {
	switch {
	case s.WeightKg > 0 && s.Reps > 0:
		return strconv.Itoa(s.Reps) + " × " + FormatKg(s.WeightKg) + " kg"
	case s.Reps > 0:
		return strconv.Itoa(s.Reps) + " powt."
	case s.WeightKg > 0:
		return FormatKg(s.WeightKg) + " kg"
	}
	return "—"
}

// SummarizeSets: podsumowanie serii → liczba serii, powtórzenia i ciężar serii najcięższej, tonaż.
func SummarizeSets(sets []Set) (n, reps int, kg, volume float64) {
	for _, s := range sets {
		n++
		volume += float64(s.Reps) * s.WeightKg
		if s.WeightKg > kg || (s.WeightKg == kg && s.Reps > reps) {
			kg, reps = s.WeightKg, s.Reps
		}
	}
	return
}

// SetsDetail: "8x60;8x60;6x65" — zapis serii w ukrytym polu formularza edycji.
func SetsDetail(sets []Set) string {
	parts := make([]string, len(sets))
	for i, s := range sets {
		parts[i] = strconv.Itoa(s.Reps) + "x" + strconv.FormatFloat(s.WeightKg, 'f', -1, 64)
	}
	return strings.Join(parts, ";")
}

func ParseSetsDetail(s string) []Set {
	var out []Set
	for _, p := range strings.Split(s, ";") {
		a, b, ok := strings.Cut(strings.TrimSpace(p), "x")
		if !ok {
			continue
		}
		r, err1 := strconv.Atoi(a)
		kg, err2 := strconv.ParseFloat(b, 64)
		if err1 != nil || err2 != nil || r < 0 || kg < 0 {
			continue
		}
		out = append(out, Set{Reps: r, WeightKg: kg})
		if len(out) >= 50 {
			break
		}
	}
	return out
}

func (e Exercise) SetsLine() string {
	labels := make([]string, len(e.SetList))
	for i, s := range e.SetList {
		labels[i] = s.Label()
	}
	return strings.Join(labels, ", ")
}

func (e Exercise) Summary() string { return setsSummary(e.Sets, e.Reps, e.WeightKg) }
func (e Exercise) PlannedSummary() string {
	return setsSummary(e.PlannedSets, e.PlannedReps, e.PlannedWeightKg)
}

// Volume: tonaż ćwiczenia — z zapisanych serii, a bez nich serie × powtórzenia × kg.
func (e Exercise) Volume() float64 {
	if e.VolumeKg > 0 {
		return e.VolumeKg
	}
	return float64(e.Sets*e.Reps) * e.WeightKg
}
func (e Exercise) PlannedVolume() float64 {
	return float64(e.PlannedSets*e.PlannedReps) * e.PlannedWeightKg
}

// VsPlan: "up" | "same" | "down" — wykonanie względem planu (ciężar, potem objętość).
func (e Exercise) VsPlan() string {
	if !e.FromPlan {
		return ""
	}
	return compare(e.WeightKg, e.PlannedWeightKg, float64(e.Sets*e.Reps), float64(e.PlannedSets*e.PlannedReps))
}

// VsPrev: wykonanie względem poprzedniego razu tego samego ćwiczenia.
func (e Exercise) VsPrev(prev Exercise) string {
	return compare(e.WeightKg, prev.WeightKg, float64(e.Sets*e.Reps), float64(prev.Sets*prev.Reps))
}

func compare(kg, kg0, reps, reps0 float64) string {
	switch {
	case kg > kg0:
		return "up"
	case kg < kg0:
		return "down"
	case reps > reps0:
		return "up"
	case reps < reps0:
		return "down"
	}
	return "same"
}

// OneRepMax: szacowany ciężar maksymalny na 1 powtórzenie (wzór Epleya); 0, gdy brak ciężaru.
func (e Exercise) OneRepMax() float64 {
	if e.WeightKg <= 0 || e.Reps <= 0 {
		return 0
	}
	if e.Reps == 1 {
		return e.WeightKg
	}
	return e.WeightKg * (1 + float64(e.Reps)/30)
}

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
