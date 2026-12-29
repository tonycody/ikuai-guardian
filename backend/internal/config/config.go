package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Addr             string
	DBDriver         string
	DBDSN            string
	SecretKey        string
	DefaultAdminUser string
	LogLevel         string
	Version          string
}

func Load(version string) *Config {
	cfg := &Config{
		Addr:             getEnv("IG_ADDR", ":8080"),
		DBDriver:         getEnv("IG_DB_DRIVER", "sqlite"),
		DBDSN:            getEnv("IG_DB_DSN", "./data/ikuai-guardian.db"),
		SecretKey:        getEnv("IG_SECRET_KEY", "dev-insecure-secret-key-please-change"),
		DefaultAdminUser: getEnv("IG_DEFAULT_ADMIN_USER", "admin"),
		LogLevel:         getEnv("IG_LOG_LEVEL", "info"),
		Version:          version,
	}

	if cfg.DBDriver == "sqlite" && cfg.DBDSN != ":memory:" {
		dir := filepath.Dir(cfg.DBDSN)
		if dir != "" && dir != "." {
			_ = os.MkdirAll(dir, 0o755)
		}
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
