package handler

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
)

type HealthHandler struct {
	cfg *config.Config
}

func NewHealthHandler(cfg *config.Config) *HealthHandler {
	return &HealthHandler{cfg: cfg}
}

func (h *HealthHandler) Check(c *gin.Context) {
	OK(c, gin.H{
		"status":      "ok",
		"service":     "ikuai-guardian",
		"version":     h.cfg.Version,
		"server_time": time.Now().Format(time.RFC3339),
	})
}
