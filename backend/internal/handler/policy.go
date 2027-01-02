package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"github.com/tonycody/ikuai-guardian/backend/internal/scheduler"
	"gorm.io/gorm"
)

type PolicyHandler struct {
	db     *gorm.DB
	cfg    *config.Config
	engine *scheduler.WatchRestEngine
}

func NewPolicyHandler(db *gorm.DB, cfg *config.Config, engine *scheduler.WatchRestEngine) *PolicyHandler {
	return &PolicyHandler{db: db, cfg: cfg, engine: engine}
}

func (h *PolicyHandler) ListByDevice(c *gin.Context) {
	var policies []domain.ControlPolicy
	if err := h.db.Preload("WatchRestState").Where("device_id = ?", c.Param("id")).Order("id desc").Find(&policies).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询设备规则失败")
		return
	}
	OK(c, policies)
}

type createPolicyRequest struct {
	Name            string                  `json:"name"`
	PolicyType      string                  `json:"policy_type" binding:"required"` // block | qos | watch_rest
	Interface       string                  `json:"interface"`
	UploadKbps      int                     `json:"upload_kbps"`
	DownloadKbps    int                     `json:"download_kbps"`
	ScheduleType    string                  `json:"schedule_type"` // always | weekly | date
	Weekdays        string                  `json:"weekdays"`
	StartTime       string                  `json:"start_time"`
	EndTime         string                  `json:"end_time"`
	Enabled         *bool                   `json:"enabled"`
	WatchRestConfig *domain.WatchRestConfig `json:"watch_rest_config"`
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

	if req.PolicyType != "block" && req.PolicyType != "qos" && req.PolicyType != "watch_rest" {
		Err(c, http.StatusBadRequest, "规则类型仅支持 block、qos 或 watch_rest")
		return
	}
	if device.IsProtected && (req.PolicyType == "block" || req.PolicyType == "watch_rest") {
		Err(c, http.StatusForbidden, "该设备已开启防误锁保护，禁止创建断网或上网管控规则")
		return
	}
	if req.PolicyType == "qos" && req.UploadKbps <= 0 && req.DownloadKbps <= 0 {
		Err(c, http.StatusBadRequest, "限速规则需至少配置上传或下载限速值（Kbps > 0）")
		return
	}

	var extraConfig string
	if req.PolicyType == "watch_rest" {
		if req.WatchRestConfig == nil {
			Err(c, http.StatusBadRequest, "请填写上网管控规则配置")
			return
		}
		cfg := *req.WatchRestConfig
		if cfg.ActionMode == "" {
			cfg.ActionMode = "allow"
		}
		if cfg.ActionMode != "allow" && cfg.ActionMode != "block" {
			Err(c, http.StatusBadRequest, "控制模式仅支持 allow（允许上网）或 block（禁止上网）")
			return
		}
		if cfg.CycleEnabled {
			if cfg.WatchLimitMin <= 0 {
				Err(c, http.StatusBadRequest, "开启计时循环时，单次可用时长需大于 0 分钟")
				return
			}
			if cfg.RestDurationMin <= 0 {
				cfg.RestDurationMin = 15
			}
		} else {
			cfg.WatchLimitMin = 0
		}
		if !cfg.ApplyWorkday && !cfg.ApplyHoliday && !cfg.ApplyCustomRange {
			Err(c, http.StatusBadRequest, "请至少勾选「工作日」、「节假日」或「自定义日期区间」中的一项")
			return
		}
		if cfg.ApplyCustomRange {
			if strings.TrimSpace(cfg.DateStart) == "" || strings.TrimSpace(cfg.DateEnd) == "" {
				Err(c, http.StatusBadRequest, "勾选自定义日期区间后需填写开始日期和结束日期")
				return
			}
			if cfg.DateStart > cfg.DateEnd {
				Err(c, http.StatusBadRequest, "开始日期不能晚于结束日期")
				return
			}
		}
		if !cfg.AllDay {
			if strings.TrimSpace(cfg.StartTime) == "" {
				cfg.StartTime = "07:00"
			}
			if strings.TrimSpace(cfg.EndTime) == "" {
				cfg.EndTime = "21:00"
			}
		}
		if err := normalizeAndValidateNotify(cfg.Notification); err != nil {
			Err(c, http.StatusBadRequest, err.Error())
			return
		}
		b, _ := json.Marshal(cfg)
		extraConfig = string(b)
	}

	scheduleType := strings.TrimSpace(req.ScheduleType)
	if scheduleType == "" || req.PolicyType == "watch_rest" {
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
		switch req.PolicyType {
		case "block":
			name = "禁止上网"
		case "qos":
			name = fmt.Sprintf("限速 ↑%d / ↓%d Kbps", req.UploadKbps, req.DownloadKbps)
		case "watch_rest":
			name = autoPolicyName(*req.WatchRestConfig)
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
		ExtraConfig:  extraConfig,
	}

	if err := h.db.Create(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "保存规则失败: "+err.Error())
		return
	}

	macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
	macShort := macCompact
	if len(macShort) > 6 {
		macShort = macShort[len(macShort)-6:]
	}
	policy.IkuaiTagName = fmt.Sprintf("ig_%s_%d", macShort, policy.ID)
	_ = h.db.Save(&policy).Error

	if policy.PolicyType == "watch_rest" {
		state := domain.WatchRestState{
			PolicyID: policy.ID,
			DeviceID: device.ID,
			State:    "idle",
		}
		_ = h.db.Create(&state).Error
		if !device.Enabled {
			policy.SyncStatus = "pending"
			policy.SyncError = "设备当前已停用，启用设备后规则将实时生效"
			_ = h.db.Save(&policy).Error
		} else if h.engine != nil {
			h.engine.Tick(c.Request.Context())
		}
		_ = h.db.Preload("WatchRestState").First(&policy, policy.ID).Error
		rid, did := device.RouterID, device.ID
		recordOperation(h.db, c, &rid, &did, device.Alias, "policy.create", "policy", fmt.Sprintf("%d", policy.ID),
			fmt.Sprintf("为设备「%s」创建上网管控规则「%s」", device.Alias, policy.Name))
		OK(c, policy)
		return
	}

	if !device.Enabled {
		policy.SyncStatus = "pending"
		policy.SyncError = "设备当前已停用，启用设备后规则将实时生效"
		_ = h.db.Save(&policy).Error
		rid, did := device.RouterID, device.ID
		recordOperation(h.db, c, &rid, &did, device.Alias, "policy.create", "policy", fmt.Sprintf("%d", policy.ID),
			fmt.Sprintf("为设备「%s」创建规则「%s」(%s)", device.Alias, policy.Name, policy.PolicyType))
		OK(c, policy)
		return
	}

	h.syncPolicyToRouter(c.Request.Context(), &device, &policy)
	_ = h.db.Save(&policy).Error
	rid, did := device.RouterID, device.ID
	recordOperation(h.db, c, &rid, &did, device.Alias, "policy.create", "policy", fmt.Sprintf("%d", policy.ID),
		fmt.Sprintf("为设备「%s」创建规则「%s」(%s)", device.Alias, policy.Name, policy.PolicyType))
	OK(c, policy)
}

