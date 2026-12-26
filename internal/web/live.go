package web

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Oskarovsky/vigor/internal/catalog"
	"github.com/Oskarovsky/vigor/internal/db"
	"github.com/Oskarovsky/vigor/internal/models"
)

// ---------- Tryb „Trenuję teraz" ----------

// startPage: ekran pod przyciskiem „+": zacznij teraz / z planu / wpisz odbyty.
func (s *Server) startPage(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	if lw := db.LiveWorkout(s.d, uid); lw != nil {
		http.Redirect(w, r, "/live/"+strconv.FormatInt(lw.ID, 10), http.StatusSeeOther)
		return
	}
	plans, _ := db.ListPlans(s.d, uid)
	type planDays struct {
		Plan models.Plan
		Days []string
	}
	var pd []planDays
	for _, p := range plans {
		if !p.Active {
			continue
		}
		_, items, err := db.GetPlan(s.d, uid, p.ID)
		if err != nil {
			continue
		}
		var days []string
		for _, d := range models.GroupPlanDays(items) {
			days = append(days, d.Label)
		}
		pd = append(pd, planDays{p, days})
	}
	s.render(w, r, "start", page{Title: "Trening", Nav: "start", Data: map[string]any{"Plans": pd}})
}

func (s *Server) liveStart(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	now := s.today()
	wk := models.Workout{UserID: uid, Date: now.Format("2006-01-02"), Kind: models.ValidWorkoutKind(r.FormValue("kind")),
		StartedAt: now.Format(time.RFC3339)}
	if r.FormValue("kind") == "" {
		wk.Kind = "sila"
	}
	wk.Title = wk.KindInfo().Label
	var ex []models.Exercise
	if pid := atoi64(r.FormValue("plan")); pid > 0 {
		if p, items, err := db.GetPlan(s.d, uid, pid); err == nil {
			day := clip(r.FormValue("day"), 60)
			wk.PlanID = sql.NullInt64{Int64: p.ID, Valid: true}
			wk.PlanDay = day
			wk.Title = p.Title
			if day != "" {
				wk.Title += " — " + day
			}
			for _, it := range items {
				if day == "" || it.DayLabel == day {
					cid := ""
					if c, ok := catalog.FindByName(it.Exercise); ok {
						cid = c.ID
					}
					ex = append(ex, models.Exercise{Name: it.Exercise, Note: it.Note, CatalogID: cid,
						FromPlan: true, PlannedSets: it.Sets, PlannedReps: it.Reps, PlannedWeightKg: it.WeightKg})
				}
			}
		}
	}
	id, err := db.StartLive(s.d, wk, ex)
	if err != nil {
		http.Error(w, "Nie udało się zacząć treningu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/live/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// liveEx: ćwiczenie na ekranie treningu z podpowiedzią kolejnej serii.
type liveEx struct {
	models.Exercise
	Cat      catalog.Exercise
	HasCat   bool
	NextReps int
	NextKg   float64
	Last     *models.Exercise // poprzednie wykonanie (inny trening)
}

type liveData struct {
	Workout   *models.Workout
	Exercises []liveEx
	Recent    []struct {
		Name      string `db:"name"`
		CatalogID string `db:"catalog_id"`
	}
	StartUnix   int64
	LastSetUnix int64
	TotalSets   int
	Open        int64 // ćwiczenie rozwinięte (ostatnio używane)
}

func (s *Server) liveData(uid int64, wk *models.Workout, ex []models.Exercise, open int64) liveData {
	d := liveData{Workout: wk, Open: open}
	inWorkout := map[string]bool{}
	for _, e := range ex {
		inWorkout[catalog.Normalize(e.Name)] = true
	}
	for _, r := range db.RecentExerciseNames(s.d, uid, 12) {
		if !inWorkout[catalog.Normalize(r.Name)] && len(d.Recent) < 8 {
			d.Recent = append(d.Recent, r)
		}
	}
	if t, err := time.Parse(time.RFC3339, wk.StartedAt); err == nil {
		d.StartUnix = t.Unix()
	}
	var lastSet time.Time
	for _, e := range ex {
		le := liveEx{Exercise: e}
		le.Cat, le.HasCat = catalogFor(e.CatalogID, e.Name)
		le.Last = db.LastSetsOf(s.d, uid, wk.ID, e.Name)
		// Podpowiedź kolejnej serii: ostatnia seria teraz → plan → poprzedni trening.
		switch {
		case len(e.SetList) > 0:
			last := e.SetList[len(e.SetList)-1]
			le.NextReps, le.NextKg = last.Reps, last.WeightKg
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", last.CreatedAt, time.UTC); err == nil && t.After(lastSet) {
				lastSet = t
			}
		case e.FromPlan && (e.PlannedReps > 0 || e.PlannedWeightKg > 0):
			le.NextReps, le.NextKg = e.PlannedReps, e.PlannedWeightKg
		case le.Last != nil:
			le.NextReps, le.NextKg = le.Last.Reps, le.Last.WeightKg
		default:
			le.NextReps = 10
		}
		d.TotalSets += len(e.SetList)
		d.Exercises = append(d.Exercises, le)
	}
	if !lastSet.IsZero() {
		d.LastSetUnix = lastSet.Unix()
	}
	if d.Open == 0 && len(ex) > 0 {
		// Domyślnie: pierwsze ćwiczenie bez serii, a gdy wszystkie mają — ostatnie.
		d.Open = ex[len(ex)-1].ID
		for _, e := range ex {
			if len(e.SetList) == 0 {
				d.Open = e.ID
				break
			}
		}
	}
	return d
}

func (s *Server) livePage(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	wk, ex, err := db.GetWorkout(s.d, uid, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	if wk.Status != "live" {
		http.Redirect(w, r, "/workouts/"+strconv.FormatInt(wk.ID, 10), http.StatusSeeOther)
		return
	}
	s.render(w, r, "live", page{Title: "Trening trwa", Nav: "start", Data: s.liveData(uid, wk, ex, atoi64(r.URL.Query().Get("open")))})
}

// liveRespond: po akcji — fragment ekranu (fetch z JS) albo przekierowanie (bez JS).
func (s *Server) liveRespond(w http.ResponseWriter, r *http.Request, open int64) {
	uid := s.auth.UserID(r)
	wid := idParam(r)
	if r.Header.Get("X-Live") == "1" {
		wk, ex, err := db.GetWorkout(s.d, uid, wid)
		if err != nil || wk.Status != "live" {
			w.Header().Set("X-Live-Redirect", "/workouts/"+strconv.FormatInt(wid, 10))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.render(w, r, "live_root", page{Data: s.liveData(uid, wk, ex, open)})
		return
	}
	dest := "/live/" + strconv.FormatInt(wid, 10)
	if open > 0 {
		dest += "?open=" + strconv.FormatInt(open, 10) + "#ex-" + strconv.FormatInt(open, 10)
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func (s *Server) liveErr(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, db.ErrNotFound) {
		s.notFound(w, r)
	} else if errors.Is(err, db.ErrNotLive) {
		http.Redirect(w, r, "/workouts/"+chiID(r), http.StatusSeeOther)
	} else {
		http.Error(w, "Nie udało się zapisać", http.StatusInternalServerError)
	}
	return true
}

func chiID(r *http.Request) string { return strconv.FormatInt(idParam(r), 10) }

func (s *Server) liveAddExercise(w http.ResponseWriter, r *http.Request) {
	name := clip(r.FormValue("name"), 120)
	cid := r.FormValue("catalog_id")
	if c, ok := catalog.Get(cid); ok {
		if name == "" {
			name = c.Name
		}
	} else {
		cid = ""
		if c, ok := catalog.FindByName(name); ok {
			cid = c.ID
		}
	}
	if name == "" {
		s.liveRespond(w, r, 0)
		return
	}
	id, err := db.AddLiveExercise(s.d, s.auth.UserID(r), idParam(r), name, cid)
	if s.liveErr(w, r, err) {
		return
	}
	s.liveRespond(w, r, id)
}

func (s *Server) liveAddSet(w http.ResponseWriter, r *http.Request) {
	exID := atoi64(r.FormValue("exercise_id"))
	kg := parseKg(r.FormValue("kg"))
	if kg > 1000 {
		kg = 0
	}
	err := db.AddSet(s.d, s.auth.UserID(r), idParam(r), exID, min(atoi(r.FormValue("reps")), 1000), kg)
	if s.liveErr(w, r, err) {
		return
	}
	s.liveRespond(w, r, exID)
}

func (s *Server) liveDeleteSet(w http.ResponseWriter, r *http.Request) {
	err := db.DeleteSet(s.d, s.auth.UserID(r), idParam(r), atoi64(r.FormValue("set_id")))
	if s.liveErr(w, r, err) {
		return
	}
	s.liveRespond(w, r, atoi64(r.FormValue("exercise_id")))
}

func (s *Server) liveDeleteExercise(w http.ResponseWriter, r *http.Request) {
	err := db.DeleteLiveExercise(s.d, s.auth.UserID(r), idParam(r), atoi64(r.FormValue("exercise_id")))
	if s.liveErr(w, r, err) {
		return
	}
	s.liveRespond(w, r, 0)
}

func (s *Server) liveFinishPage(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	wk, ex, err := db.GetWorkout(s.d, uid, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	if wk.Status != "live" {
		http.Redirect(w, r, "/workouts/"+strconv.FormatInt(wk.ID, 10), http.StatusSeeOther)
		return
	}
	wk.DurationMin = db.MinutesSince(wk.StartedAt, time.Now())
	wk.WorkMin = db.LiveWorkMinutes(ex)
	sets, vol := 0, 0.0
	for _, e := range ex {
		sets += len(e.SetList)
		vol += e.Volume()
	}
	s.render(w, r, "live_finish", page{Title: "Koniec treningu", Nav: "start", Data: map[string]any{
		"Workout": wk, "Exercises": ex, "Sets": sets, "Volume": vol, "BodyKg": db.BodyWeight(s.d, uid),
	}})
}

func (s *Server) liveFinish(w http.ResponseWriter, r *http.Request) {
	wk := s.readWorkout(r)
	wk.ID = idParam(r)
	wk.EndedAt = s.today().Format(time.RFC3339)
	if err := db.FinishLive(s.d, wk); s.liveErr(w, r, err) {
		return
	}
	http.Redirect(w, r, "/workouts/"+strconv.FormatInt(wk.ID, 10)+"?done=1", http.StatusSeeOther)
}

func (s *Server) liveDiscard(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	if wk := db.LiveWorkout(s.d, uid); wk != nil && wk.ID == idParam(r) {
		_ = db.DeleteWorkout(s.d, uid, wk.ID)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
