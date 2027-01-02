package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"github.com/tonycody/ikuai-guardian/backend/internal/scheduler"
	"gorm.io/gorm"
)

type DeviceHandler struct {
	db     *gorm.DB
	cfg    *config.Config
	engine *scheduler.WatchRestEngine
}

func NewDeviceHandler(db *gorm.DB, cfg *config.Config, engine *scheduler.WatchRestEngine) *DeviceHandler {
	return &DeviceHandler{db: db, cfg: cfg, engine: engine}
}

type discoveredClientItem struct {
	ikuai.DiscoveredClient
	AlreadyManaged bool `json:"already_managed"`
}

// DiscoverClients 从指定爱快 4.0 路由器实时拉取在线/离线终端列表，供选择创建控制设备。
func (h *DeviceHandler) DiscoverClients(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器不存在")
		return
	}
	if router.BaseURL == "" || router.Token == "" {
		Err(c, http.StatusBadRequest, "该路由器尚未配置主机地址或 API 令牌")
		return
	}

	plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	client := ikuai.NewClient(router.BaseURL, plainToken)
	rawClients, err := client.ListClients(c.Request.Context(), 300)
	if err != nil {
		Err(c, http.StatusBadGateway, "从爱快路由器拉取设备列表失败: "+err.Error())
		return
	}

	var existing []domain.Device
	h.db.Where("router_id = ?", router.ID).Find(&existing)
	managedSet := make(map[string]struct{}, len(existing))
	for _, d := range existing {
		managedSet[strings.ToUpper(d.MAC)] = struct{}{}
	}

	items := make([]discoveredClientItem, 0, len(rawClients))
	for _, cl := range rawClients {
		_, managed := managedSet[strings.ToUpper(cl.MAC)]
		items = append(items, discoveredClientItem{
			DiscoveredClient: cl,
			AlreadyManaged:   managed,
		})
	}

	OK(c, gin.H{
		"router_id":   router.ID,
		"router_name": router.Name,
		"clients":     items,
	})
}

// List 查询受控设备列表（支持按 router_id 筛选，返回路由名称与关联规则列表）。
func (h *DeviceHandler) List(c *gin.Context) {
	query := h.db.Model(&domain.Device{}).
		Preload("Policies", func(db *gorm.DB) *gorm.DB {
			return db.Order("id desc")
		}).
		Preload("Policies.WatchRestState")

	if rid := strings.TrimSpace(c.Query("router_id")); rid != "" {
		query = query.Where("router_id = ?", rid)
	}

	var devices []domain.Device
	if err := query.Order("router_id asc, id desc").Find(&devices).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询受控设备失败")
		return
	}

	// 补充路由名称与管理后台地址
	var routers []domain.Router
	h.db.Find(&routers)
	routerNameMap := make(map[uint]string, len(routers))
	routerURLMap := make(map[uint]string, len(routers))
	for _, r := range routers {
		routerNameMap[r.ID] = r.Name
		routerURLMap[r.ID] = r.BaseURL
	}
	// 加载节假日表，为每条规则实时计算「当前状态 + 下一步操作倒计时」
	var holidayRows []domain.HolidayOverride
	h.db.Find(&holidayRows)
	overrides := make(map[string]string, len(holidayRows))
	for _, hr := range holidayRows {
		overrides[hr.Date] = hr.DayType
	}
	now := time.Now()

	for i := range devices {
		devices[i].RouterName = routerNameMap[devices[i].RouterID]
		devices[i].RouterBaseURL = routerURLMap[devices[i].RouterID]
		for j := range devices[i].Policies {
			devices[i].Policies[j].LiveStatus = scheduler.ComputePolicyLiveStatus(
				devices[i].Enabled,
				devices[i].ManualMode,
				&devices[i].Policies[j],
				now,
				overrides,
			)
		}
	}

	OK(c, devices)
}

type createDeviceRequest struct {
	RouterID    uint   `json:"router_id" binding:"required"`
	MAC         string `json:"mac" binding:"required"`
	Alias       string `json:"alias"`
	Hostname    string `json:"hostname"`
	LastIP      string `json:"last_ip"`
	DeviceType  string `json:"device_type"`
	IsProtected bool   `json:"is_protected"`
	IsOnline    bool   `json:"is_online"`
}

