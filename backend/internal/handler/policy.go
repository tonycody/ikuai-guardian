package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"gorm.io/gorm"
)

type PolicyHandler struct {
	db *gorm.DB
}

func NewPolicyHandler(db *gorm.DB) *PolicyHandler {
	return &PolicyHandler{db: db}
}

func (h *PolicyHandler) ListByDevice(c *gin.Context) {
	var policies []domain.ControlPolicy
	if err := h.db.Where("device_id = ?", c.Param("id")).Order("id desc").Find(&policies).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询设备规则失败")
		return
	}
	OK(c, policies)
}

type createPolicyRequest struct {
	Name         string `json:"name"`
	PolicyType   string `json:"policy_type" binding:"required"` // block | qos
	Interface    string `json:"interface"`
	UploadKbps   int    `json:"upload_kbps"`
	DownloadKbps int    `json:"download_kbps"`
	ScheduleType string `json:"schedule_type"` // always | weekly | date
	Weekdays     string `json:"weekdays"`
	StartTime    string `json:"start_time"`
	EndTime      string `json:"end_time"`
	Enabled      *bool  `json:"enabled"`
}

func (h *PolicyHandler) CreateForDevice(c *gin.Context) {
	var device domain.Device
	if err := h.db.First(&device, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	var req createPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "规则参数不合法")
		return
	}

	if req.PolicyType != "block" && req.PolicyType != "qos" {
		Err(c, http.StatusBadRequest, "规则类型仅支持 block（断网控制）或 qos（带宽限速）")
		return
	}
	if device.IsProtected && req.PolicyType == "block" {
		Err(c, http.StatusForbidden, "该设备已开启防误锁保护，禁止创建断网规则")
		return
	}
	if req.PolicyType == "qos" && req.UploadKbps <= 0 && req.DownloadKbps <= 0 {
		Err(c, http.StatusBadRequest, "限速规则需至少配置上传或下载限速值（Kbps > 0）")
		return
	}

	scheduleType := strings.TrimSpace(req.ScheduleType)
	if scheduleType == "" {
		scheduleType = "always"
	}
	weekdays := strings.TrimSpace(req.Weekdays)
	if weekdays == "" {
		weekdays = "1234567"
	}
	startTime := strings.TrimSpace(req.StartTime)
	endTime := strings.TrimSpace(req.EndTime)
	if scheduleType == "always" {
		startTime = "00:00"
		endTime = "23:59"
		weekdays = "1234567"
	} else if startTime == "" || endTime == "" {
		Err(c, http.StatusBadRequest, "请填写起止时间")
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	iface := strings.TrimSpace(req.Interface)
	if iface == "" {
		iface = "all"
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		if req.PolicyType == "block" {
			name = "禁止上网"
		} else {
			name = fmt.Sprintf("限速 ↑%d / ↓%d Kbps", req.UploadKbps, req.DownloadKbps)
		}
	}

	policy := domain.ControlPolicy{
		RouterID:     device.RouterID,
		DeviceID:     device.ID,
		Name:         name,
		PolicyType:   req.PolicyType,
		Interface:    iface,
		UploadKbps:   req.UploadKbps,
		DownloadKbps: req.DownloadKbps,
		ScheduleType: scheduleType,
		Weekdays:     weekdays,
		StartTime:    startTime,
		EndTime:      endTime,
		Enabled:      enabled,
		SyncStatus:   "pending",
	}

	if err := h.db.Create(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "保存规则失败: "+err.Error())
		return
	}

	macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
	prefix := "ig_blk"
	if policy.PolicyType == "qos" {
		prefix = "ig_qos"
	}
	policy.IkuaiTagName = fmt.Sprintf("%s_%s_%d", prefix, macCompact, policy.ID)

	// 尝试立即同步至所属爱快 4.0 路由器
	h.syncPolicyToRouter(c.Request.Context(), &device, &policy)
	_ = h.db.Save(&policy).Error

	OK(c, policy)
}

func (h *PolicyHandler) Toggle(c *gin.Context) {
	var policy domain.ControlPolicy
	if err := h.db.Where("id = ? AND device_id = ?", c.Param("policyId"), c.Param("id")).First(&policy).Error; err != nil {
		Err(c, http.StatusNotFound, "规则不存在")
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "参数错误")
		return
	}

	policy.Enabled = req.Enabled

	var device domain.Device
	if err := h.db.First(&device, policy.DeviceID).Error; err == nil {
		var router domain.Router
		if err := h.db.First(&router, policy.RouterID).Error; err == nil && router.BaseURL != "" && router.Token != "" {
			client := ikuai.NewClient(router.BaseURL, router.Token)
			if policy.IkuaiRuleID == "" {
				h.syncPolicyToRouter(c.Request.Context(), &device, &policy)
			} else {
				var syncErr error
				switch policy.PolicyType {
				case "block":
					syncErr = client.ToggleMacRule(c.Request.Context(), policy.IkuaiRuleID, policy.Enabled)
				case "qos":
					syncErr = client.ToggleQoSMacRule(c.Request.Context(), policy.IkuaiRuleID, policy.Enabled)
				}
				if syncErr != nil {
					policy.SyncStatus = "failed"
					policy.SyncError = syncErr.Error()
				} else {
					policy.SyncStatus = "synced"
					policy.SyncError = ""
				}
			}
		}
	}

	if err := h.db.Save(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "更新规则状态失败")
		return
	}
	OK(c, policy)
}

