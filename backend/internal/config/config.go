// Package config reads settings from the environment (and an optional .env file).
package config

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string
	JWTSecret   string
	UploadDir   string
	CORSOrigins []string
	// Proxies allowed to report the caller's address (X-Forwarded-For).
	TrustedProxies []string
	AccessTTL      time.Duration
	RefreshTTL     time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load()
	c := Config{
		Env:         get("APP_ENV", "development"),
		Port:        get("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		UploadDir:   get("UPLOAD_DIR", "./uploads"),
		AccessTTL:   15 * time.Minute,
		RefreshTTL:  30 * 24 * time.Hour,
	}
	c.CORSOrigins = list("CORS_ORIGINS")
	c.TrustedProxies = list("TRUSTED_PROXIES")
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set (copy .env.example to .env)")
	}
	// There is deliberately no fallback: a guessable secret lets anyone forge a login.
	if len(c.JWTSecret) < 32 {
		return c, errors.New("JWT_SECRET must be at least 32 characters (try: openssl rand -hex 32)")
	}
	return c, nil
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func list(k string) (out []string) {
	for _, v := range strings.Split(os.Getenv(k), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
