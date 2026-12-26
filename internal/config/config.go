// Package config czyta ustawienia Vigora ze zmiennych środowiskowych.
package config

import (
	"os"
	"strings"
)

type Config struct {
	Addr          string
	DBPath        string
	SessionSecret string
	SecureCookie  bool
	MediaDir      string
}

const DevSecret = "dev-insecure-change-me"

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func Load() Config {
	return Config{
		Addr:          env("ADDR", "127.0.0.1:8094"),
		DBPath:        env("VIGOR_DB", "./data/vigor.db"),
		SessionSecret: env("VIGOR_SESSION_SECRET", DevSecret),
		SecureCookie:  env("VIGOR_SECURE_COOKIE", "1") != "0",
		MediaDir:      env("VIGOR_MEDIA", "./data/media"),
	}
}
