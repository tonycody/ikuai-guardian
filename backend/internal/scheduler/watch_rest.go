package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"gorm.io/gorm"
)

// IsHoliday 判断指定日期是否为节假日（优先读取 HolidayOverride，其次默认周六/周日为节假日）。
func IsHoliday(now time.Time, overrides map[string]string) bool {
	dateKey := now.Format("2006-01-02")
	if dayType, ok := overrides[dateKey]; ok {
		return dayType == "holiday"
	}
	wd := now.Weekday()
	return wd == time.Saturday || wd == time.Sunday
}

// normalizeWatchRestConfig 规范化配置并向后兼容旧字段。
func normalizeWatchRestConfig(cfg domain.WatchRestConfig) domain.WatchRestConfig {
	if cfg.ActionMode == "" {
		cfg.ActionMode = "allow"
	}
	if !cfg.ApplyWorkday && !cfg.ApplyHoliday && !cfg.ApplyCustomRange {
		switch cfg.DateScope {
		case "holiday":
			cfg.ApplyHoliday = true
		case "workday":
			cfg.ApplyWorkday = true
		case "custom_range":
			cfg.ApplyCustomRange = true
		case "all":
			cfg.ApplyWorkday = true
			cfg.ApplyHoliday = true
		default:
			if cfg.BlockWorkdays {
				cfg.ApplyHoliday = true
			} else {
				cfg.ApplyWorkday = true
				cfg.ApplyHoliday = true
			}
			if cfg.HolidayAllDay {
				cfg.AllDay = true
			}
		}
	}
	if cfg.StartTime == "" && cfg.HolidayStart != "" {
		cfg.StartTime = cfg.HolidayStart
	}
	if cfg.EndTime == "" && cfg.HolidayEnd != "" {
		cfg.EndTime = cfg.HolidayEnd
	}
	// 旧版数据未设置 cycle_enabled，但配置了 watch_limit_min > 0 时默认视为开启计时循环
	if !cfg.CycleEnabled && cfg.WatchLimitMin > 0 && cfg.ActionMode == "allow" && (cfg.DateScope != "" || cfg.BlockWorkdays || cfg.HolidayStart != "") {
		cfg.CycleEnabled = true
	}
	return cfg
}

// isDateMatched 判断某一天是否命中已勾选的适用日期（工作日 / 节假日 / 自定义日期区间）。
func isDateMatched(day time.Time, cfg domain.WatchRestConfig, isHoliday bool) bool {
	cfg = normalizeWatchRestConfig(cfg)
	if !isHoliday && cfg.ApplyWorkday {
		return true
	}
	if isHoliday && cfg.ApplyHoliday {
		return true
	}
	if cfg.ApplyCustomRange {
		d := day.Format("2006-01-02")
		afterStart := cfg.DateStart == "" || d >= cfg.DateStart
		beforeEnd := cfg.DateEnd == "" || d <= cfg.DateEnd
		if afterStart && beforeEnd {
			return true
		}
	}
	return false
}

// isMatchedRuleWindow 判断当前时刻是否命中规则配置的「日期 + 时段」。
func isMatchedRuleWindow(now time.Time, cfg domain.WatchRestConfig, isHoliday bool) bool {
	cfg = normalizeWatchRestConfig(cfg)
	if cfg.AllDay {
		return isDateMatched(now, cfg, isHoliday)
	}
	start := strings.TrimSpace(cfg.StartTime)
	end := strings.TrimSpace(cfg.EndTime)
	if start == "" || end == "" {
		return isDateMatched(now, cfg, isHoliday)
	}
	hhmm := now.Format("15:04")
	if start <= end {
		return isDateMatched(now, cfg, isHoliday) && hhmm >= start && hhmm <= end
	}
	// 跨午夜时段（如 22:00 ~ 07:00）
	if hhmm >= start {
		return isDateMatched(now, cfg, isHoliday)
	}
	if hhmm <= end {
		return isDateMatched(now.AddDate(0, 0, -1), cfg, isHoliday)
	}
	return false
}

// IsInAllowedWindow 判断当前时刻设备是否处于「允许上网」状态：
// - allow 模式（默认断网）：命中配置的日期+时段时允许上网；
// - block 模式（默认有网）：命中配置的日期+时段时禁止上网，其余时间允许上网。
func IsInAllowedWindow(now time.Time, cfg domain.WatchRestConfig, isHoliday bool) bool {
	cfg = normalizeWatchRestConfig(cfg)
	matched := isMatchedRuleWindow(now, cfg, isHoliday)
	if cfg.ActionMode == "block" {
		return !matched
	}
	return matched
}

