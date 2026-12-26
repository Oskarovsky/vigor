package web

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Oskarovsky/vigor/internal/db"
	"github.com/Oskarovsky/vigor/internal/models"
)

// ---------- Podgląd treningu: plan vs wykonanie, porównanie z poprzednim razem ----------

type exView struct {
	models.Exercise
	Prev    *db.ExerciseEntry
	VsPrev  string
	History string // link do historii ćwiczenia
}

type workoutView struct {
	Workout       *models.Workout
	Exercises     []exView
	Skipped       []models.PlanItem // ćwiczenia z dnia planu, których nie zrobiono
	FromPlan      int
	PlanUp        int
	PlanSame      int
	PlanDown      int
	PlannedVolume float64
	DoneVolume    float64
}

func buildWorkoutView(s *Server, uid int64, w *models.Workout, ex []models.Exercise) workoutView {
	v := workoutView{Workout: w}
	names := make([]string, len(ex))
	for i, e := range ex {
		names[i] = e.Name
	}
	prev := db.PreviousExercises(s.d, uid, w, names)
	done := map[string]bool{}
	for _, e := range ex {
		key := strings.ToLower(strings.TrimSpace(e.Name))
		done[key] = true
		item := exView{Exercise: e, History: "/stats/exercise?name=" + urlQuery(e.Name)}
		if p, ok := prev[key]; ok {
			p := p
			item.Prev = &p
			item.VsPrev = e.VsPrev(p.Exercise)
		}
		v.DoneVolume += e.Volume()
		if e.FromPlan {
			v.FromPlan++
			v.PlannedVolume += e.PlannedVolume()
			switch e.VsPlan() {
			case "up":
				v.PlanUp++
			case "down":
				v.PlanDown++
			default:
				v.PlanSame++
			}
		}
		v.Exercises = append(v.Exercises, item)
	}
	if w.PlanID.Valid && w.PlanDay != "" {
		for _, it := range db.PlanDayItems(s.d, uid, w.PlanID.Int64, w.PlanDay) {
			if !done[strings.ToLower(strings.TrimSpace(it.Exercise))] {
				v.Skipped = append(v.Skipped, it)
			}
		}
	}
	return v
}

// ---------- Statystyki ----------

type bar struct {
	Label  string
	Value  float64
	Text   string
	Height int // % wysokości
	Now    bool
}

func bars(points []db.WeekPoint, val func(db.WeekPoint) float64, text func(float64) string) []bar {
	max := 0.0
	for _, p := range points {
		max = math.Max(max, val(p))
	}
	out := make([]bar, len(points))
	for i, p := range points {
		v := val(p)
		h := 0
		if max > 0 {
			h = int(v / max * 100)
			if v > 0 && h < 3 {
				h = 3
			}
		}
		t, _ := time.Parse("2006-01-02", p.Start)
		out[i] = bar{Label: fmt.Sprintf("%d.%02d", t.Day(), int(t.Month())), Value: v, Text: text(v), Height: h, Now: i == len(points)-1}
	}
	return out
}

// linePath: punkty (y) → ścieżka SVG w polu w×h z marginesem; zwraca path, punkty i zakres.
type linePoint struct {
	X, Y  float64
	Label string
	Text  string
}

type lineChart struct {
	Path     string
	Points   []linePoint
	Min, Max string
	W, H     int
}

func makeLine(labels []string, values []float64, text func(float64) string) *lineChart {
	if len(values) == 0 {
		return nil
	}
	const w, h, pad = 320.0, 120.0, 10.0
	lo, hi := values[0], values[0]
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	c := &lineChart{W: int(w), H: int(h), Min: text(lo), Max: text(hi)}
	span := hi - lo
	if span == 0 { // płaska linia na środku
		span = 1
		lo -= 0.5
	}
	var sb strings.Builder
	for i, v := range values {
		x := pad
		if len(values) > 1 {
			x = pad + float64(i)*(w-2*pad)/float64(len(values)-1)
		} else {
			x = w / 2
		}
		y := h - pad - (v-lo)/span*(h-2*pad)
		if i == 0 {
			fmt.Fprintf(&sb, "M%.1f %.1f", x, y)
		} else {
			fmt.Fprintf(&sb, " L%.1f %.1f", x, y)
		}
		c.Points = append(c.Points, linePoint{X: x, Y: y, Label: labels[i], Text: text(v)})
	}
	c.Path = sb.String()
	return c
}

func kgText(v float64) string { return models.FormatKg(math.Round(v*10)/10) + " kg" }

func tonText(v float64) string {
	if v >= 1000 {
		return models.FormatKg(math.Round(v/100)/10) + " t"
	}
	return models.FormatKg(math.Round(v)) + " kg"
}

type delta struct {
	Now, Prev string
	Dir       string // up | down | same
	Pct       string
}

func mkDelta(now, prev float64, text func(float64) string) delta {
	d := delta{Now: text(now), Prev: text(prev), Dir: "same"}
	if now > prev {
		d.Dir = "up"
	} else if now < prev {
		d.Dir = "down"
	}
	if prev > 0 {
		d.Pct = fmt.Sprintf("%+.0f%%", (now-prev)/prev*100)
	}
	return d
}

