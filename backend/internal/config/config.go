// Package config reads settings from the environment (and an optional .env file).
package config

import (
	"errors"
	"os"
	"strings"
	"time"

	"cateringapp/internal/storage"

	"github.com/joho/godotenv"
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string
	JWTSecret   string
	UploadDir   string
	// Private S3-compatible bucket for uploads; without it they go to UploadDir.
	S3 storage.S3Config
	// Address people reach this server at, for Google to return to.
	PublicURL          string
	GoogleClientID     string
	GoogleClientSecret string
	// The host wipes its disk on every restart.
	DiskIsTemporary bool
	CORSOrigins     []string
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
	c.PublicURL = strings.TrimRight(get("PUBLIC_URL", os.Getenv("RENDER_EXTERNAL_URL")), "/")
	c.GoogleClientID, c.GoogleClientSecret = os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET")
	c.DiskIsTemporary = os.Getenv("RENDER") != ""
	// The names Neon and the AWS tools use, so they can be pasted as they are.
	c.S3 = storage.S3Config{Endpoint: os.Getenv("AWS_ENDPOINT_URL_S3"), Region: os.Getenv("AWS_REGION"), Bucket: get("S3_BUCKET", "catering-files"),
		AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"), SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY")}
	if c.S3.Endpoint != "" && (c.S3.Region == "" || c.S3.AccessKey == "" || c.S3.SecretKey == "") {
		return c, errors.New("file storage needs all of AWS_ENDPOINT_URL_S3, AWS_REGION, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")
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