// EvaluateWatchRestStep 执行单次状态机推进，返回当前是否应对设备实施断网（shouldBlock）。
func EvaluateWatchRestStep(
	state *domain.WatchRestState,
	cfg domain.WatchRestConfig,
	now time.Time,
	isHoliday bool,
	isActive bool,
	trafficBps int64,
) (shouldBlock bool) {
	deltaSec := 0
	if state.LastTickAt != nil {
		d := int(now.Sub(*state.LastTickAt).Seconds())
		if d > 0 {
			if d > 120 {
				d = 120
			}
			deltaSec = d
		}
	}
	nowCopy := now
	state.LastTickAt = &nowCopy
	state.LastActive = isActive
	state.LastTrafficBps = trafficBps

	// 1. 检查是否处于允许使用的日期与时间窗口
	if !IsInAllowedWindow(now, cfg, isHoliday) {
		state.State = "blocked_window"
		state.AccumulatedWatchSec = 0
		state.AccumulatedIdleSec = 0
		state.RestUntil = nil
		return true
	}

	// 2. 若正处于强制休息期，检查是否已休满
	if state.State == "resting" {
		if state.RestUntil != nil && now.Before(*state.RestUntil) {
			return true
		}
		// 强制休息结束，恢复可用并清零计时
		state.State = "idle"
		state.AccumulatedWatchSec = 0
		state.AccumulatedIdleSec = 0
		state.RestUntil = nil
		return false
	}

	// 3. 若刚从非允许窗口进入允许窗口，重置状态并放行
	if state.State == "blocked_window" {
		state.State = "idle"
		state.AccumulatedWatchSec = 0
		state.AccumulatedIdleSec = 0
		state.RestUntil = nil
	}

	// 若未开启计时循环（或单次时长 <= 0），仅做日期/时段放行
	cfg = normalizeWatchRestConfig(cfg)
	if !cfg.CycleEnabled || cfg.WatchLimitMin <= 0 {
		if isActive {
			state.State = "watching"
		} else {
			state.State = "idle"
		}
		state.AccumulatedWatchSec = 0
		state.AccumulatedIdleSec = 0
		return false
	}

	watchLimitSec := cfg.WatchLimitMin * 60
	restDurationSec := cfg.RestDurationMin * 60
	if restDurationSec <= 0 {
		restDurationSec = 15 * 60
	}

	// 4. 允许窗口内：根据设备当前是否活跃观看更新累计时长
	if isActive {
		// 正在观看：清零暂停计时，继续累加观看时长（支持关机 < 休息时长后接着累加）
		state.AccumulatedIdleSec = 0
		state.AccumulatedWatchSec += deltaSec
		if state.AccumulatedWatchSec >= watchLimitSec {
			restUntil := now.Add(time.Duration(restDurationSec) * time.Second)
			state.State = "resting"
			state.RestUntil = &restUntil
			state.AccumulatedWatchSec = 0
			state.AccumulatedIdleSec = 0
			return true
		}
		state.State = "watching"
		return false
	}

	// 5. 设备未在观看（关机或待机）
	if state.AccumulatedWatchSec > 0 {
		state.AccumulatedIdleSec += deltaSec
		if state.AccumulatedIdleSec >= restDurationSec {
			// 关闭/空闲达到或超过休息时长：观看时间清零，下次打开从头计算
			state.AccumulatedWatchSec = 0
			state.AccumulatedIdleSec = 0
			state.State = "idle"
		} else {
			// 尚未达到休息时长：保持 paused，保留已观看时长
			state.State = "paused"
		}
	} else {
		state.State = "idle"
		state.AccumulatedIdleSec = 0
	}
	return false
}

// WatchRestEngine 后台定时评估引擎，每 15 秒轮询并驱动爱快 4.0 MAC 规则启停。
type WatchRestEngine struct {
	db       *gorm.DB
	interval time.Duration
	mu       sync.Mutex
	lastEnf  map[uint]bool // policyID -> 上次下发到爱快的 enabled 状态，避免重复 PATCH
}

