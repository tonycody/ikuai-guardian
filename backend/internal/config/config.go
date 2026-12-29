package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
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
		Addr:             getEnv("IG_ADDR", ":18680"),
		DBDriver:         getEnv("IG_DB_DRIVER", "sqlite"),
		DBDSN:            getEnv("IG_DB_DSN", "./data/ikuai-guardian.db"),
		SecretKey:        strings.TrimSpace(os.Getenv("IG_SECRET_KEY")),
		DefaultAdminUser: getEnv("IG_DEFAULT_ADMIN_USER", "admin"),
		LogLevel:         getEnv("IG_LOG_LEVEL", "info"),
		Version:          version,
	}

	dataDir := "./data"
	if cfg.DBDriver == "sqlite" && cfg.DBDSN != ":memory:" {
		dir := filepath.Dir(cfg.DBDSN)
		if dir != "" && dir != "." {
			dataDir = dir
			_ = os.MkdirAll(dir, 0o755)
		}
	}

	// 若未通过环境变量显式指定 IG_SECRET_KEY，则在持久化数据目录中自动生成并复用固定密钥，
	// 确保服务重启或容器重新部署后，有效期内的登录 Token 不会失效。
	if cfg.SecretKey == "" {
		cfg.SecretKey = loadOrCreateSecret(filepath.Join(dataDir, ".jwt_secret"))
	}

	return cfg
}

func loadOrCreateSecret(path string) string {
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 16 {
			return s
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "ikuai-guardian-fallback-persistent-secret"
	}
	secret := hex.EncodeToString(buf)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(secret), 0o600)
	return secret
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
