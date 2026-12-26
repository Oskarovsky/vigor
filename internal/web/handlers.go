package web

import (
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Oskarovsky/vigor/internal/auth"
	"github.com/Oskarovsky/vigor/internal/catalog"
	"github.com/Oskarovsky/vigor/internal/db"
	"github.com/Oskarovsky/vigor/internal/models"
)

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	if n < 0 {
		return 0
	}
	return n
}

func parseKg(s string) float64 {
	f, _ := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	if f < 0 {
		return 0
	}
	return f
}

func idParam(r *http.Request) int64 { return atoi64(chi.URLParam(r, "id")) }

// validDate zwraca datę YYYY-MM-DD albo `def`, jeśli wpis jest niepoprawny.
func validDate(s, def string) string {
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(s)); err == nil {
		return strings.TrimSpace(s)
	}
	return def
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (s *Server) currentUser(r *http.Request) *models.User {
	u, err := db.GetUser(s.d, s.auth.UserID(r))
	if err != nil {
		return nil
	}
	return u
}

func funcMap() template.FuncMap {
	return template.FuncMap{
		"kg": models.FormatKg,
		"nl2br": func(s string) template.HTML {
			return template.HTML(strings.ReplaceAll(template.HTMLEscapeString(s), "\n", "<br>"))
		},
		"datePL": datePL,
		"dateShort": func(s string) string { // "2026-10-20" → "20 października 2026"
			t, err := time.Parse("2006-01-02", s)
			if err != nil {
				return s
			}
			return strconv.Itoa(t.Day()) + " " + monthsPL[t.Month()-1] + " " + strconv.Itoa(t.Year())
		},
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"hours": hoursText,
		"pct": func(a, b int) int {
			if b == 0 {
				return 0
			}
			return a * 100 / b
		},
		"pctX":   func(x float64) string { return strconv.FormatFloat(x/320*100, 'f', 2, 64) },
		"pctY":   func(y float64) string { return strconv.FormatFloat(y/120*100, 'f', 2, 64) },
		"round1": func(v float64) float64 { return float64(int(v*10+0.5)) / 10 },
		"month": func(date string) string {
			t, err := time.Parse("2006-01-02", date)
			if err != nil {
				return ""
			}
			return monthsNom[t.Month()-1] + " " + strconv.Itoa(t.Year())
		},
		"tons":         tonText,
		"kcal":         func(v int) string { return strconv.Itoa(v) + " kcal" },
		"inc":          func(i int) int { return i + 1 },
		"mins":         func() []int { return []int{20, 30, 45, 60, 75, 90, 120} },
		"newEx":        func() models.Exercise { return models.Exercise{} },
		"newItem":      func(day string) models.PlanItem { return models.PlanItem{DayLabel: day} },
		"workoutKinds": func() []models.Kind { return models.WorkoutKinds },
		"setsDetail":   models.SetsDetail,
		"feelings":     func() []string { return []string{"😫", "😕", "🙂", "😀", "🔥"} },
		"sportPL":      db.SportPL,
		"float":        func(i int) float64 { return float64(i) },
		"unix": func(rfc string) int64 {
			t, err := time.Parse(time.RFC3339, rfc)
			if err != nil {
				return 0
			}
			return t.Unix()
		},
		"musclePL": catalog.MusclePL,
		"catalogFor": func(id, name string) *catalog.Exercise {
			if e, ok := catalogFor(id, name); ok {
				return &e
			}
			return nil
		},
		"stars": func(avg float64) string {
			n := int(avg + 0.5)
			out := ""
			for i := 1; i <= 5; i++ {
				if i <= n {
					out += "★"
				} else {
					out += "☆"
				}
			}
			return out
		},
		"f1":        func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
		"noteKinds": func() []models.Kind { return models.NoteKinds },
		"nonzero": func(v any) string {
			switch x := v.(type) {
			case int:
				if x == 0 {
					return ""
				}
				return strconv.Itoa(x)
			case float64:
				if x == 0 {
					return ""
				}
				return models.FormatKg(x)
			}
			return ""
		},
	}
}