func NewWatchRestEngine(db *gorm.DB, interval time.Duration) *WatchRestEngine {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &WatchRestEngine{
		db:       db,
		interval: interval,
		lastEnf:  make(map[uint]bool),
	}
}

func (e *WatchRestEngine) Start(ctx context.Context) {
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	e.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.Tick(ctx)
		}
	}
}

func (e *WatchRestEngine) ClearCache(policyID uint) {
	e.mu.Lock()
	delete(e.lastEnf, policyID)
	e.mu.Unlock()
}

// OnHolidaysChanged 在节假日清单同步或手动变更后调用：清空下发缓存并立即重评估全部运行中的规则。
func (e *WatchRestEngine) OnHolidaysChanged(ctx context.Context) {
	e.mu.Lock()
	e.lastEnf = make(map[uint]bool)
	e.mu.Unlock()
	e.Tick(ctx)
}

func (e *WatchRestEngine) Tick(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()

	var policies []domain.ControlPolicy
	if err := e.db.Where("policy_type = ? AND enabled = ?", "watch_rest", true).Find(&policies).Error; err != nil {
		log.Printf("[watch-rest] query policies failed: %v", err)
		return
	}
	if len(policies) == 0 {
		return
	}

	// 加载节假日覆盖表
	var holidayRows []domain.HolidayOverride
	e.db.Find(&holidayRows)
	overrides := make(map[string]string, len(holidayRows))
	for _, h := range holidayRows {
		overrides[h.Date] = h.DayType
	}

	// 按路由器分组批量拉取在线终端，减少对路由器的请求次数
	byRouter := make(map[uint][]domain.ControlPolicy)
	for _, p := range policies {
		byRouter[p.RouterID] = append(byRouter[p.RouterID], p)
	}

	now := time.Now()
	isHoliday := IsHoliday(now, overrides)

	for routerID, rPolicies := range byRouter {
		var router domain.Router
		if err := e.db.First(&router, routerID).Error; err != nil || router.BaseURL == "" || router.Token == "" {
			continue
		}

		client := ikuai.NewClient(router.BaseURL, router.Token)
		clients, listErr := client.ListClients(ctx, 300)
		onlineMap := make(map[string]ikuai.DiscoveredClient, len(clients))
		if listErr == nil {
			for _, cl := range clients {
				onlineMap[strings.ToUpper(cl.MAC)] = cl
			}
		}

		for i := range rPolicies {
			p := &rPolicies[i]
			e.evaluateSingle(ctx, client, p, onlineMap, listErr, now, isHoliday, overrides)
		}
	}
}

func (e *WatchRestEngine) evaluateSingle(
	ctx context.Context,
	client *ikuai.Client,
	p *domain.ControlPolicy,
	onlineMap map[string]ikuai.DiscoveredClient,
	listErr error,
	now time.Time,
	isHoliday bool,
	overrides map[string]string,
) {
	var device domain.Device
	if err := e.db.First(&device, p.DeviceID).Error; err != nil {
		return
	}
	// 设备总开关停用时，不执行任何控制或计时
	if !device.Enabled {
		return
	}

	var cfg domain.WatchRestConfig
	if err := json.Unmarshal([]byte(p.ExtraConfig), &cfg); err != nil {
		return
	}

	var state domain.WatchRestState
	isNewState := false
	if err := e.db.Where("policy_id = ?", p.ID).First(&state).Error; err != nil {
		isNewState = true
		state = domain.WatchRestState{
			PolicyID: p.ID,
			DeviceID: device.ID,
			State:    "idle",
		}
	}
	prevState := state.State

	isActive := false
	var trafficBps int64
	if listErr == nil {
		if cl, ok := onlineMap[strings.ToUpper(device.MAC)]; ok && cl.IsOnline {
			trafficBps = cl.Upload + cl.Download
			thresholdBytes := int64(cfg.ActiveThresholdKBps) * 1024
			if thresholdBytes <= 0 || trafficBps >= thresholdBytes {
				isActive = true
			}
		}
	}

	shouldBlock := EvaluateWatchRestStep(&state, cfg, now, isHoliday, isActive, trafficBps)

	if state.ID == 0 {
		_ = e.db.Create(&state).Error
	} else {
		_ = e.db.Save(&state).Error
	}

	// 同步到爱快 4.0 MAC 控制规则（全天规则，通过 enabled=yes/no 精准控制通断）
	e.enforceOnRouter(ctx, client, &device, p, shouldBlock)

	// 发生关键状态切换（或首次进入阻断）时，记录规则执行动态及下次触发时间
	if prevState != state.State || (isNewState && state.State == "blocked_window") {
		e.recordExecutionEvent(&device, p, cfg, prevState, &state, now, overrides)
	}
}

