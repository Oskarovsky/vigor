// Package web: serwer HTTP Vigora (strony, formularze, PWA).
package web

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/ai"
	"github.com/Oskarovsky/vigor/internal/auth"
	"github.com/Oskarovsky/vigor/internal/catalog"
	"github.com/Oskarovsky/vigor/internal/models"
)

//go:embed assets
var assets embed.FS

type Server struct {
	d      *sqlx.DB
	auth   *auth.Manager
	tmpl   *template.Template
	static fs.FS
	loc    *time.Location
	ai     ai.Planner
	aiGate *gate
	media  string // katalog ze zdjęciami ćwiczeń (<media>/ex/<id>/0.jpg)
	places PlaceSource
}

// WithMedia ustawia katalog ze zdjęciami ćwiczeń.
func (s *Server) WithMedia(dir string) *Server { s.media = dir; return s }

func New(d *sqlx.DB, am *auth.Manager, planner ai.Planner) *Server {
	loc, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		loc = time.Local
	}
	tmpl := template.Must(template.New("").Funcs(funcMap()).ParseFS(assets, "assets/templates/*.html"))
	static, err := fs.Sub(assets, "assets/static")
	if err != nil {
		log.Fatal(err)
	}
	return &Server{d: d, auth: am, tmpl: tmpl, static: static, loc: loc, ai: planner, aiGate: newGate(), places: NewOverpass()}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	r.Get("/login", s.loginPage)
	r.Post("/login", s.doLogin)
	r.Get("/register", s.registerPage)
	r.Post("/register", s.doRegister)
	r.Post("/logout", s.doLogout)
	r.Get("/manifest.json", s.manifest)
	r.Get("/sw.js", s.serviceWorker)
	r.Get("/offline", s.offlinePage)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.Handle("/static/*", http.StripPrefix("/static/", cacheStatic(http.FileServer(http.FS(s.static)))))
	r.Get("/media/ex/*", s.exerciseImage)

	r.Group(func(r chi.Router) {
		r.Use(s.requireAuth)
		r.Get("/", s.journal)

		r.Get("/start", s.startPage)
		r.Post("/live/start", s.liveStart)
		r.Get("/live/{id}", s.livePage)
		r.Post("/live/{id}/exercise", s.liveAddExercise)
		r.Post("/live/{id}/exercise/delete", s.liveDeleteExercise)
		r.Post("/live/{id}/set", s.liveAddSet)
		r.Post("/live/{id}/set/delete", s.liveDeleteSet)
		r.Get("/live/{id}/finish", s.liveFinishPage)
		r.Post("/live/{id}/finish", s.liveFinish)
		r.Post("/live/{id}/discard", s.liveDiscard)

		r.Get("/exercises", s.exercisesPage)
		r.Get("/exercises/{id}", s.exerciseDetail)
		r.Get("/api/exercises", s.exercisesAPI)

		r.Get("/places", s.placesPage)
		r.Get("/api/places", s.placesAPI)
		r.Get("/places/new", s.placeNew)
		r.Post("/places", s.placeCreate)
		r.Get("/places/{id}", s.placeView)
		r.Post("/places/{id}/review", s.placeReview)
		r.Post("/places/{id}/review/delete", s.placeReviewDelete)

		r.Get("/workouts/new", s.workoutNew)
		r.Post("/workouts", s.workoutCreate)
		r.Get("/workouts/{id}", s.workoutView)
		r.Get("/workouts/{id}/edit", s.workoutEdit)
		r.Post("/workouts/{id}", s.workoutUpdate)
		r.Post("/workouts/{id}/delete", s.workoutDelete)

		r.Get("/plans", s.plansPage)
		r.Get("/plans/new", s.planNew)
		r.Get("/plans/ai", s.planAIPage)
		r.Post("/plans/ai", s.planAIGenerate)
		r.Post("/plans", s.planCreate)
		r.Get("/plans/{id}", s.planView)
		r.Get("/plans/{id}/edit", s.planEdit)
		r.Post("/plans/{id}", s.planUpdate)
		r.Post("/plans/{id}/active", s.planToggleActive)
		r.Post("/plans/{id}/delete", s.planDelete)

		r.Get("/notes", s.notesPage)
		r.Get("/notes/new", s.noteNew)
		r.Post("/notes", s.noteCreate)
		r.Get("/notes/{id}/edit", s.noteEdit)
		r.Post("/notes/{id}", s.noteUpdate)
		r.Post("/notes/{id}/pin", s.notePin)
		r.Post("/notes/{id}/delete", s.noteDelete)

		r.Get("/stats", s.statsPage)
		r.Get("/stats/exercise", s.exerciseStats)

		r.Get("/profile", s.profilePage)
		r.Post("/profile", s.profileSave)
	})
	return r
}

// exerciseImage: zdjęcia ćwiczeń z dysku (poza binarką), z długim cache.
func (s *Server) exerciseImage(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/media/ex/")
	id, file, ok := strings.Cut(rest, "/")
	if !ok || (file != "0.jpg" && file != "1.jpg") || strings.ContainsAny(id, `/\.`) || s.media == "" {
		http.NotFound(w, r)
		return
	}
	if _, found := catalog.Get(id); !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
	http.ServeFile(w, r, filepath.Join(s.media, "ex", id, file))
}

func cacheStatic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		h.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := s.auth.UserID(r)
		if uid == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if r.Method == http.MethodPost && !s.auth.CheckCSRF(r, uid) {
			http.Error(w, "Sesja wygasła — odśwież stronę i spróbuj ponownie.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) today() time.Time { return time.Now().In(s.loc) }

type page struct {
	Title string
	Nav   string
	CSRF  string
	User  *models.User
	Error string
	Flash string
	Data  any

	status int // kod HTTP inny niż 200 (np. 404)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, p page) {
	if uid := s.auth.UserID(r); uid != 0 {
		p.CSRF = s.auth.CSRFToken(uid)
		if p.User == nil {
			p.User = s.currentUser(r)
		}
	}
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, p); err != nil {
		log.Printf("template %s: %v", name, err)
		http.Error(w, "Błąd strony", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if p.status != 0 {
		w.WriteHeader(p.status)
	}
	_, _ = buf.WriteTo(w)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "notfound", page{Title: "Nie znaleziono", status: http.StatusNotFound})
}