func (h *DeviceHandler) Create(c *gin.Context) {
	var req createDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请选择路由器并填写设备 MAC 地址")
		return
	}

	var router domain.Router
	if err := h.db.First(&router, req.RouterID).Error; err != nil {
		Err(c, http.StatusNotFound, "所选路由器不存在")
		return
	}

	mac := normalizeMAC(req.MAC)
	if mac == "" {
		Err(c, http.StatusBadRequest, "MAC 地址格式不正确（示例：AA:BB:CC:DD:EE:FF）")
		return
	}

	var existCount int64
	h.db.Model(&domain.Device{}).Where("router_id = ? AND mac = ?", router.ID, mac).Count(&existCount)
	if existCount > 0 {
		Err(c, http.StatusConflict, "该路由器下已存在此 MAC 的控制设备")
		return
	}

	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		if strings.TrimSpace(req.Hostname) != "" {
			alias = strings.TrimSpace(req.Hostname)
		} else {
			alias = mac
		}
	}
	devType := strings.TrimSpace(req.DeviceType)
	if devType == "" {
		devType = "other"
	}

	now := time.Now()
	device := domain.Device{
		RouterID:    router.ID,
		MAC:         mac,
		Alias:       alias,
		Hostname:    strings.TrimSpace(req.Hostname),
		LastIP:      strings.TrimSpace(req.LastIP),
		DeviceType:  devType,
		Enabled:     true,
		IsProtected: req.IsProtected,
		IsOnline:    req.IsOnline,
		LastSeenAt:  &now,
	}

	if err := h.db.Create(&device).Error; err != nil {
		Err(c, http.StatusInternalServerError, "创建控制设备失败: "+err.Error())
		return
	}
	device.RouterName = router.Name
	device.Policies = []domain.ControlPolicy{}
	rid := device.RouterID
	did := device.ID
	recordOperation(h.db, c, &rid, &did, device.Alias, "device.create", "device", strconv.FormatUint(uint64(device.ID), 10),
		fmt.Sprintf("在路由「%s」下添加控制设备「%s」(%s)", router.Name, device.Alias, device.MAC))
	OK(c, device)
}

type updateDeviceRequest struct {
	Alias       string `json:"alias"`
	DeviceType  string `json:"device_type"`
	IsProtected *bool  `json:"is_protected"`
}

func (h *DeviceHandler) Update(c *gin.Context) {
	var device domain.Device
	if err := h.db.First(&device, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	var req updateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "参数格式错误")
		return
	}

	if alias := strings.TrimSpace(req.Alias); alias != "" {
		device.Alias = alias
	}
	if devType := strings.TrimSpace(req.DeviceType); devType != "" {
		device.DeviceType = devType
	}
	if req.IsProtected != nil {
		device.IsProtected = *req.IsProtected
	}

	if err := h.db.Save(&device).Error; err != nil {
		Err(c, http.StatusInternalServerError, "更新设备信息失败")
		return
	}
	rid := device.RouterID
	did := device.ID
	recordOperation(h.db, c, &rid, &did, device.Alias, "device.update", "device", strconv.FormatUint(uint64(device.ID), 10),
		fmt.Sprintf("修改控制设备「%s」(%s) 信息", device.Alias, device.MAC))
	OK(c, device)
}

