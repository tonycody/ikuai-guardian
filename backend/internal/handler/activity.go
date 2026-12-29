package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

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

// List 查询审计日志与行为动态（支持按 category、device_id、target_type、status、关键词 q 筛选）。
func (h *ActivityHandler) List(c *gin.Context) {
	limit := 100
	if l := strings.TrimSpace(c.Query("limit")); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 500 {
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
	if tid := strings.TrimSpace(c.Query("target_id")); tid != "" {
		query = query.Where("target_id = ?", tid)
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" && st != "all" {
		query = query.Where("status = ?", st)
	}
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("detail LIKE ? OR username LIKE ? OR device_name LIKE ? OR action LIKE ?", like, like, like, like)
	}

	var logs []domain.AuditLog
	if err := query.Order("id desc").Limit(limit).Find(&logs).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询审计日志失败")
		return
	}
	OK(c, logs)
}

// Prune 清理指定天数之前的历史日志（默认 30 天前，仅超管可操作）。
func (h *ActivityHandler) Prune(c *gin.Context) {
	days := 30
	if d := strings.TrimSpace(c.Query("before_days")); d != "" {
		if n, err := strconv.Atoi(d); err == nil && n >= 0 {
			days = n
		}
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	tx := h.db.Where("created_at < ?", cutoff).Delete(&domain.AuditLog{})
	if tx.Error != nil {
		Err(c, http.StatusInternalServerError, "清理历史日志失败")
		return
	}
	recordOperation(h.db, c, nil, nil, "", "audit.prune", "system", "",
		fmt.Sprintf("清理 %d 天前的历史审计日志，共清理 %d 条", days, tx.RowsAffected))

	OK(c, gin.H{
		"deleted_count": tx.RowsAffected,
		"before_days":   days,
	})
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
		ClientIP:   c.ClientIP(),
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
