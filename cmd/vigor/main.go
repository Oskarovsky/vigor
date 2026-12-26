// Vigor — dziennik i pomocnik treningowy (plany, treningi, notatki, plan z AI).
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata" // strefa Europe/Warsaw niezależnie od systemu

	"github.com/Oskarovsky/vigor/internal/ai"
	"github.com/Oskarovsky/vigor/internal/auth"
	"github.com/Oskarovsky/vigor/internal/config"
	"github.com/Oskarovsky/vigor/internal/db"
	"github.com/Oskarovsky/vigor/internal/web"
)

func main() {
	cfg := config.Load()
	if cfg.SessionSecret == config.DevSecret && cfg.SecureCookie {
		log.Fatal("ustaw VIGOR_SESSION_SECRET (albo VIGOR_SECURE_COOKIE=0 lokalnie)")
	}
	if dir := filepath.Dir(cfg.DBPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("baza (%s): %v", cfg.DBPath, err)
	}
	defer database.Close()

	planner := ai.NewGeminiFromEnv()
	srv := web.New(database, auth.NewManager(cfg.SessionSecret, cfg.SecureCookie), planner)

	log.Printf("Vigor na %s (AI=%v)", cfg.Addr, planner.Available())
	server := &http.Server{
		Addr: cfg.Addr, Handler: srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 120 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
