package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Oskarovsky/vigor/internal/catalog"
	"github.com/Oskarovsky/vigor/internal/db"
)

type equipOpt struct{ Key, Label string }

func equipmentOptions() []equipOpt {
	out := make([]equipOpt, len(catalog.EquipmentOrder))
	for i, k := range catalog.EquipmentOrder {
		out[i] = equipOpt{k, catalog.EquipmentPL(k)}
	}
	return out
}

func (s *Server) exercisesPage(w http.ResponseWriter, r *http.Request) {
	q := clip(r.URL.Query().Get("q"), 80)
	g := r.URL.Query().Get("g")
	eq := r.URL.Query().Get("eq")
	list := catalog.Filter(q, g, eq)
	limit := 40
	if n := atoi(r.URL.Query().Get("n")); n > limit {
		limit = min(n, 1000)
	}
	more := len(list) > limit
	total := len(list)
	if more {
		list = list[:limit]
	}
	s.render(w, r, "exercises", page{Title: "Ćwiczenia", Nav: "exercises", Data: map[string]any{
		"List": list, "Q": q, "G": g, "Eq": eq, "Total": total, "More": more, "Next": limit + 40,
		"Groups": catalog.Groups, "Equipment": equipmentOptions(), "Count": catalog.Count(),
	}})
}

func (s *Server) exerciseDetail(w http.ResponseWriter, r *http.Request) {
	e, ok := catalog.Get(chi.URLParam(r, "id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	uid := s.auth.UserID(r)
	hist := db.ExerciseHistory(s.d, uid, e.Name)
	if len(hist) == 0 {
		hist = db.ExerciseHistory(s.d, uid, e.NameEn)
	}
	s.render(w, r, "exercise_detail", page{Title: e.Name, Nav: "exercises", Data: map[string]any{
		"E": e, "Times": len(hist), "Live": db.LiveWorkout(s.d, uid),
	}})
}

// exercisesAPI: podpowiedzi do wyszukiwarki (tryb „Trenuję teraz", formularze).
func (s *Server) exercisesAPI(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Muscle string `json:"muscle"`
		Equip  string `json:"equip"`
		Img    string `json:"img"`
	}
	list := catalog.Filter(clip(r.URL.Query().Get("q"), 80), r.URL.Query().Get("g"), "")
	n := 12
	if v := atoi(r.URL.Query().Get("limit")); v > 0 && v <= 30 {
		n = v
	}
	out := []item{}
	for i, e := range list {
		if i >= n {
			break
		}
		out = append(out, item{e.ID, e.Name, e.MainMuscle(), e.EquipmentPL(), e.Image(0)})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, max-age=60")
	_ = json.NewEncoder(w).Encode(out)
}

// catalogFor: ćwiczenie z katalogu dla wpisu w treningu (po id albo po nazwie).
func catalogFor(id, name string) (catalog.Exercise, bool) {
	if id != "" {
		if e, ok := catalog.Get(id); ok {
			return e, true
		}
	}
	return catalog.FindByName(name)
}

func itoa(n int) string { return strconv.Itoa(n) }
