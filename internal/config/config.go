package config

import (
	"errors"
	"os"
	"strings"
)

// Config adalah konfigurasi service arisan dari environment.
type Config struct {
	Addr           string
	DBPath         string
	InternalSecret string
	IsProduction   bool
}

// ErrInsecureConfig menandakan konfigurasi tidak aman (secret default di production).
var ErrInsecureConfig = errors.New("ARISAN_INTERNAL_SECRET wajib di production")

const devSecret = "dev-insecure-arisan-secret"

// Load membaca config. Default aman untuk dev lokal.
func Load() Config {
	cfg := Config{
		Addr:           getenv("ARISAN_ADDR", "127.0.0.1:8094"),
		DBPath:         getenv("ARISAN_DB", "data/arisan.db"),
		InternalSecret: getenv("ARISAN_INTERNAL_SECRET", ""),
		IsProduction:   strings.EqualFold(getenv("APP_ENV", ""), "production"),
	}
	if cfg.InternalSecret == "" {
		cfg.InternalSecret = devSecret
	}
	return cfg
}

// Validate menolak secret default di production.
func (c Config) Validate() error {
	if c.IsProduction && c.InternalSecret == devSecret {
		return ErrInsecureConfig
	}
	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