// Toggle 启用或停用某个控制设备：
// - 停用时：立即停用该设备在爱快路由器上的全部规则，设备不受控制（本地规则配置保留）；
// - 启用时：立即恢复该设备下所有已启用规则并在爱快路由器上实时生效。
func (h *DeviceHandler) Toggle(c *gin.Context) {
	var device domain.Device
	if err := h.db.Preload("Policies").First(&device, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "参数错误")
		return
	}

	device.Enabled = req.Enabled
	if err := h.db.Save(&device).Error; err != nil {
		Err(c, http.StatusInternalServerError, "更新设备启用状态失败")
		return
	}

	var router domain.Router
	hasRouter := h.db.First(&router, device.RouterID).Error == nil && router.BaseURL != "" && router.Token != ""
	var client *ikuai.Client
	if hasRouter {
		plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
		client = ikuai.NewClient(router.BaseURL, plainToken)
	}

	if !device.Enabled && hasRouter && device.ManualIkuaiRuleID != "" {
		_ = client.ToggleMacRule(c.Request.Context(), device.ManualIkuaiRuleID, false)
	}

	hasWatchRest := false
	for i := range device.Policies {
		p := &device.Policies[i]
		if p.PolicyType == "watch_rest" {
			hasWatchRest = true
			if h.engine != nil {
				h.engine.ClearCache(p.ID)
			}
		}

		if !device.Enabled {
			// 设备停用：强制停用爱快上的对应规则，立即放行
			if hasRouter && p.IkuaiRuleID != "" {
				var err error
				switch p.PolicyType {
				case "block", "watch_rest":
					err = client.ToggleMacRule(c.Request.Context(), p.IkuaiRuleID, false)
				case "qos":
					err = client.ToggleQoSMacRule(c.Request.Context(), p.IkuaiRuleID, false)
				}
				if err != nil {
					p.SyncStatus = "failed"
					p.SyncError = err.Error()
				} else {
					p.SyncStatus = "synced"
					p.SyncError = ""
				}
				_ = h.db.Save(p).Error
			}
			continue
		}

		// 设备重新启用：对已启用的 block / qos 规则立即恢复生效
		if p.Enabled && p.PolicyType != "watch_rest" && hasRouter {
			if p.IkuaiRuleID != "" {
				var err error
				switch p.PolicyType {
				case "block":
					err = client.ToggleMacRule(c.Request.Context(), p.IkuaiRuleID, true)
				case "qos":
					err = client.ToggleQoSMacRule(c.Request.Context(), p.IkuaiRuleID, true)
				}
				if err != nil {
					p.SyncStatus = "failed"
					p.SyncError = err.Error()
				} else {
					p.SyncStatus = "synced"
					p.SyncError = ""
				}
				_ = h.db.Save(p).Error
			} else {
				// 尚未在爱快创建的规则立即创建下发
				ph := NewPolicyHandler(h.db, h.cfg, h.engine)
				ph.syncPolicyToRouter(c.Request.Context(), &device, p)
				_ = h.db.Save(p).Error
			}
		}
	}

	if device.Enabled && hasWatchRest && h.engine != nil {
		h.engine.Tick(c.Request.Context())
	}

	_ = h.db.Preload("Policies", func(db *gorm.DB) *gorm.DB {
		return db.Order("id desc")
	}).Preload("Policies.WatchRestState").First(&device, device.ID).Error
	if hasRouter {
		device.RouterName = router.Name
	}

	rid := device.RouterID
	did := device.ID
	act := "device.disable"
	desc := fmt.Sprintf("停用控制设备「%s」(%s)，规则已失效且设备不再受控", device.Alias, device.MAC)
	if device.Enabled {
		act = "device.enable"
		desc = fmt.Sprintf("启用控制设备「%s」(%s)，其配置的规则已实时生效", device.Alias, device.MAC)
	}
	recordOperation(h.db, c, &rid, &did, device.Alias, act, "device", strconv.FormatUint(uint64(device.ID), 10), desc)
	if h.engine != nil {
		voiceMsg := fmt.Sprintf("%s网络管控已停用，当前不受限制", device.Alias)
		if device.Enabled {
			voiceMsg = fmt.Sprintf("%s网络管控已启用", device.Alias)
		}
		h.engine.NotifyDeviceEvent(&device, "rule_change", "notify.rule_change", voiceMsg)
	}

	OK(c, device)
}