func hoursText(min int) string {
	if min < 60 {
		return strconv.Itoa(min) + " min"
	}
	h, m := min/60, min%60
	if m == 0 {
		return strconv.Itoa(h) + " h"
	}
	return strconv.Itoa(h) + " h " + strconv.Itoa(m) + " min"
}

func urlQuery(s string) string { return url.QueryEscape(s) }

var monthsPL = []string{"stycznia", "lutego", "marca", "kwietnia", "maja", "czerwca", "lipca",
	"sierpnia", "września", "października", "listopada", "grudnia"}
var daysPL = []string{"niedziela", "poniedziałek", "wtorek", "środa", "czwartek", "piątek", "sobota"}

// datePL: "2026-12-26" → "sobota, 26 grudnia".
func datePL(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	out := daysPL[t.Weekday()] + ", " + strconv.Itoa(t.Day()) + " " + monthsPL[t.Month()-1]
	if t.Year() != time.Now().Year() {
		out += " " + strconv.Itoa(t.Year())
	}
	return out
}

// ---------- Konto ----------

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.auth.UserID(r) != 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login", page{Title: "Logowanie", Error: r.URL.Query().Get("error")})
}

func (s *Server) doLogin(w http.ResponseWriter, r *http.Request) {
	u, err := db.GetUserByEmail(s.d, r.FormValue("email"))
	if err != nil || !auth.CheckPassword(u.PasswordHash, r.FormValue("password")) {
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}
	s.auth.Issue(w, u.ID)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) registerPage(w http.ResponseWriter, r *http.Request) {
	if s.auth.UserID(r) != 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "register", page{Title: "Załóż konto", Error: r.URL.Query().Get("error")})
}