func (s *Server) statsPage(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	today := s.today()
	weeks := db.WeeklySeries(s.d, uid, today, 12)

	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	prevStart := monthStart.AddDate(0, -1, 0)
	// Ten sam odcinek poprzedniego miesiąca (1..dziś), żeby porównanie było uczciwe.
	prevEnd := prevStart.AddDate(0, 0, today.Day()-1)
	if prevEnd.After(monthStart.AddDate(0, 0, -1)) {
		prevEnd = monthStart.AddDate(0, 0, -1)
	}
	const f = "2006-01-02"
	cur := db.PeriodTotals(s.d, uid, monthStart.Format(f), today.Format(f))
	prev := db.PeriodTotals(s.d, uid, prevStart.Format(f), prevEnd.Format(f))
	num := func(v float64) string { return fmt.Sprintf("%.0f", v) }

	weights := db.WeightSeries(s.d, uid, today.AddDate(0, -6, 0).Format(f))
	var wl []string
	var wv []float64
	for _, p := range weights {
		wl = append(wl, datePL(p.Date))
		wv = append(wv, p.Kg)
	}

	kinds := db.KindBreakdown(s.d, uid, today.AddDate(0, 0, -90).Format(f))
	maxKind := 0
	for _, k := range kinds {
		maxKind = max(maxKind, k.Count)
	}

	s.render(w, r, "stats", page{Title: "Statystyki", Nav: "stats", Data: map[string]any{
		"Weeks":       weeks,
		"BarsCount":   bars(weeks, func(p db.WeekPoint) float64 { return float64(p.Count) }, num),
		"BarsMinutes": bars(weeks, func(p db.WeekPoint) float64 { return float64(p.Minutes) }, func(v float64) string { return hoursText(int(v)) }),
		"BarsKcal":    bars(weeks, func(p db.WeekPoint) float64 { return float64(p.Calories) }, func(v float64) string { return num(v) + " kcal" }),
		"BarsVolume":  bars(weeks, func(p db.WeekPoint) float64 { return p.VolumeKg }, tonText),
		"Month": map[string]delta{
			"Count":    mkDelta(float64(cur.Count), float64(prev.Count), num),
			"Minutes":  mkDelta(float64(cur.Minutes), float64(prev.Minutes), func(v float64) string { return hoursText(int(v)) }),
			"WorkMin":  mkDelta(float64(cur.WorkMin), float64(prev.WorkMin), func(v float64) string { return hoursText(int(v)) }),
			"Calories": mkDelta(float64(cur.Calories), float64(prev.Calories), func(v float64) string { return num(v) + " kcal" }),
			"Volume":   mkDelta(cur.VolumeKg, prev.VolumeKg, tonText),
		},
		"MonthName": monthsNom[today.Month()-1],
		"Weight":    makeLine(wl, wv, kgText),
		"Weights":   weights,
		"Kinds":     kinds,
		"MaxKind":   maxKind,
		"Top":       db.TopExercises(s.d, uid, 12),
		"Total":     db.WorkoutStats(s.d, uid, today),
	}})
}

var monthsNom = []string{"styczeń", "luty", "marzec", "kwiecień", "maj", "czerwiec", "lipiec",
	"sierpień", "wrzesień", "październik", "listopad", "grudzień"}

func (s *Server) exerciseStats(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	name := clip(r.URL.Query().Get("name"), 120)
	hist := db.ExerciseHistory(s.d, uid, name)
	if name == "" || len(hist) == 0 {
		s.notFound(w, r)
		return
	}
	// Na dzień: najlepszy ciężar i szacowany 1RM.
	type dayBest struct {
		Date   string
		Kg     float64
		OneRM  float64
		Volume float64
	}
	var days []dayBest
	idx := map[string]int{}
	var best models.Exercise
	var bestDate string
	for _, e := range hist {
		i, ok := idx[e.Date]
		if !ok {
			i = len(days)
			idx[e.Date] = i
			days = append(days, dayBest{Date: e.Date})
		}
		days[i].Kg = math.Max(days[i].Kg, e.WeightKg)
		days[i].OneRM = math.Max(days[i].OneRM, e.OneRepMax())
		days[i].Volume += e.Volume()
		if e.WeightKg > best.WeightKg || (e.WeightKg == best.WeightKg && e.Reps > best.Reps) {
			best, bestDate = e.Exercise, e.Date
		}
	}
	var labels []string
	var kg []float64
	for _, d := range days {
		if d.Kg > 0 {
			labels = append(labels, datePL(d.Date))
			kg = append(kg, d.Kg)
		}
	}
	// Najnowsze na górze w tabeli.
	rev := make([]db.ExerciseEntry, len(hist))
	for i, e := range hist {
		rev[len(hist)-1-i] = e
	}
	var first, last models.Exercise
	first, last = hist[0].Exercise, hist[len(hist)-1].Exercise
	s.render(w, r, "exercise_stats", page{Title: hist[len(hist)-1].Name, Nav: "stats", Data: map[string]any{
		"Name":     hist[len(hist)-1].Name,
		"History":  rev,
		"Times":    len(hist),
		"Best":     best,
		"BestDate": bestDate,
		"OneRM":    best.OneRepMax(),
		"Chart":    makeLine(labels, kg, kgText),
		"Change":   mkDelta(last.WeightKg, first.WeightKg, kgText),
		"Since":    hist[0].Date,
	}})
}