// Update 修改已配置的设备规则，并在保存后立即重评估并同步到爱快 4.0 路由器。
func (h *PolicyHandler) Update(c *gin.Context) {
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

	var req createPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "规则参数不合法")
		return
	}

	if req.WatchRestConfig != nil {
		cfg := *req.WatchRestConfig
		if cfg.ActionMode == "" {
			cfg.ActionMode = "allow"
		}
		if cfg.ActionMode != "allow" && cfg.ActionMode != "block" {
			Err(c, http.StatusBadRequest, "控制模式仅支持 allow 或 block")
			return
		}
		if cfg.CycleEnabled {
			if cfg.WatchLimitMin <= 0 {
				Err(c, http.StatusBadRequest, "开启计时循环时，单次可用时长需大于 0 分钟")
				return
			}
			if cfg.RestDurationMin <= 0 {
				cfg.RestDurationMin = 15
			}
		} else {
			cfg.WatchLimitMin = 0
		}
		if !cfg.ApplyWorkday && !cfg.ApplyHoliday && !cfg.ApplyCustomRange {
			Err(c, http.StatusBadRequest, "请至少勾选「工作日」、「节假日」或「自定义日期区间」中的一项")
			return
		}
		if cfg.ApplyCustomRange {
			if strings.TrimSpace(cfg.DateStart) == "" || strings.TrimSpace(cfg.DateEnd) == "" {
				Err(c, http.StatusBadRequest, "勾选自定义日期区间后需填写开始日期和结束日期")
				return
			}
			if cfg.DateStart > cfg.DateEnd {
				Err(c, http.StatusBadRequest, "开始日期不能晚于结束日期")
				return
			}
		}
		if !cfg.AllDay {
			if strings.TrimSpace(cfg.StartTime) == "" {
				cfg.StartTime = "07:00"
			}
			if strings.TrimSpace(cfg.EndTime) == "" {
				cfg.EndTime = "21:00"
			}
		}
		if err := normalizeAndValidateNotify(cfg.Notification); err != nil {
			Err(c, http.StatusBadRequest, err.Error())
			return
		}
		var oldCfg domain.WatchRestConfig
		_ = json.Unmarshal([]byte(policy.ExtraConfig), &oldCfg)
		oldAutoName := autoPolicyName(oldCfg)

		b, _ := json.Marshal(cfg)
		policy.PolicyType = "watch_rest"
		policy.ExtraConfig = string(b)

		name := strings.TrimSpace(req.Name)
		// 若未填名称，或当前提交的名称仍是旧的自动生成名称（用户未手动自定义过名称），则按最新参数自动更新名称
		if name == "" || name == oldAutoName || isAutoGeneratedPolicyName(name) {
			name = autoPolicyName(cfg)
		}
		policy.Name = name
	} else if name := strings.TrimSpace(req.Name); name != "" {
		policy.Name = name
	}

	if err := h.db.Save(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "更新规则失败")
		return
	}

	if h.engine != nil {
		h.engine.ClearCache(policy.ID)
		if device.Enabled && policy.Enabled {
			h.engine.Tick(c.Request.Context())
		}
	}

	_ = h.db.Preload("WatchRestState").First(&policy, policy.ID).Error
	rid, did := device.RouterID, device.ID
	recordOperation(h.db, c, &rid, &did, device.Alias, "policy.update", "policy", fmt.Sprintf("%d", policy.ID),
		fmt.Sprintf("修改设备「%s」的规则「%s」", device.Alias, policy.Name))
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
		if !device.Enabled {
			policy.SyncStatus = "pending"
			policy.SyncError = "设备当前已停用，启用设备后规则将实时生效"
		} else {
			var router domain.Router
			if err := h.db.First(&router, policy.RouterID).Error; err == nil && router.BaseURL != "" && router.Token != "" {
				plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	client := ikuai.NewClient(router.BaseURL, plainToken)
				if policy.PolicyType == "watch_rest" {
					if h.engine != nil {
						h.engine.ClearCache(policy.ID)
					}
					// 若设备当前处于最高优先级手动「禁止上网」模式，暂停单条规则时不得向爱快下发解禁，避免误放行
					if !policy.Enabled && policy.IkuaiRuleID != "" && device.ManualMode != "block" {
						_ = client.ToggleMacRule(c.Request.Context(), policy.IkuaiRuleID, false)
					}
				} else if policy.IkuaiRuleID == "" {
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
	}

	if err := h.db.Save(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "更新规则状态失败")
		return
	}
	if device.Enabled && policy.PolicyType == "watch_rest" && policy.Enabled && h.engine != nil {
		h.engine.Tick(c.Request.Context())
	}
	_ = h.db.Preload("WatchRestState").First(&policy, policy.ID).Error
	rid, did := policy.RouterID, policy.DeviceID
	act := "policy.disable"
	desc := fmt.Sprintf("暂停设备「%s」的规则「%s」", device.Alias, policy.Name)
	if policy.Enabled {
		act = "policy.enable"
		desc = fmt.Sprintf("启用设备「%s」的规则「%s」", device.Alias, policy.Name)
	}
	recordOperation(h.db, c, &rid, &did, device.Alias, act, "policy", fmt.Sprintf("%d", policy.ID), desc)
	if h.engine != nil {
		voiceMsg := fmt.Sprintf("%s管控规则已暂停", device.Alias)
		if policy.Enabled {
			voiceMsg = fmt.Sprintf("%s管控规则已启用", device.Alias)
		}
		h.engine.NotifyPolicyEvent(&device, &policy, "rule_change", "notify.rule_change", voiceMsg)
	}
	OK(c, policy)
}