func (e *WatchRestEngine) recordExecutionEvent(
	device *domain.Device,
	p *domain.ControlPolicy,
	cfg domain.WatchRestConfig,
	prevState string,
	state *domain.WatchRestState,
	now time.Time,
	overrides map[string]string,
) {
	var (
		action   string
		detail   string
		nextAt   *time.Time
		nextDesc string
	)

	switch state.State {
	case "resting":
		action = "rule.rest_start"
		detail = fmt.Sprintf("「%s」累计观看满 %d 分钟，已自动断网进入 %d 分钟强制休息", device.Alias, cfg.WatchLimitMin, cfg.RestDurationMin)
		nextAt = state.RestUntil
		if nextAt != nil {
			nextDesc = fmt.Sprintf("预计 %s 结束强制休息并自动恢复上网", nextAt.Format("15:04:05"))
		}
	case "blocked_window":
		action = "rule.block_window"
		detail = fmt.Sprintf("「%s」当前处于工作日或非允许时间段，已自动断网", device.Alias)
		nextAt = nextAllowedWindowStart(now, cfg, overrides)
		if nextAt != nil {
			nextDesc = fmt.Sprintf("预计 %s 进入允许时段并恢复放行", nextAt.Format("2006-01-02 15:04"))
		}
	case "idle":
		if prevState == "resting" {
			action = "rule.rest_end"
			detail = fmt.Sprintf("「%s」强制休息已满 %d 分钟，已自动恢复上网", device.Alias, cfg.RestDurationMin)
			nextAt, nextDesc = nextWindowEndHint(now, cfg)
		} else if prevState == "blocked_window" {
			action = "rule.allow_window"
			detail = fmt.Sprintf("「%s」进入允许使用时段，已自动恢复放行", device.Alias)
			nextAt, nextDesc = nextWindowEndHint(now, cfg)
		} else if prevState == "paused" {
			action = "rule.watch_reset"
			detail = fmt.Sprintf("「%s」关闭/待机已满 %d 分钟，累计观看时长已清零重置", device.Alias, cfg.RestDurationMin)
			nextDesc = "下次打开观看将从 0 分钟重新计时"
		} else {
			return
		}
	default:
		return
	}

	rid := device.RouterID
	did := device.ID
	_ = e.db.Create(&domain.AuditLog{
		Category:        "execution",
		Username:        "system",
		RouterID:        &rid,
		DeviceID:        &did,
		DeviceName:      device.Alias,
		Action:          action,
		TargetType:      "policy",
		TargetID:        fmt.Sprintf("%d", p.ID),
		Detail:          detail,
		NextTriggerAt:   nextAt,
		NextTriggerDesc: nextDesc,
		Status:          p.SyncStatus,
	}).Error
}

func nextAllowedWindowStart(now time.Time, cfg domain.WatchRestConfig, overrides map[string]string) *time.Time {
	cfg = normalizeWatchRestConfig(cfg)
	if cfg.ActionMode == "block" {
		// 禁止上网模式：当前处于禁止时段，下次恢复上网时间为本禁止时段的结束时间
		if !cfg.AllDay && strings.TrimSpace(cfg.EndTime) != "" {
			var eh, em int
			if _, err := fmt.Sscanf(strings.TrimSpace(cfg.EndTime), "%d:%d", &eh, &em); err == nil {
				cand := time.Date(now.Year(), now.Month(), now.Day(), eh, em, 0, 0, now.Location())
				if !cand.After(now) {
					cand = cand.AddDate(0, 0, 1)
				}
				return &cand
			}
		}
		// 全天禁止时，寻找下一个不被禁止的日期的 00:00
		for offset := 1; offset <= 30; offset++ {
			day := now.AddDate(0, 0, offset)
			if !isDateMatched(day, cfg, IsHoliday(day, overrides)) {
				cand := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
				return &cand
			}
		}
		return nil
	}

	// 允许上网模式：寻找下一个适用日期的 StartTime
	startHHMM := "00:00"
	if !cfg.AllDay && strings.TrimSpace(cfg.StartTime) != "" {
		startHHMM = strings.TrimSpace(cfg.StartTime)
	}
	var sh, sm int
	_, _ = fmt.Sscanf(startHHMM, "%d:%d", &sh, &sm)

	for offset := 0; offset <= 30; offset++ {
		day := now.AddDate(0, 0, offset)
		if !isDateMatched(day, cfg, IsHoliday(day, overrides)) {
			continue
		}
		candidate := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
		if candidate.After(now) {
			return &candidate
		}
	}
	return nil
}

