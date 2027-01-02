package repository

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(cfg *config.Config) (*gorm.DB, error) {
	if cfg.DBDriver != "sqlite" {
		return nil, fmt.Errorf("unsupported db driver %q in base scaffold (currently sqlite)", cfg.DBDriver)
	}

	if cfg.DBDSN != ":memory:" {
		dir := filepath.Dir(cfg.DBDSN)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create sqlite data dir %q failed (check volume permissions): %w", dir, err)
			}
		}
		probe := filepath.Join(dir, ".write_test")
		if f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err != nil {
			return nil, fmt.Errorf("sqlite data dir %q is not writable (check bind-mount permissions / chown): %w", dir, err)
		} else {
			_ = f.Close()
			_ = os.Remove(probe)
		}
	}

	logMode := logger.Warn
	if cfg.LogLevel == "debug" {
		logMode = logger.Info
	}

	db, err := gorm.Open(sqlite.Open(cfg.DBDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logMode),
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	// SQLite WAL 模式与并发优化
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	db.Exec("PRAGMA journal_mode=WAL;")
	db.Exec("PRAGMA busy_timeout=5000;")
	db.Exec("PRAGMA foreign_keys=ON;")

	if err := db.AutoMigrate(
		&domain.User{},
		&domain.Router{},
		&domain.Device{},
		&domain.TimeSchedule{},
		&domain.HolidayOverride{},
		&domain.ControlPolicy{},
		&domain.WatchRestState{},
		&domain.AuditLog{},
		&domain.HomeAssistantConfig{},
	); err != nil {
		return nil, fmt.Errorf("auto migrate: %w", err)
	}

	return db, nil
}
