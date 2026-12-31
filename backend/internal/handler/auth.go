package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/middleware"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewAuthHandler(db *gorm.DB, cfg *config.Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

type loginRequest struct {
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
	RememberMe bool   `json:"remember_me"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请输入用户名和密码")
		return
	}

	var user domain.User
	username := strings.TrimSpace(req.Username)
	if err := h.db.Where("username = ?", username).First(&user).Error; err != nil {
		_ = h.db.Create(&domain.AuditLog{
			Category:   "operation",
			Username:   username,
			ClientIP:   c.ClientIP(),
			Action:     "auth.login_failed",
			TargetType: "system",
			Detail:     "尝试登录失败：账号不存在",
			Status:     "failed",
		}).Error
		Err(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if !user.Enabled {
		Err(c, http.StatusForbidden, "账号已被禁用")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		_ = h.db.Create(&domain.AuditLog{
			Category:   "operation",
			UserID:     user.ID,
			Username:   user.Username,
			ClientIP:   c.ClientIP(),
			Action:     "auth.login_failed",
			TargetType: "system",
			Detail:     "尝试登录失败：密码错误",
			Status:     "failed",
		}).Error
		Err(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	ttl := 24 * time.Hour
	if req.RememberMe {
		ttl = 30 * 24 * time.Hour
	}
	token, err := middleware.GenerateToken(h.cfg.SecretKey, user.ID, user.Username, user.Role, ttl)
	if err != nil {
		Err(c, http.StatusInternalServerError, "签发令牌失败")
		return
	}

	now := time.Now()
	h.db.Model(&user).Update("last_login_at", &now)
	user.LastLoginAt = &now

	_ = h.db.Create(&domain.AuditLog{
		Category:   "operation",
		UserID:     user.ID,
		Username:   user.Username,
		ClientIP:   c.ClientIP(),
		Action:     "auth.login",
		TargetType: "system",
		Detail:     "成功登录管理后台",
		Status:     "success",
	}).Error

	OK(c, gin.H{
		"token": token,
		"user":  user,
	})
}

func (h *AuthHandler) Me(c *gin.Context) {
	uid, _ := c.Get(middleware.ContextUserIDKey)
	var user domain.User
	if err := h.db.First(&user, uid).Error; err != nil {
		Err(c, http.StatusUnauthorized, "用户不存在")
		return
	}
	OK(c, user)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	uid, uname := currentActor(c)
	_ = h.db.Create(&domain.AuditLog{
		Category:   "operation",
		UserID:     uid,
		Username:   uname,
		ClientIP:   c.ClientIP(),
		Action:     "auth.logout",
		TargetType: "system",
		Detail:     "主动退出管理后台",
		Status:     "success",
	}).Error
	OK(c, gin.H{"message": "logged out"})
}