// ResetWatchRestState 手动重置使用/休息计时并解除当前强制休息状态。
func (h *PolicyHandler) ResetWatchRestState(c *gin.Context) {
	var policy domain.ControlPolicy
	if err := h.db.Where("id = ? AND device_id = ?", c.Param("policyId"), c.Param("id")).First(&policy).Error; err != nil {
		Err(c, http.StatusNotFound, "规则不存在")
		return
	}
	if policy.PolicyType != "watch_rest" {
		Err(c, http.StatusBadRequest, "仅支持计时循环规则重置计时")
		return
	}

	h.db.Model(&domain.WatchRestState{}).Where("policy_id = ?", policy.ID).Updates(map[string]any{
		"state":                 "idle",
		"accumulated_watch_sec": 0,
		"accumulated_idle_sec":  0,
		"rest_until":            nil,
	})
	if h.engine != nil {
		h.engine.ClearCache(policy.ID)
		h.engine.Tick(c.Request.Context())
	}
	_ = h.db.Preload("WatchRestState").First(&policy, policy.ID).Error
	var dev domain.Device
	_ = h.db.First(&dev, policy.DeviceID).Error
	rid, did := policy.RouterID, policy.DeviceID
	recordOperation(h.db, c, &rid, &did, dev.Alias, "policy.reset", "policy", fmt.Sprintf("%d", policy.ID),
		fmt.Sprintf("手动重置设备「%s」规则「%s」的使用/休息计时", dev.Alias, policy.Name))
	if h.engine != nil {
		h.engine.NotifyPolicyEvent(&dev, &policy, "rule_change", "notify.rule_reset",
			fmt.Sprintf("%s使用计时已重置，可重新开始使用", dev.Alias))
	}
	OK(c, policy)
}

