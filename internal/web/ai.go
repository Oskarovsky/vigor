package web

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Oskarovsky/vigor/internal/ai"
	"github.com/Oskarovsky/vigor/internal/db"
	"github.com/Oskarovsky/vigor/internal/models"
)

// gate: proste ograniczenie generowania planów AI — jedno na raz na osobę,
// najwyżej `perDay` na dobę (koszt i limity klucza).
type gate struct {
	mu      sync.Mutex
	running map[int64]bool
	count   map[int64][]time.Time
	perDay  int
}

func newGate() *gate {
	return &gate{running: map[int64]bool{}, count: map[int64][]time.Time{}, perDay: 15}
}

func (g *gate) enter(uid int64) (ok bool, reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running[uid] {
		return false, "Plan już się generuje — poczekaj chwilę."
	}
	cut := time.Now().Add(-24 * time.Hour)
	var recent []time.Time
	for _, t := range g.count[uid] {
		if t.After(cut) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= g.perDay {
		g.count[uid] = recent
		return false, "Wykorzystano dzienny limit planów AI. Spróbuj jutro albo popraw istniejący plan ręcznie."
	}
	g.count[uid] = append(recent, time.Now())
	g.running[uid] = true
	return true, ""
}

func (g *gate) leave(uid int64) {
	g.mu.Lock()
	delete(g.running, uid)
	g.mu.Unlock()
}

func defaultProfile() ai.Profile {
	return ai.Profile{Goal: "zdrowie", Level: "poczatkujacy", Days: 3, Minutes: 60, Place: "silownia"}
}

func pick(v string, allowed []string, def string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func readProfile(r *http.Request) ai.Profile {
	_ = r.ParseForm()
	p := ai.Profile{
		Goal:        pick(r.FormValue("goal"), []string{"redukcja", "masa", "sila", "kondycja", "zdrowie", "sport"}, "zdrowie"),
		Level:       pick(r.FormValue("level"), []string{"poczatkujacy", "sredni", "zaawansowany"}, "poczatkujacy"),
		Sex:         pick(r.FormValue("sex"), []string{"k", "m"}, ""),
		Age:         clampInt(atoi(r.FormValue("age")), 0, 100),
		WeightKg:    parseKg(r.FormValue("weight_kg")),
		HeightCm:    clampInt(atoi(r.FormValue("height_cm")), 0, 250),
		Days:        clampInt(atoi(r.FormValue("days")), 1, 7),
		Minutes:     clampInt(atoi(r.FormValue("minutes")), 15, 180),
		Place:       pick(r.FormValue("place"), []string{"silownia", "dom", "plener"}, "silownia"),
		Equipment:   clip(r.FormValue("equipment"), 300),
		Injuries:    clip(r.FormValue("injuries"), 300),
		Preferences: clip(r.FormValue("preferences"), 500),
		Sport:       clip(r.FormValue("sport"), 80),
	}
	if p.WeightKg > 400 {
		p.WeightKg = 0
	}
	return p
}

type aiFormData struct {
	Profile   ai.Profile
	Available bool
}

func (s *Server) planAIPage(w http.ResponseWriter, r *http.Request) {
	p := defaultProfile()
	if u := s.currentUser(r); u != nil && u.AIPrefs != "" {
		_ = json.Unmarshal([]byte(u.AIPrefs), &p)
	}
	s.render(w, r, "plan_ai", page{Title: "Plan z AI", Nav: "plans", Data: aiFormData{Profile: p, Available: s.ai.Available()}})
}

func (s *Server) planAIGenerate(w http.ResponseWriter, r *http.Request) {
	uid := s.auth.UserID(r)
	prof := readProfile(r)
	if raw, err := json.Marshal(prof); err == nil {
		_ = db.SaveAIPrefs(s.d, uid, string(raw))
	}
	fail := func(msg string) {
		s.render(w, r, "plan_ai", page{Title: "Plan z AI", Nav: "plans", Error: msg,
			Data: aiFormData{Profile: prof, Available: s.ai.Available()}})
	}
	if !s.ai.Available() {
		fail("Generator AI nie jest jeszcze włączony na serwerze.")
		return
	}
	ok, reason := s.aiGate.enter(uid)
	if !ok {
		fail(reason)
		return
	}
	defer s.aiGate.leave(uid)

	plan, err := s.ai.GeneratePlan(r.Context(), prof)
	if err != nil {
		log.Printf("AI plan (user %d): %v", uid, err)
		fail("AI jest teraz przeciążone albo nie odpowiedziało. Spróbuj ponownie za chwilę.")
		return
	}
	id, err := db.CreatePlan(s.d, aiToPlan(uid, plan), aiToItems(plan))
	if err != nil {
		fail("Nie udało się zapisać planu.")
		return
	}
	http.Redirect(w, r, "/plans/"+strconv.FormatInt(id, 10)+"?ai=1", http.StatusSeeOther)
}

func aiToPlan(uid int64, p *ai.Plan) models.Plan {
	title := clip(p.Title, 120)
	if title == "" {
		title = "Plan od AI"
	}
	return models.Plan{UserID: uid, Title: title, Goal: clip(p.Goal, 200),
		Description: clip(p.Description, 5000), Source: "ai"}
}

func aiToItems(p *ai.Plan) []models.PlanItem {
	var items []models.PlanItem
	for i, d := range p.Days {
		day := clip(d.Label, 60)
		if day == "" {
			day = "Dzień " + strconv.Itoa(i+1)
		}
		for _, e := range d.Exercises {
			items = append(items, models.PlanItem{
				DayLabel: day, Exercise: clip(e.Name, 120), Sets: clampInt(e.Sets, 0, 50),
				Reps: clampInt(e.Reps, 0, 500), WeightKg: e.WeightKg, Note: clip(strings.TrimSpace(e.Note), 300),
			})
		}
	}
	if len(items) > 150 {
		items = items[:150]
	}
	return items
}
