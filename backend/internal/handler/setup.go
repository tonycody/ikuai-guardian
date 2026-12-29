package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type SetupHandler struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewSetupHandler(db *gorm.DB, cfg *config.Config) *SetupHandler {
	return &SetupHandler{db: db, cfg: cfg}
}

func (h *SetupHandler) Status(c *gin.Context) {
	var count int64
	h.db.Model(&domain.User{}).Where("role = ?", domain.RoleSuperAdmin).Count(&count)
	OK(c, gin.H{
		"initialized":      count > 0,
		"default_username": h.cfg.DefaultAdminUser,
		"version":          h.cfg.Version,
	})
}

type initRequest struct {
	Password string `json:"password" binding:"required,min=6,max=64"`
}

func (h *SetupHandler) Init(c *gin.Context) {
	var count int64
	h.db.Model(&domain.User{}).Where("role = ?", domain.RoleSuperAdmin).Count(&count)
	if count > 0 {
		Err(c, http.StatusConflict, "系统已完成初始化，请直接登录")
		return
	}

	var req initRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "密码长度需在 6~64 位之间")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		Err(c, http.StatusInternalServerError, "密码加密失败")
		return
	}

	username := strings.TrimSpace(h.cfg.DefaultAdminUser)
	if username == "" {
		username = "admin"
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
		admin := domain.User{
			Username:     username,
			PasswordHash: string(hash),
			Role:         domain.RoleSuperAdmin,
			Enabled:      true,
		}
		if err := tx.Create(&admin).Error; err != nil {
			return err
		}

		return tx.Create(&domain.AuditLog{
			UserID:     admin.ID,
			Username:   admin.Username,
			Action:     "system.init",
			TargetType: "system",
			Detail:     "完成系统初始化并设置默认管理员密码",
			Status:     "success",
		}).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "初始化失败: "+err.Error())
		return
	}

	OK(c, gin.H{
		"initialized": true,
		"username":    username,
	})
}