func (h *PolicyHandler) Sync(c *gin.Context) {
	var policy domain.ControlPolicy
	if err := h.db.Where("id = ? AND device_id = ?", c.Param("policyId"), c.Param("id")).First(&policy).Error; err != nil {
		Err(c, http.StatusNotFound, "规则不存在")
		return
	}
	var device domain.Device
	if err := h.db.First(&device, policy.DeviceID).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	h.syncPolicyToRouter(c.Request.Context(), &device, &policy)
	_ = h.db.Save(&policy).Error
	OK(c, policy)
}

func (h *PolicyHandler) Delete(c *gin.Context) {
	var policy domain.ControlPolicy
	if err := h.db.Where("id = ? AND device_id = ?", c.Param("policyId"), c.Param("id")).First(&policy).Error; err != nil {
		Err(c, http.StatusNotFound, "规则不存在")
		return
	}

	if policy.IkuaiRuleID != "" {
		var router domain.Router
		if err := h.db.First(&router, policy.RouterID).Error; err == nil && router.BaseURL != "" && router.Token != "" {
			client := ikuai.NewClient(router.BaseURL, router.Token)
			switch policy.PolicyType {
			case "block":
				_ = client.DeleteMacRule(c.Request.Context(), policy.IkuaiRuleID)
			case "qos":
				_ = client.DeleteQoSMacRule(c.Request.Context(), policy.IkuaiRuleID)
			}
		}
	}

	if err := h.db.Delete(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "删除规则失败")
		return
	}
	OK(c, gin.H{"deleted_id": policy.ID})
}

func (h *PolicyHandler) syncPolicyToRouter(ctx context.Context, device *domain.Device, policy *domain.ControlPolicy) {
	var router domain.Router
	if err := h.db.First(&router, policy.RouterID).Error; err != nil {
		policy.SyncStatus = "failed"
		policy.SyncError = "所属路由器不存在"
		return
	}
	if router.BaseURL == "" || router.Token == "" {
		policy.SyncStatus = "failed"
		policy.SyncError = "路由器未配置主机地址或 API 令牌"
		return
	}

	client := ikuai.NewClient(router.BaseURL, router.Token)
	comment := fmt.Sprintf("[ikuai-guardian] device=%s policy=%d", device.Alias, policy.ID)
	timeItems := buildIkuaiTimeItems(policy.ScheduleType, policy.Weekdays, policy.StartTime, policy.EndTime)

	// 若已存在旧规则 ID，先尝试删除再重建以保持参数完全一致
	if policy.IkuaiRuleID != "" {
		switch policy.PolicyType {
		case "block":
			_ = client.DeleteMacRule(ctx, policy.IkuaiRuleID)
		case "qos":
			_ = client.DeleteQoSMacRule(ctx, policy.IkuaiRuleID)
		}
		policy.IkuaiRuleID = ""
	}

	var (
		rowID string
		err   error
	)
	switch policy.PolicyType {
	case "block":
		rowID, err = client.CreateMacRule(ctx, policy.IkuaiTagName, device.MAC, comment, policy.Enabled, timeItems)
	case "qos":
		rowID, err = client.CreateQoSMacRule(ctx, policy.IkuaiTagName, device.MAC, policy.Interface, policy.UploadKbps, policy.DownloadKbps, comment, policy.Enabled, timeItems)
	}

	if err != nil {
		policy.SyncStatus = "failed"
		policy.SyncError = err.Error()
		return
	}
	policy.IkuaiRuleID = rowID
	policy.SyncStatus = "synced"
	policy.SyncError = ""
}

// buildIkuaiTimeItems 将周期配置转换为爱快 4.0 规则时间段（自动拆分跨午夜时段）。
func buildIkuaiTimeItems(scheduleType, weekdays, startTime, endTime string) []ikuai.TimeItem {
	if scheduleType == "date" {
		return []ikuai.TimeItem{
			{
				Type:      "date",
				StartTime: startTime,
				EndTime:   endTime,
				Comment:   "ig_managed",
			},
		}
	}
	if weekdays == "" {
		weekdays = "1234567"
	}
	if startTime == "" {
		startTime = "00:00"
	}
	if endTime == "" {
		endTime = "23:59"
	}
	if startTime <= endTime {
		return []ikuai.TimeItem{
			{
				Type:      "weekly",
				Weekdays:  weekdays,
				StartTime: startTime,
				EndTime:   endTime,
				Comment:   "ig_managed",
			},
		}
	}
	// 跨午夜自动拆分为当日与次日两段
	nextDays := shiftWeekdays(weekdays)
	return []ikuai.TimeItem{
		{
			Type:      "weekly",
			Weekdays:  weekdays,
			StartTime: startTime,
			EndTime:   "23:59",
			Comment:   "ig_managed",
		},
		{
			Type:      "weekly",
			Weekdays:  nextDays,
			StartTime: "00:00",
			EndTime:   endTime,
			Comment:   "ig_managed",
		},
	}
}

func shiftWeekdays(days string) string {
	var b strings.Builder
	for _, ch := range days {
		if ch >= '1' && ch <= '6' {
			b.WriteRune(ch + 1)
		} else if ch == '7' {
			b.WriteRune('1')
		}
	}
	if b.Len() == 0 {
		return "1234567"
	}
	return b.String()
}
