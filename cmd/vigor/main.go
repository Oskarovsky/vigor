// Vigor — dziennik i pomocnik treningowy (plany, treningi, notatki, plan z AI).
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	// `vigor adduser <login> <hasło> [imię]` — konto bez rejestracji (np. testowe).
	if len(os.Args) > 1 && os.Args[1] == "adduser" {
		if len(os.Args) < 4 {
			log.Fatal("użycie: vigor adduser <login> <hasło> [imię]")
		}
		addUser(cfg.DBPath, os.Args[2], os.Args[3], strings.Join(os.Args[4:], " "))
		return
	}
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
	srv := web.New(database, auth.NewManager(cfg.SessionSecret, cfg.SecureCookie), planner).WithMedia(cfg.MediaDir)

	log.Printf("Vigor na %s (AI=%v)", cfg.Addr, planner.Available())
	server := &http.Server{
		Addr: cfg.Addr, Handler: srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 120 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func addUser(dbPath, login, password, name string) {
	if dir := filepath.Dir(dbPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	database, err := db.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()
	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}
	if u, err := db.GetUserByEmail(database, login); err == nil {
		if err := db.SetPassword(database, u.ID, hash); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("zmieniono hasło: %s (id %d)\n", login, u.ID)
		return
	}
	id, err := db.CreateUser(database, login, hash, name)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("utworzono konto: %s (id %d)\n", login, id)
}