func (h *PolicyHandler) Sync(c *gin.Context) {
	var policy domain.ControlPolicy
	if err := h.db.Where("id = ? AND device_id = ?", c.Param("policyId"), c.Param("id")).First(&policy).Error; err != nil {
		Err(c, http.StatusNotFound, "规则不存在")
		return
	}
	if policy.PolicyType == "watch_rest" {
		if h.engine != nil {
			h.engine.ClearCache(policy.ID)
			h.engine.Tick(c.Request.Context())
		}
		_ = h.db.Preload("WatchRestState").First(&policy, policy.ID).Error
		OK(c, policy)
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

	force := c.Query("force") == "true"
	var delErr error

	if policy.IkuaiRuleID != "" {
		var router domain.Router
		if err := h.db.First(&router, policy.RouterID).Error; err == nil && router.BaseURL != "" && router.Token != "" {
			plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	client := ikuai.NewClient(router.BaseURL, plainToken)
			switch policy.PolicyType {
			case "block", "watch_rest":
				delErr = client.DeleteMacRule(c.Request.Context(), policy.IkuaiRuleID)
			case "qos":
				delErr = client.DeleteQoSMacRule(c.Request.Context(), policy.IkuaiRuleID)
			}
		}
	}

	if delErr != nil && !force {
		Err(c, http.StatusBadGateway, fmt.Sprintf("删除爱快路由器上的规则 %s(%s) 失败，为防止残留脏规则已中止删除：%v。请恢复路由连通性后重试，或使用强制删除。", policy.IkuaiTagName, policy.IkuaiRuleID, delErr))
		return
	}

	if h.engine != nil {
		h.engine.ClearCache(policy.ID)
	}
	_ = h.db.Where("policy_id = ?", policy.ID).Delete(&domain.WatchRestState{}).Error
	if err := h.db.Delete(&policy).Error; err != nil {
		Err(c, http.StatusInternalServerError, "删除规则失败")
		return
	}
	var dev domain.Device
	_ = h.db.First(&dev, policy.DeviceID).Error
	rid, did := policy.RouterID, policy.DeviceID
	recordOperation(h.db, c, &rid, &did, dev.Alias, "policy.delete", "policy", fmt.Sprintf("%d", policy.ID),
		fmt.Sprintf("删除设备「%s」的规则「%s」(%s)", dev.Alias, policy.Name, policy.PolicyType))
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

	plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	client := ikuai.NewClient(router.BaseURL, plainToken)
	comment := fmt.Sprintf("ig_managed policy_%d", policy.ID)
	timeItems := buildIkuaiTimeItems(policy.ScheduleType, policy.Weekdays, policy.StartTime, policy.EndTime)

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

func normalizeAndValidateNotify(n *domain.PolicyNotifyConfig) error {
	if n == nil || !n.Enabled {
		return nil
	}
	speakers := n.ResolveSpeakers()
	if len(speakers) == 0 {
		return fmt.Errorf("开启语音通知时请至少选择一个 Home Assistant 音箱")
	}
	n.Speakers = speakers
	n.EntityID = speakers[0].EntityID
	n.EntityName = speakers[0].EntityName
	n.SpeakMode = speakers[0].SpeakMode
	n.TTSEntity = strings.TrimSpace(n.TTSEntity)
	if n.AdvanceMinutes <= 0 {
		n.AdvanceMinutes = 3
	}
	if n.AdvanceMinutes > 30 {
		n.AdvanceMinutes = 30
	}
	return nil
}

func autoPolicyName(cfg domain.WatchRestConfig) string {
	if cfg.CycleEnabled && cfg.WatchLimitMin > 0 {
		return fmt.Sprintf("用 %d 分钟休 %d 分钟", cfg.WatchLimitMin, cfg.RestDurationMin)
	}
	suffix := "可用"
	if cfg.ActionMode == "block" {
		suffix = "禁止"
	}
	if cfg.AllDay {
		return "全天" + suffix
	}
	st := strings.TrimSpace(cfg.StartTime)
	et := strings.TrimSpace(cfg.EndTime)
	if st == "" {
		st = "07:00"
	}
	if et == "" {
		et = "21:00"
	}
	return fmt.Sprintf("%s ~ %s 时段%s", st, et, suffix)
}

func isAutoGeneratedPolicyName(name string) bool {
	if name == "允许上网规则" || name == "禁止上网规则" || name == "全天可用" || name == "全天禁止" {
		return true
	}
	for _, prefix := range []string{"允许上网（用", "禁止上网（用"} {
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, "分）") {
			return true
		}
	}
	if strings.HasPrefix(name, "用 ") && strings.Contains(name, " 分钟休 ") && strings.HasSuffix(name, " 分钟") {
		return true
	}
	if strings.Contains(name, " ~ ") && (strings.HasSuffix(name, " 时段可用") || strings.HasSuffix(name, " 时段禁止")) {
		return true
	}
	return false
}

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