func nextWindowEndHint(now time.Time, cfg domain.WatchRestConfig) (*time.Time, string) {
	cfg = normalizeWatchRestConfig(cfg)
	cycleHint := ""
	if cfg.CycleEnabled && cfg.WatchLimitMin > 0 {
		cycleHint = fmt.Sprintf("累计使用满 %d 分钟触发 %d 分钟强制休息", cfg.WatchLimitMin, cfg.RestDurationMin)
	}

	if cfg.ActionMode == "block" {
		if !cfg.AllDay && strings.TrimSpace(cfg.StartTime) != "" {
			var sh, sm int
			if _, err := fmt.Sscanf(strings.TrimSpace(cfg.StartTime), "%d:%d", &sh, &sm); err == nil {
				startT := time.Date(now.Year(), now.Month(), now.Day(), sh, sm, 0, 0, now.Location())
				if startT.After(now) {
					desc := fmt.Sprintf("预计今日 %s 进入禁止上网时段", startT.Format("15:04"))
					if cycleHint != "" {
						desc = cycleHint + "；" + desc
					}
					return &startT, desc
				}
			}
		}
		return nil, cycleHint
	}

	if !cfg.AllDay && strings.TrimSpace(cfg.EndTime) != "" {
		var eh, em int
		if _, err := fmt.Sscanf(strings.TrimSpace(cfg.EndTime), "%d:%d", &eh, &em); err == nil {
			endT := time.Date(now.Year(), now.Month(), now.Day(), eh, em, 0, 0, now.Location())
			if endT.After(now) {
				desc := fmt.Sprintf("预计今日 %s 结束允许时段并断网", endT.Format("15:04"))
				if cycleHint != "" {
					desc = cycleHint + "；" + desc
				}
				return &endT, desc
			}
		}
	}
	return nil, cycleHint
}

func (e *WatchRestEngine) enforceOnRouter(
	ctx context.Context,
	client *ikuai.Client,
	device *domain.Device,
	p *domain.ControlPolicy,
	shouldBlock bool,
) {
	prev, known := e.lastEnf[p.ID]
	if known && prev == shouldBlock && p.IkuaiRuleID != "" && p.SyncStatus == "synced" {
		return
	}

	if p.IkuaiRuleID == "" {
		// 兼容旧版超长 tagname，统一缩短为 ig_<mac后6位>_<id> 以满足爱快 4.0 tagname 长度限制
		if len(p.IkuaiTagName) > 15 || p.IkuaiTagName == "" {
			macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
			if len(macCompact) > 6 {
				macCompact = macCompact[len(macCompact)-6:]
			}
			p.IkuaiTagName = fmt.Sprintf("ig_%s_%d", macCompact, p.ID)
		}
		comment := fmt.Sprintf("ig_managed_p%d", p.ID)
		allDay := []ikuai.TimeItem{{
			Type:      "weekly",
			Weekdays:  "1234567",
			StartTime: "00:00",
			EndTime:   "23:59",
			Comment:   "ig_watch_rest",
		}}
		rowID, err := client.CreateMacRule(ctx, p.IkuaiTagName, device.MAC, comment, shouldBlock, allDay)
		if err != nil {
			p.SyncStatus = "failed"
			p.SyncError = err.Error()
			_ = e.db.Save(p).Error
			return
		}
		p.IkuaiRuleID = rowID
		p.SyncStatus = "synced"
		p.SyncError = ""
		_ = e.db.Save(p).Error
		e.lastEnf[p.ID] = shouldBlock
		return
	}

	if err := client.ToggleMacRule(ctx, p.IkuaiRuleID, shouldBlock); err != nil {
		p.SyncStatus = "failed"
		p.SyncError = err.Error()
		_ = e.db.Save(p).Error
		return
	}

	p.SyncStatus = "synced"
	p.SyncError = ""
	_ = e.db.Save(p).Error
	e.lastEnf[p.ID] = shouldBlock
}