// SetManualMode 设置设备级最高优先级手动控制模式：allow（强制允许上网）、block（强制禁止上网）、auto（恢复按规则运行）。
// 当 mode 为 allow 或 block 时，当前设备的所有管控规则将不执行，由手动模式最高优先级接管。
func (h *DeviceHandler) SetManualMode(c *gin.Context) {
	var device domain.Device
	if err := h.db.Preload("Policies").First(&device, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	var req struct {
		Mode string `json:"mode" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "参数错误")
		return
	}

	mode := strings.TrimSpace(req.Mode)
	if mode != "auto" && mode != "allow" && mode != "block" {
		Err(c, http.StatusBadRequest, "mode 仅支持 allow、block 或 auto")
		return
	}
	if mode == "block" && device.IsProtected {
		Err(c, http.StatusBadRequest, "该设备已开启防误锁保护，禁止手动断网")
		return
	}

	var router domain.Router
	if err := h.db.First(&router, device.RouterID).Error; err != nil || router.BaseURL == "" || router.Token == "" {
		Err(c, http.StatusBadRequest, "所属爱快路由器未配置或不存在")
		return
	}
	plainToken, err := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	if err != nil {
		Err(c, http.StatusInternalServerError, "解密路由令牌失败")
		return
	}
	client := ikuai.NewClient(router.BaseURL, plainToken)

	prevMode := device.ManualMode
	switch mode {
	case "allow":
		// 强制允许上网：立即停用爱快上该设备的全部规则（包括手动断网规则与所有策略规则）
		for i := range device.Policies {
			p := &device.Policies[i]
			if p.IkuaiRuleID != "" {
				var toggleErr error
				switch p.PolicyType {
				case "block", "watch_rest":
					toggleErr = client.ToggleMacRule(c.Request.Context(), p.IkuaiRuleID, false)
				case "qos":
					toggleErr = client.ToggleQoSMacRule(c.Request.Context(), p.IkuaiRuleID, false)
				}
				if toggleErr != nil {
					Err(c, http.StatusBadGateway, "同步爱快放行失败: "+toggleErr.Error())
					return
				}
			}
			if h.engine != nil {
				h.engine.ClearCache(p.ID)
			}
		}
		if device.ManualIkuaiRuleID != "" {
			if toggleErr := client.ToggleMacRule(c.Request.Context(), device.ManualIkuaiRuleID, false); toggleErr != nil {
				Err(c, http.StatusBadGateway, "停用手动断网规则失败: "+toggleErr.Error())
				return
			}
		}
		device.ManualMode = "allow"

	case "block":
		// 强制禁止上网：先校验爱快侧真实存在的 MAC 规则，若已有该设备对应的策略规则则直接启用，避免重复创建同 MAC 规则
		remoteRules, _ := client.ListMacRules(c.Request.Context(), 500)
		remoteIDSet := make(map[string]struct{}, len(remoteRules))
		for _, rr := range remoteRules {
			remoteIDSet[rr.ID] = struct{}{}
		}
		blockedViaPolicy := false
		for i := range device.Policies {
			p := &device.Policies[i]
			if (p.PolicyType == "watch_rest" || p.PolicyType == "block") && p.IkuaiRuleID != "" {
				if _, exists := remoteIDSet[p.IkuaiRuleID]; exists {
					if toggleErr := client.ToggleMacRule(c.Request.Context(), p.IkuaiRuleID, true); toggleErr == nil {
						blockedViaPolicy = true
						break
					}
				}
			}
		}
		if !blockedViaPolicy {
			if device.ManualIkuaiRuleID != "" {
				if _, exists := remoteIDSet[device.ManualIkuaiRuleID]; !exists {
					device.ManualIkuaiRuleID = ""
				} else if toggleErr := client.ToggleMacRule(c.Request.Context(), device.ManualIkuaiRuleID, true); toggleErr != nil {
					device.ManualIkuaiRuleID = ""
				}
			}
			if device.ManualIkuaiRuleID == "" {
				macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
				if len(macCompact) > 6 {
					macCompact = macCompact[len(macCompact)-6:]
				}
				tag := fmt.Sprintf("ig_%s_m", macCompact)
				comment := fmt.Sprintf("ig_manual_d%d", device.ID)
				allDay := []ikuai.TimeItem{{
					Type:      "weekly",
					Weekdays:  "1234567",
					StartTime: "00:00",
					EndTime:   "23:59",
					Comment:   "ig_manual_block",
				}}
				rowID, createErr := client.CreateMacRule(c.Request.Context(), tag, device.MAC, comment, true, allDay)
				if createErr != nil {
					Err(c, http.StatusBadGateway, "在爱快创建强制断网规则失败: "+createErr.Error())
					return
				}
				device.ManualIkuaiRuleID = rowID
			}
		}
		for i := range device.Policies {
			if h.engine != nil {
				h.engine.ClearCache(device.Policies[i].ID)
			}
		}
		device.ManualMode = "block"

	case "auto":
		// 恢复按规则运行：仅当存在独立的手动断网规则（且未与任何策略共用 rowid）时才删除它，绝不误删策略规则
		if device.ManualIkuaiRuleID != "" {
			sharedWithPolicy := false
			for _, p := range device.Policies {
				if p.IkuaiRuleID == device.ManualIkuaiRuleID {
					sharedWithPolicy = true
					break
				}
			}
			if !sharedWithPolicy {
				if delErr := client.DeleteMacRule(c.Request.Context(), device.ManualIkuaiRuleID); delErr != nil {
					_ = client.ToggleMacRule(c.Request.Context(), device.ManualIkuaiRuleID, false)
				} else {
					device.ManualIkuaiRuleID = ""
				}
			} else {
				device.ManualIkuaiRuleID = ""
			}
		}
		device.ManualMode = "auto"
		for i := range device.Policies {
			if h.engine != nil {
				h.engine.ClearCache(device.Policies[i].ID)
			}
		}
	}

	if err := h.db.Save(&device).Error; err != nil {
		Err(c, http.StatusInternalServerError, "保存设备控制模式失败")
		return
	}

	if mode == "auto" && device.Enabled && h.engine != nil {
		h.engine.Tick(c.Request.Context())
	}

	rid := device.RouterID
	did := device.ID
	act := "device.manual_" + mode
	var desc string
	switch mode {
	case "allow":
		desc = fmt.Sprintf("手动设置设备「%s」(%s)为「允许上网」（最高优先级，所有规则暂不执行）", device.Alias, device.MAC)
	case "block":
		desc = fmt.Sprintf("手动设置设备「%s」(%s)为「禁止上网」（最高优先级，所有规则暂不执行）", device.Alias, device.MAC)
	default:
		if prevMode == "allow" {
			desc = fmt.Sprintf("取消设备「%s」(%s)的手动允许上网，已恢复按管控规则自动执行", device.Alias, device.MAC)
		} else if prevMode == "block" {
			desc = fmt.Sprintf("取消设备「%s」(%s)的手动禁止上网，已恢复按管控规则自动执行", device.Alias, device.MAC)
		} else {
			desc = fmt.Sprintf("取消设备「%s」(%s)的手动覆盖，已恢复按管控规则自动执行", device.Alias, device.MAC)
		}
	}
	recordOperation(h.db, c, &rid, &did, device.Alias, act, "device", strconv.FormatUint(uint64(device.ID), 10), desc)
	if h.engine != nil {
		var voiceMsg string
		switch mode {
		case "allow":
			voiceMsg = fmt.Sprintf("%s已手动允许上网", device.Alias)
		case "block":
			voiceMsg = fmt.Sprintf("%s已手动禁止上网", device.Alias)
		default:
			if prevMode == "allow" {
				voiceMsg = fmt.Sprintf("%s已取消手动允许上网，恢复按规则自动控制", device.Alias)
			} else if prevMode == "block" {
				voiceMsg = fmt.Sprintf("%s已取消手动禁止上网，恢复按规则自动控制", device.Alias)
			} else {
				voiceMsg = fmt.Sprintf("%s已恢复按规则自动控制", device.Alias)
			}
		}
		h.engine.NotifyDeviceEvent(&device, "manual", "notify.manual_"+mode, voiceMsg)
	}

	OK(c, device)
}

func (h *DeviceHandler) Delete(c *gin.Context) {
	var device domain.Device
	if err := h.db.Preload("Policies").First(&device, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "控制设备不存在")
		return
	}

	force := c.Query("force") == "true"
	cleanedRemote := 0
	var cleanupErrs []string

	// 逆向清理：删除该设备在爱快 4.0 路由器上的全部规则 + 手动断网规则 + 按设备 MAC 命名空间扫尾
	var router domain.Router
	if (len(device.Policies) > 0 || device.ManualIkuaiRuleID != "") && h.db.First(&router, device.RouterID).Error == nil && router.BaseURL != "" && router.Token != "" {
		plainToken, _ := crypto.Decrypt(h.cfg.SecretKey, router.Token)
		client := ikuai.NewClient(router.BaseURL, plainToken)
		if device.ManualIkuaiRuleID != "" {
			if delErr := client.DeleteMacRule(c.Request.Context(), device.ManualIkuaiRuleID); delErr != nil {
				cleanupErrs = append(cleanupErrs, fmt.Sprintf("手动断网规则(%s): %v", device.ManualIkuaiRuleID, delErr))
			} else {
				cleanedRemote++
			}
		}
		for _, p := range device.Policies {
			if p.IkuaiRuleID == "" {
				continue
			}
			var delErr error
			switch p.PolicyType {
			case "block", "watch_rest":
				delErr = client.DeleteMacRule(c.Request.Context(), p.IkuaiRuleID)
			case "qos":
				delErr = client.DeleteQoSMacRule(c.Request.Context(), p.IkuaiRuleID)
			}
			if delErr != nil {
				cleanupErrs = append(cleanupErrs, fmt.Sprintf("规则 %s(%s): %v", p.IkuaiTagName, p.IkuaiRuleID, delErr))
			} else {
				cleanedRemote++
			}
		}

		macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
		macShort := macCompact
		if len(macShort) > 6 {
			macShort = macShort[len(macShort)-6:]
		}
		swept, sweepErr := client.CleanupManagedRules(c.Request.Context(), func(tag string) bool {
			lt := strings.ToLower(tag)
			return strings.Contains(lt, "_"+macCompact+"_") || strings.Contains(lt, "_"+macShort+"_")
		})
		cleanedRemote += swept
		if sweepErr != nil {
			cleanupErrs = append(cleanupErrs, sweepErr.Error())
		}
	}

	if len(cleanupErrs) > 0 && !force {
		Err(c, http.StatusBadGateway, fmt.Sprintf("清理爱快路由器上该设备的规则失败，为防止路由器残留脏规则已中止删除：%s。请恢复路由连通性后重试，或使用强制删除。", strings.Join(cleanupErrs, "; ")))
		return
	}

	for _, p := range device.Policies {
		if h.engine != nil {
			h.engine.ClearCache(p.ID)
		}
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("device_id = ?", device.ID).Delete(&domain.WatchRestState{}).Error; err != nil {
			return err
		}
		if err := tx.Where("device_id = ?", device.ID).Delete(&domain.ControlPolicy{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&device).Error; err != nil {
			return err
		}
		uid, uname := currentActor(c)
		return tx.Create(&domain.AuditLog{
			Category:   "operation",
			UserID:     uid,
			Username:   uname,
			ClientIP:   c.ClientIP(),
			Action:     "device.delete",
			TargetType: "device",
			TargetID:   strconv.FormatUint(uint64(device.ID), 10),
			Detail:     fmt.Sprintf("删除控制设备 %s(%s)，清理本地策略 %d 条、爱快远端规则 %d 条 (force=%v)", device.Alias, device.MAC, len(device.Policies), cleanedRemote, force),
			Status:     "success",
		}).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "删除控制设备失败: "+err.Error())
		return
	}

	OK(c, gin.H{
		"deleted_id":     device.ID,
		"cleaned_remote": cleanedRemote,
		"cleaned_policy": len(device.Policies),
	})
}

func normalizeMAC(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return ""
	}
	for _, p := range parts {
		if len(p) != 2 {
			return ""
		}
		for _, ch := range p {
			if !((ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F')) {
				return ""
			}
		}
	}
	return strings.Join(parts, ":")
}