func (s *Server) doRegister(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pw := r.FormValue("password")
	name := clip(r.FormValue("name"), 60)
	if !strings.Contains(email, "@") || len(pw) < 8 {
		// Konta bez e-maila (np. testowe „admin") zakłada tylko polecenie `vigor adduser`.
		http.Redirect(w, r, "/register?error=dane", http.StatusSeeOther)
		return
	}
	if _, err := db.GetUserByEmail(s.d, email); err == nil {
		http.Redirect(w, r, "/register?error=zajety", http.StatusSeeOther)
		return
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		http.Error(w, "błąd", http.StatusInternalServerError)
		return
	}
	uid, err := db.CreateUser(s.d, email, hash, name)
	if err != nil {
		http.Redirect(w, r, "/register?error=dane", http.StatusSeeOther)
		return
	}
	s.auth.Issue(w, uid)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) doLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.Clear(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// ---------- Dziennik ----------

func (s *Server) journal(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	limit := 40
	if r.URL.Query().Get("all") == "1" {
		limit = 1000
	}
	workouts, _ := db.ListWorkouts(s.d, uid, limit+1)
	more := len(workouts) > limit
	if more {
		workouts = workouts[:limit]
	}
	pinned, _ := db.PinnedNotes(s.d, uid)
	s.render(w, r, "journal", page{Title: "Dziennik", Nav: "journal", Data: map[string]any{
		"Workouts": workouts,
		"More":     more,
		"Live":     db.LiveWorkout(s.d, uid),
		"Pinned":   pinned,
		"Stats":    db.WorkoutStats(s.d, uid, s.today()),
		"Today":    s.today().Format("2006-01-02"),
	}})
}

// ---------- Treningi ----------

// workoutForm: dane formularza treningu (nowy/edycja).
type workoutForm struct {
	Workout   models.Workout
	Exercises []models.Exercise
	Plans     []models.Plan
	IsNew     bool
	PlanDay   string
	BodyKg    float64 // ostatnia znana waga (podpowiedź w polu „waga przed")
}

func readExercises(r *http.Request) []models.Exercise {
	_ = r.ParseForm()
	names := r.Form["ex_name"]
	get := func(key string, i int) string {
		if v := r.Form[key]; i < len(v) {
			return v[i]
		}
		return ""
	}
	var out []models.Exercise
	for i, n := range names {
		n = clip(n, 120)
		if n == "" {
			continue
		}
		e := models.Exercise{
			Name: n, Sets: atoi(get("ex_sets", i)), Reps: atoi(get("ex_reps", i)),
			WeightKg: parseKg(get("ex_weight", i)), Note: clip(get("ex_note", i), 300),
		}
		e.CatalogID = get("ex_catalog", i)
		if _, ok := catalog.Get(e.CatalogID); !ok {
			e.CatalogID = ""
			if c, ok := catalog.FindByName(n); ok {
				e.CatalogID = c.ID
			}
		}
		// Serie zapisane na bieżąco: zachowujemy je, jeśli podsumowanie nie zostało zmienione ręcznie.
		if sets := models.ParseSetsDetail(get("ex_detail", i)); len(sets) > 0 {
			if n, reps, kg, _ := models.SummarizeSets(sets); n == e.Sets && reps == e.Reps && kg == e.WeightKg {
				e.SetList = sets
			}
		}
		// Ukryte pola: co było w planie (wiersz dodany ze „Start z planu").
		if get("ex_from_plan", i) == "1" {
			e.FromPlan = true
			e.PlannedSets = atoi(get("ex_psets", i))
			e.PlannedReps = atoi(get("ex_preps", i))
			e.PlannedWeightKg = parseKg(get("ex_pweight", i))
		}
		out = append(out, e)
		if len(out) >= 60 {
			break
		}
	}
	return out
}

func (s *Server) readWorkout(r *http.Request) models.Workout {
	_ = r.ParseForm()
	w := models.Workout{
		UserID:      s.auth.UserID(r),
		Date:        validDate(r.FormValue("date"), s.today().Format("2006-01-02")),
		Title:       clip(r.FormValue("title"), 120),
		Kind:        models.ValidWorkoutKind(r.FormValue("kind")),
		DurationMin: min(atoi(r.FormValue("duration_min")), 24*60),
		WorkMin:     min(atoi(r.FormValue("work_min")), 24*60),
		Feeling:     min(atoi(r.FormValue("feeling")), 5),
		Notes:       clip(r.FormValue("notes"), 5000),
		PlanDay:     clip(r.FormValue("plan_day"), 60),
	}
	if kg := parseKg(r.FormValue("weight_before")); kg < 400 {
		w.WeightBefore = kg
	}
	if kg := parseKg(r.FormValue("weight_after")); kg < 400 {
		w.WeightAfter = kg
	}
	// Kalorie: wpisane ręcznie (np. z zegarka) albo szacunek z rodzaju, czasu i wagi ciała.
	if kcal := min(atoi(r.FormValue("calories")), 20000); kcal > 0 {
		w.Calories, w.CaloriesAuto = kcal, false
	} else {
		body := w.WeightBefore
		if body <= 0 {
			body = db.BodyWeight(s.d, w.UserID)
		}
		w.Calories, w.CaloriesAuto = models.EstimateCalories(w.Kind, w.DurationMin, body), true
	}
	if p := atoi64(r.FormValue("plan_id")); p > 0 {
		w.PlanID = sql.NullInt64{Int64: p, Valid: true}
	}
	if w.Title == "" {
		w.Title = w.KindInfo().Label
	}
	return w
}

func (s *Server) workoutNew(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	plans, _ := db.ListPlans(s.d, uid)
	f := workoutForm{IsNew: true, Plans: plans, BodyKg: db.BodyWeight(s.d, uid), Workout: models.Workout{
		Date: validDate(r.URL.Query().Get("date"), s.today().Format("2006-01-02")), Kind: "sila",
	}}
	// Start z planu: kopiujemy ćwiczenia wybranego dnia planu.
	if pid := atoi64(r.URL.Query().Get("plan")); pid > 0 {
		if p, items, err := db.GetPlan(s.d, uid, pid); err == nil {
			day := r.URL.Query().Get("day")
			f.PlanDay = day
			f.Workout.PlanDay = day
			f.Workout.PlanID = sql.NullInt64{Int64: p.ID, Valid: true}
			f.Workout.Title = p.Title
			if day != "" {
				f.Workout.Title += " — " + day
			}
			for _, it := range items {
				if day == "" || it.DayLabel == day {
					f.Exercises = append(f.Exercises, models.Exercise{
						Name: it.Exercise, Sets: it.Sets, Reps: it.Reps, WeightKg: it.WeightKg, Note: it.Note,
						FromPlan: true, PlannedSets: it.Sets, PlannedReps: it.Reps, PlannedWeightKg: it.WeightKg,
					})
				}
			}
		}
	}
	s.render(w, r, "workout_form", page{Title: "Nowy trening", Nav: "journal", Data: f})
}

func (s *Server) workoutCreate(w http.ResponseWriter, r *http.Request) {
	wk := s.readWorkout(r)
	id, err := db.CreateWorkout(s.d, wk, readExercises(r))
	if err != nil {
		http.Error(w, "Nie udało się zapisać treningu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/workouts/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) workoutView(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	wk, ex, err := db.GetWorkout(s.d, uid, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "workout_view", page{Title: wk.Title, Nav: "journal", Data: buildWorkoutView(s, uid, wk, ex)})
}

func (s *Server) workoutEdit(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	wk, ex, err := db.GetWorkout(s.d, uid, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	plans, _ := db.ListPlans(s.d, uid)
	s.render(w, r, "workout_form", page{Title: "Edycja treningu", Nav: "journal", Data: workoutForm{
		Workout: *wk, Exercises: ex, Plans: plans, BodyKg: db.BodyWeight(s.d, uid),
	}})
}

func (s *Server) workoutUpdate(w http.ResponseWriter, r *http.Request) {
	wk := s.readWorkout(r)
	wk.ID = idParam(r)
	if err := db.UpdateWorkout(s.d, wk, readExercises(r)); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			s.notFound(w, r)
			return
		}
		http.Error(w, "Nie udało się zapisać treningu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/workouts/"+strconv.FormatInt(wk.ID, 10), http.StatusSeeOther)
}

func (s *Server) workoutDelete(w http.ResponseWriter, r *http.Request) {
	_ = db.DeleteWorkout(s.d, s.auth.UserID(r), idParam(r))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ---------- Plany ----------

type planForm struct {
	Plan  models.Plan
	Items []models.PlanItem
	IsNew bool
}

func readPlan(r *http.Request, uid int64) (models.Plan, []models.PlanItem) {
	_ = r.ParseForm()
	p := models.Plan{
		UserID: uid, Title: clip(r.FormValue("title"), 120), Goal: clip(r.FormValue("goal"), 200),
		Description: clip(r.FormValue("description"), 5000),
	}
	if p.Title == "" {
		p.Title = "Mój plan"
	}
	get := func(key string, i int) string {
		if v := r.Form[key]; i < len(v) {
			return v[i]
		}
		return ""
	}
	var items []models.PlanItem
	for i, ex := range r.Form["it_exercise"] {
		ex = clip(ex, 120)
		if ex == "" {
			continue
		}
		items = append(items, models.PlanItem{
			DayLabel: clip(get("it_day", i), 60), Exercise: ex,
			Sets: atoi(get("it_sets", i)), Reps: atoi(get("it_reps", i)),
			WeightKg: parseKg(get("it_weight", i)), Note: clip(get("it_note", i), 300),
		})
		if len(items) >= 150 {
			break
		}
	}
	return p, items
}

func (s *Server) plansPage(w http.ResponseWriter, r *http.Request) {
	plans, _ := db.ListPlans(s.d, s.auth.UserID(r))
	s.render(w, r, "plans", page{Title: "Plany", Nav: "plans", Data: map[string]any{"Plans": plans}})
}

func (s *Server) planNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "plan_form", page{Title: "Nowy plan", Nav: "plans", Data: planForm{IsNew: true}})
}

func (s *Server) planCreate(w http.ResponseWriter, r *http.Request) {
	p, items := readPlan(r, s.auth.UserID(r))
	id, err := db.CreatePlan(s.d, p, items)
	if err != nil {
		http.Error(w, "Nie udało się zapisać planu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/plans/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) planView(w http.ResponseWriter, r *http.Request) {
	p, items, err := db.GetPlan(s.d, s.auth.UserID(r), idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "plan_view", page{Title: p.Title, Nav: "plans", Data: map[string]any{
		"Plan": p, "Days": models.GroupPlanDays(items),
	}})
}

func (s *Server) planEdit(w http.ResponseWriter, r *http.Request) {
	p, items, err := db.GetPlan(s.d, s.auth.UserID(r), idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "plan_form", page{Title: "Edycja planu", Nav: "plans", Data: planForm{Plan: *p, Items: items}})
}

func (s *Server) planUpdate(w http.ResponseWriter, r *http.Request) {
	p, items := readPlan(r, s.auth.UserID(r))
	p.ID = idParam(r)
	if err := db.UpdatePlan(s.d, p, items); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			s.notFound(w, r)
			return
		}
		http.Error(w, "Nie udało się zapisać planu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/plans/"+strconv.FormatInt(p.ID, 10), http.StatusSeeOther)
}

func (s *Server) planToggleActive(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	_ = db.SetPlanActive(s.d, s.auth.UserID(r), id, r.FormValue("active") == "1")
	http.Redirect(w, r, "/plans/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) planDelete(w http.ResponseWriter, r *http.Request) {
	_ = db.DeletePlan(s.d, s.auth.UserID(r), idParam(r))
	http.Redirect(w, r, "/plans", http.StatusSeeOther)
}

// ---------- Notatki ----------

func (s *Server) readNote(r *http.Request) models.Note {
	return models.Note{
		UserID: s.auth.UserID(r),
		Date:   validDate(r.FormValue("date"), s.today().Format("2006-01-02")),
		Kind:   models.ValidNoteKind(r.FormValue("kind")),
		Title:  clip(r.FormValue("title"), 120),
		Body:   clip(r.FormValue("body"), 10000),
		Pinned: r.FormValue("pinned") == "1",
	}
}

func (s *Server) notesPage(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" {
		kind = models.ValidNoteKind(kind)
	}
	notes, _ := db.ListNotes(s.d, s.auth.UserID(r), kind)
	s.render(w, r, "notes", page{Title: "Notatki", Nav: "notes", Data: map[string]any{"Notes": notes, "Kind": kind}})
}

func (s *Server) noteNew(w http.ResponseWriter, r *http.Request) {
	n := models.Note{Date: s.today().Format("2006-01-02"), Kind: models.ValidNoteKind(r.URL.Query().Get("kind"))}
	s.render(w, r, "note_form", page{Title: "Nowa notatka", Nav: "notes", Data: map[string]any{"Note": n, "IsNew": true}})
}

func (s *Server) noteCreate(w http.ResponseWriter, r *http.Request) {
	n := s.readNote(r)
	if n.Title == "" && n.Body == "" {
		http.Redirect(w, r, "/notes/new", http.StatusSeeOther)
		return
	}
	if _, err := db.CreateNote(s.d, n); err != nil {
		http.Error(w, "Nie udało się zapisać notatki", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (s *Server) noteEdit(w http.ResponseWriter, r *http.Request) {
	n, err := db.GetNote(s.d, s.auth.UserID(r), idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "note_form", page{Title: "Edycja notatki", Nav: "notes", Data: map[string]any{"Note": n, "IsNew": false}})
}

func (s *Server) noteUpdate(w http.ResponseWriter, r *http.Request) {
	n := s.readNote(r)
	n.ID = idParam(r)
	if err := db.UpdateNote(s.d, n); err != nil {
		s.notFound(w, r)
		return
	}
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (s *Server) notePin(w http.ResponseWriter, r *http.Request) {
	_ = db.SetNotePinned(s.d, s.auth.UserID(r), idParam(r), r.FormValue("pinned") == "1")
	back := r.FormValue("back")
	if back != "/" {
		back = "/notes"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

func (s *Server) noteDelete(w http.ResponseWriter, r *http.Request) {
	_ = db.DeleteNote(s.d, s.auth.UserID(r), idParam(r))
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

// ---------- Profil ----------

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "profile", page{Title: "Profil", Nav: "profile", Flash: r.URL.Query().Get("ok")})
}

func (s *Server) profileSave(w http.ResponseWriter, r *http.Request) {
	kg := parseKg(r.FormValue("weight_kg"))
	if kg > 400 {
		kg = 0
	}
	_ = db.UpdateProfile(s.d, s.auth.UserID(r), clip(r.FormValue("name"), 60), r.FormValue("is_coach") == "1", kg)
	http.Redirect(w, r, "/profile?ok=1", http.StatusSeeOther)
}
