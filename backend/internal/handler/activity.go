package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/middleware"
	"gorm.io/gorm"
)

type ActivityHandler struct {
	db *gorm.DB
}

func NewActivityHandler(db *gorm.DB) *ActivityHandler {
	return &ActivityHandler{db: db}
}

// List 分页查询行为动态（支持按 category=operation|execution、device_id、target_type 筛选）。
func (h *ActivityHandler) List(c *gin.Context) {
	limit := 50
	if l := strings.TrimSpace(c.Query("limit")); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	query := h.db.Model(&domain.AuditLog{})
	if cat := strings.TrimSpace(c.Query("category")); cat != "" && cat != "all" {
		query = query.Where("category = ?", cat)
	}
	if did := strings.TrimSpace(c.Query("device_id")); did != "" {
		query = query.Where("device_id = ?", did)
	}
	if tt := strings.TrimSpace(c.Query("target_type")); tt != "" && tt != "all" {
		query = query.Where("target_type = ?", tt)
	}

	var logs []domain.AuditLog
	if err := query.Order("id desc").Limit(limit).Find(&logs).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询行为动态失败")
		return
	}
	OK(c, logs)
}

func currentActor(c *gin.Context) (uint, string) {
	uidVal, _ := c.Get(middleware.ContextUserIDKey)
	uid, _ := uidVal.(uint)
	unameVal, _ := c.Get(middleware.ContextUsernameKey)
	uname, _ := unameVal.(string)
	if uname == "" {
		uname = "system"
	}
	return uid, uname
}

func recordOperation(db *gorm.DB, c *gin.Context, routerID, deviceID *uint, deviceName, action, targetType, targetID, detail string) {
	uid, uname := currentActor(c)
	_ = db.Create(&domain.AuditLog{
		Category:   "operation",
		UserID:     uid,
		Username:   uname,
		RouterID:   routerID,
		DeviceID:   deviceID,
		DeviceName: deviceName,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		Status:     "success",
	}).Error
}
