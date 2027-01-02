package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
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

// isMatchedRuleWindowWithOverrides 判断当前时刻是否命中规则配置的「日期 + 时段」。
// 跨午夜时段（如 22:00 ~ 07:00）在次日凌晨段（hhmm <= end）会按「前一天」的节假日属性判定。
func isMatchedRuleWindowWithOverrides(now time.Time, cfg domain.WatchRestConfig, overrides map[string]string) bool {
	cfg = normalizeWatchRestConfig(cfg)
	todayHoliday := IsHoliday(now, overrides)
	if cfg.AllDay {
		return isDateMatched(now, cfg, todayHoliday)
	}
	start := strings.TrimSpace(cfg.StartTime)
	end := strings.TrimSpace(cfg.EndTime)
	if start == "" || end == "" {
		return isDateMatched(now, cfg, todayHoliday)
	}
	hhmm := now.Format("15:04")
	if start <= end {
		return isDateMatched(now, cfg, todayHoliday) && hhmm >= start && hhmm <= end
	}
	// 跨午夜时段（如 22:00 ~ 07:00）
	if hhmm >= start {
		return isDateMatched(now, cfg, todayHoliday)
	}
	if hhmm <= end {
		yesterday := now.AddDate(0, 0, -1)
		return isDateMatched(yesterday, cfg, IsHoliday(yesterday, overrides))
	}
	return false
}

// isMatchedRuleWindow 兼容旧签名（不传 overrides 时以入参 isHoliday 判定）。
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
	if hhmm >= start {
		return isDateMatched(now, cfg, isHoliday)
	}
	if hhmm <= end {
		return isDateMatched(now.AddDate(0, 0, -1), cfg, isHoliday)
	}
	return false
}

// IsInAllowedWindowWithOverrides 使用完整节假日表判断单条规则在当前时刻是否允许上网。
func IsInAllowedWindowWithOverrides(now time.Time, cfg domain.WatchRestConfig, overrides map[string]string) bool {
	cfg = normalizeWatchRestConfig(cfg)
	matched := isMatchedRuleWindowWithOverrides(now, cfg, overrides)
	if cfg.ActionMode == "block" {
		return !matched
	}
	return matched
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

// EvaluateDeviceWindowAllowance 聚合同一台设备上全部启用规则的日期+时段窗口：
// 1. 任意一条「禁止上网(block)」规则命中当前日期+时段 -> 禁止上网 (false)
// 2. 若存在「允许上网(allow)」规则，只要命中任意一条即允许上网 (true)；全部未命中则禁止上网 (false)
// 3. 若不存在 allow 规则且未命中任何 block 规则 -> 允许上网 (true)
func EvaluateDeviceWindowAllowance(now time.Time, cfgs []domain.WatchRestConfig, overrides map[string]string) bool {
	hasAllow := false
	anyAllowMatched := false
	for _, raw := range cfgs {
		cfg := normalizeWatchRestConfig(raw)
		matched := isMatchedRuleWindowWithOverrides(now, cfg, overrides)
		if cfg.ActionMode == "block" {
			if matched {
				return false
			}
		} else {
			hasAllow = true
			if matched {
				anyAllowMatched = true
			}
		}
	}
	if hasAllow {
		return anyAllowMatched
	}
	return true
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
	return EvaluateWatchRestStepWithWindow(state, cfg, now, IsInAllowedWindow(now, cfg, isHoliday), isActive, trafficBps)
}

// EvaluateWatchRestStepWithWindow 基于已计算好的窗口放行结果执行单次状态机推进。
func EvaluateWatchRestStepWithWindow(
	state *domain.WatchRestState,
	cfg domain.WatchRestConfig,
	now time.Time,
	windowAllowed bool,
	isActive bool,
	trafficBps int64,
) (shouldBlock bool) {
	rawDeltaSec := 0
	watchDeltaSec := 0
	if state.LastTickAt != nil {
		d := int(now.Sub(*state.LastTickAt).Seconds())
		if d > 0 {
			rawDeltaSec = d
			if d > 120 {
				watchDeltaSec = 120
			} else {
				watchDeltaSec = d
			}
		}
	}
	nowCopy := now
	state.LastTickAt = &nowCopy
	state.LastActive = isActive
	state.LastTrafficBps = trafficBps

	// 1. 检查是否处于允许使用的日期与时间窗口
	if !windowAllowed {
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

	// 4. 允许窗口内：根据过去 1 分钟滑动峰值是否达标（isActive）更新累计使用时长
	// （1 分钟滑动窗口已覆盖视频流媒体缓存间隙，此处不再叠加第二层 60s 防抖，避免峰值已低于阈值却仍显示“正在使用”）
	if isActive {
		state.AccumulatedIdleSec = 0
		state.AccumulatedWatchSec += watchDeltaSec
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

	// 5. 过去 1 分钟峰值已低于设定阈值（或设备离线）：使用真实经过时长 rawDeltaSec 累计离线清零时长
	if state.AccumulatedWatchSec > 0 {
		state.AccumulatedIdleSec += rawDeltaSec
		if state.AccumulatedIdleSec >= restDurationSec {
			// 关闭/空闲达到或超过休息时长：使用时间清零，下次活跃从头计算
			state.AccumulatedWatchSec = 0
			state.AccumulatedIdleSec = 0
			state.State = "idle"
		} else {
			// 未满休息时长：立即切入 paused，保留已使用时长
			state.State = "paused"
		}
	} else {
		state.State = "idle"
		state.AccumulatedIdleSec = 0
	}
	return false
}

const reconcileInterval = 3 * time.Minute

type cachedRouterClient struct {
	baseURL string
	token   string
	client  *ikuai.Client
}

type trafficSample struct {
	at         time.Time
	totalBytes int64
	hasTotal   bool
	instantBps int64
}

// WatchRestEngine 后台定时评估引擎，每 15 秒轮询在线状态并驱动爱快 4.0 MAC 规则启停。
// 内部按路由器复用 HTTP Keep-Alive 连接池，每 3 分钟做一次爱快真实规则列表存在性对账。
// 设备活跃判定基于过去 1 分钟（60 秒）滑动窗口内的真实平均速率（优先用爱快累计流量差值 Δbytes/Δt，不支持时自动降级为 1 分钟采样均值）。
type WatchRestEngine struct {
	db              *gorm.DB
	secretKey       string
	interval        time.Duration
	mu              sync.Mutex
	lastEnf         map[uint]bool                // policyID -> 上次下发到爱快的 enabled 状态，避免重复 PATCH
	clients         map[uint]*cachedRouterClient // routerID -> 复用的 Keep-Alive HTTP 客户端
	lastReconcileAt map[uint]time.Time           // routerID -> 上次全量拉取 mac-rules 对账的时间
	trafficHistory  map[uint][]trafficSample     // deviceID -> 最近 1 分钟流量采样滑动窗口
	notifyMu        sync.Mutex
	sentNotify      map[string]time.Time         // 语音提前提醒去重键 -> 触发时间
}

func NewWatchRestEngine(db *gorm.DB, secretKey string, interval time.Duration) *WatchRestEngine {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &WatchRestEngine{
		db:              db,
		secretKey:       secretKey,
		interval:        interval,
		lastEnf:         make(map[uint]bool),
		clients:         make(map[uint]*cachedRouterClient),
		lastReconcileAt: make(map[uint]time.Time),
		trafficHistory:  make(map[uint][]trafficSample),
		sentNotify:      make(map[string]time.Time),
	}
}

// recordTrafficAvg1m 记录设备当前流量采样并返回过去 1 分钟（60 秒）滑动窗口内的真实平均速率（B/s）：
// 1. 若爱快返回了累计流量（hasTotal=true），用「当前累计字节 - 窗口最早累计字节 / 实际经过秒数」计算真实均速，一字节不漏且天然过滤待机单秒尖峰；
// 2. 若路由器重置计数导致累计值变小，自动重置窗口基线；
// 3. 若当前固件未返回累计流量，平滑降级为过去 1 分钟内瞬时采样速率的算术平均值。
func (e *WatchRestEngine) recordTrafficAvg1m(deviceID uint, now time.Time, hasTotal bool, totalBytes int64, instantBps int64) int64 {
	cutoff := now.Add(-65 * time.Second)
	old := e.trafficHistory[deviceID]
	kept := make([]trafficSample, 0, len(old)+1)
	for _, s := range old {
		if !s.at.Before(cutoff) {
			kept = append(kept, s)
		}
	}

	// 若累计字节数回绕/清零（如路由器重启或零点清零），重置历史基线避免算出负数
	if hasTotal && len(kept) > 0 && kept[len(kept)-1].hasTotal && totalBytes < kept[len(kept)-1].totalBytes {
		kept = kept[:0]
	}

	kept = append(kept, trafficSample{
		at:         now,
		totalBytes: totalBytes,
		hasTotal:   hasTotal,
		instantBps: instantBps,
	})
	e.trafficHistory[deviceID] = kept

	// 优先使用累计流量差值计算真实均速
	if hasTotal {
		for _, base := range kept {
			if !base.hasTotal {
				continue
			}
			elapsed := now.Sub(base.at).Seconds()
			if elapsed >= 1 {
				delta := totalBytes - base.totalBytes
				if delta < 0 {
					delta = 0
				}
				return int64(float64(delta) / elapsed)
			}
		}
		// 仅有首条基线采样时（刚启动前 15 秒），暂用当前瞬时速率兜底
		return instantBps
	}

	// 降级模式：使用过去 1 分钟内所有瞬时采样的平均值
	var sum int64
	for _, s := range kept {
		sum += s.instantBps
	}
	if len(kept) == 0 {
		return instantBps
	}
	return sum / int64(len(kept))
}

func (e *WatchRestEngine) getOrCreateClient(routerID uint, baseURL, rawToken string) *ikuai.Client {
	if cached, ok := e.clients[routerID]; ok && cached.baseURL == baseURL && cached.token == rawToken {
		return cached.client
	}
	cl := ikuai.NewClient(baseURL, rawToken)
	e.clients[routerID] = &cachedRouterClient{
		baseURL: baseURL,
		token:   rawToken,
		client:  cl,
	}
	return cl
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
	e.lastReconcileAt = make(map[uint]time.Time)
	e.mu.Unlock()
}

// OnHolidaysChanged 在节假日清单同步或手动变更后调用：清空下发缓存并立即重评估全部运行中的规则。
func (e *WatchRestEngine) OnHolidaysChanged(ctx context.Context) {
	e.mu.Lock()
	e.lastEnf = make(map[uint]bool)
	e.lastReconcileAt = make(map[uint]time.Time)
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

	for routerID, rPolicies := range byRouter {
		var router domain.Router
		if err := e.db.First(&router, routerID).Error; err != nil || router.BaseURL == "" || router.Token == "" {
			continue
		}

		rawToken, decErr := crypto.Decrypt(e.secretKey, router.Token)
		if decErr != nil {
			log.Printf("[watch-rest] decrypt router %d token failed: %v", router.ID, decErr)
			continue
		}

		// 1. 复用按路由器缓存的 Keep-Alive HTTP 客户端，避免每 15 秒重复 TLS 握手
		client := e.getOrCreateClient(router.ID, router.BaseURL, rawToken)

		// 2. 轮询仅拉取在线终端（clients-online）与累计流量汇总（clients-traffic-summary），顺带自动维护路由器在线/离线状态
		clients, listErr := client.ListOnlineClients(ctx, 300)
		onlineMap := make(map[string]ikuai.DiscoveredClient, len(clients))
		if listErr == nil {
			if router.Status != "online" {
				_ = e.db.Model(&router).Update("status", "online").Error
			}
			for _, cl := range clients {
				onlineMap[strings.ToUpper(cl.MAC)] = cl
			}
		} else if router.Status != "offline" {
			_ = e.db.Model(&router).Update("status", "offline").Error
		}

		// 拉取累计总流量（可选增强：失败或不支持时自动降级为 clients-online 1 分钟采样均值）
		var trafficSummary map[string]int64
		if listErr == nil {
			if ts, tsErr := client.ListClientsTrafficSummary(ctx, 300); tsErr == nil && len(ts) > 0 {
				trafficSummary = ts
			}
		}

		// 3. 爱快真实 MAC 规则列表对账降频至每 3 分钟一次（首次启动或存在未同步规则时立即对账）
		needReconcile := time.Since(e.lastReconcileAt[router.ID]) >= reconcileInterval
		if !needReconcile {
			for i := range rPolicies {
				if rPolicies[i].IkuaiRuleID == "" || rPolicies[i].SyncStatus != "synced" {
					needReconcile = true
					break
				}
			}
		}

		var (
			remoteByID  map[string]ikuai.RuleRef
			remoteByTag map[string]ikuai.RuleRef
			rulesErr    error
		)
		if needReconcile {
			remoteRules, err := client.ListMacRules(ctx, 500)
			rulesErr = err
			if err == nil {
				e.lastReconcileAt[router.ID] = now
				remoteByID = make(map[string]ikuai.RuleRef, len(remoteRules))
				remoteByTag = make(map[string]ikuai.RuleRef, len(remoteRules))
				for _, rr := range remoteRules {
					remoteByID[rr.ID] = rr
					if rr.TagName != "" {
						remoteByTag[rr.TagName] = rr
					}
				}
			}
		}

		// 按设备聚合规则，确保同一台设备上的多条规则（如工作日允许 + 节假日允许）协同生效而不互相打架
		byDevice := make(map[uint][]*domain.ControlPolicy)
		for i := range rPolicies {
			p := &rPolicies[i]
			byDevice[p.DeviceID] = append(byDevice[p.DeviceID], p)
		}

		for deviceID, dPolicies := range byDevice {
			e.evaluateDevice(ctx, client, deviceID, dPolicies, onlineMap, trafficSummary, listErr, needReconcile, remoteByID, remoteByTag, rulesErr, now, overrides)
		}
	}
}

type evaluatedPolicyItem struct {
	policy       *domain.ControlPolicy
	cfg          domain.WatchRestConfig
	state        domain.WatchRestState
	prevState    string
	prevWatchSec int
	isNewState   bool
}

func (e *WatchRestEngine) evaluateDevice(
	ctx context.Context,
	client *ikuai.Client,
	deviceID uint,
	dPolicies []*domain.ControlPolicy,
	onlineMap map[string]ikuai.DiscoveredClient,
	trafficSummary map[string]int64,
	listErr error,
	reconciled bool,
	remoteByID map[string]ikuai.RuleRef,
	remoteByTag map[string]ikuai.RuleRef,
	rulesErr error,
	now time.Time,
	overrides map[string]string,
) {
	var device domain.Device
	if err := e.db.First(&device, deviceID).Error; err != nil {
		return
	}
	// 设备总开关停用或处于手动最高优先级模式（允许/禁止）时，不执行该设备的任何规则或计时
	if !device.Enabled || device.ManualMode == "allow" || device.ManualMode == "block" {
		return
	}

	items := make([]*evaluatedPolicyItem, 0, len(dPolicies))
	cfgs := make([]domain.WatchRestConfig, 0, len(dPolicies))
	for _, p := range dPolicies {
		var cfg domain.WatchRestConfig
		if err := json.Unmarshal([]byte(p.ExtraConfig), &cfg); err != nil {
			continue
		}
		cfg = normalizeWatchRestConfig(cfg)
		items = append(items, &evaluatedPolicyItem{policy: p, cfg: cfg})
		cfgs = append(cfgs, cfg)
	}
	if len(items) == 0 {
		return
	}

	// 1. 设备级日期+时段窗口聚合：任意 block 命中即断网；否则若存在 allow 规则，命中任意一条即放行
	deviceWindowAllowed := EvaluateDeviceWindowAllowance(now, cfgs, overrides)

	// 2. 采集设备当前瞬时流量与累计总字节，计算过去 1 分钟（60 秒）滑动窗口真实平均速率
	deviceOnline := false
	var currentTrafficBps int64
	macUpper := strings.ToUpper(device.MAC)
	if listErr == nil {
		if cl, ok := onlineMap[macUpper]; ok && cl.IsOnline {
			deviceOnline = true
			currentTrafficBps = cl.Upload + cl.Download
		}
	}
	avg1mBps := currentTrafficBps
	if listErr == nil {
		totalBytes, hasTotal := int64(0), false
		if trafficSummary != nil {
			if tb, ok := trafficSummary[macUpper]; ok && tb > 0 {
				totalBytes = tb
				hasTotal = true
			}
		}
		avg1mBps = e.recordTrafficAvg1m(device.ID, now, hasTotal, totalBytes, currentTrafficBps)
	}

	// 3. 逐条推进计时状态机（过去 1 分钟平均速率达到设定阈值即认为正在使用）
	anyResting := false
	for _, item := range items {
		var state domain.WatchRestState
		if err := e.db.Where("policy_id = ?", item.policy.ID).First(&state).Error; err != nil {
			item.isNewState = true
			state = domain.WatchRestState{
				PolicyID: item.policy.ID,
				DeviceID: device.ID,
				State:    "idle",
			}
		}
		item.prevState = state.State
		item.prevWatchSec = state.AccumulatedWatchSec

		isActive := false
		if listErr == nil {
			thresholdBytes := int64(item.cfg.ActiveThresholdKBps) * 1024
			if thresholdBytes <= 0 {
				isActive = deviceOnline
			} else if avg1mBps >= thresholdBytes {
				isActive = true
			}
		}

		// 若设备整体放行，但当前是 allow 规则且本规则自身并未命中今天窗口（由同设备另一条 allow 规则放行），
		// 则本规则不累加计时，保持 idle 即可。
		effectiveCfg := item.cfg
		if deviceWindowAllowed && effectiveCfg.ActionMode == "allow" && !isMatchedRuleWindowWithOverrides(now, effectiveCfg, overrides) {
			effectiveCfg.CycleEnabled = false
		}

		prevWatch := state.AccumulatedWatchSec
		prevIdle := state.AccumulatedIdleSec
		prevTraffic := state.LastTrafficBps
		prevActive := state.LastActive
		prevTickAt := state.LastTickAt

		EvaluateWatchRestStepWithWindow(&state, effectiveCfg, now, deviceWindowAllowed, isActive, avg1mBps)
		if state.State == "resting" {
			anyResting = true
		}

		// 稳态写库节流：若状态、累计时长、活跃标志与 1 分钟峰值均未变化（如夜间 blocked_window 或长时间 idle），
		// 改为每 5 分钟落盘一次心跳，减少软路由/NAS 磁盘写放大；任何状态或数值变化立即写库。
		stateChanged := state.ID == 0 ||
			item.prevState != state.State ||
			prevWatch != state.AccumulatedWatchSec ||
			prevIdle != state.AccumulatedIdleSec ||
			prevTraffic != state.LastTrafficBps ||
			prevActive != state.LastActive
		heartbeatDue := prevTickAt == nil || now.Sub(*prevTickAt) >= 5*time.Minute

		if state.ID == 0 {
			_ = e.db.Create(&state).Error
		} else if stateChanged || heartbeatDue {
			_ = e.db.Save(&state).Error
		}
		item.state = state
	}

	// 3. 设备级最终通断决议：只要不在允许窗口，或任意一条规则进入强制休息，则统一断网；否则统一放行
	finalDeviceBlock := !deviceWindowAllowed || anyResting

	for _, item := range items {
		e.enforceOnRouter(ctx, client, &device, item.policy, finalDeviceBlock, reconciled, remoteByID, remoteByTag, rulesErr)
		if item.prevState != item.state.State || (item.isNewState && item.state.State == "blocked_window") {
			e.recordExecutionEvent(&device, item.policy, item.cfg, item.prevState, item.prevWatchSec, &item.state, now, overrides)
		}
		e.evaluatePolicyNotifications(&device, item.policy, item.cfg, item.prevState, item.isNewState, &item.state, now, overrides)
	}
}

func (e *WatchRestEngine) recordExecutionEvent(
	device *domain.Device,
	p *domain.ControlPolicy,
	cfg domain.WatchRestConfig,
	prevState string,
	prevWatchSec int,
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
		detail = fmt.Sprintf("「%s」累计使用满 %d 分钟，已自动断网进入 %d 分钟强制休息", device.Alias, cfg.WatchLimitMin, cfg.RestDurationMin)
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
			// 待机后台偶发脉冲（累计使用不足 1 分钟）不产生无意义的“清零重置”动态刷屏
			if prevWatchSec < 60 {
				return
			}
			action = "rule.watch_reset"
			detail = fmt.Sprintf("「%s」此前已累计使用 %d 分钟，关闭/待机已满 %d 分钟，已自动清零重置", device.Alias, prevWatchSec/60, cfg.RestDurationMin)
			nextDesc = "下次活跃使用将从 0 分钟重新计时"
		} else {
			return
		}
	default:
		return
	}

	logStatus := p.SyncStatus
	if action == "rule.watch_reset" {
		// 关机超时清零为纯本地计时重置，不涉及爱快规则下发
		logStatus = "success"
	} else if logStatus == "failed" && p.SyncError != "" {
		detail = fmt.Sprintf("%s（爱快同步异常：%s）", detail, p.SyncError)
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
		Status:          logStatus,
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
	reconciled bool,
	remoteByID map[string]ikuai.RuleRef,
	remoteByTag map[string]ikuai.RuleRef,
	rulesErr error,
) {
	// 非全量对账轮次：若本策略上次已成功下发且期望通断状态未变化，直接跳过零请求
	if !reconciled {
		prev, known := e.lastEnf[p.ID]
		if known && prev == shouldBlock && p.IkuaiRuleID != "" && p.SyncStatus == "synced" {
			return
		}
		if p.IkuaiRuleID != "" {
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
			return
		}
		// 若无 IkuaiRuleID，触发下一轮立即对账
		e.lastReconcileAt[device.RouterID] = time.Time{}
		return
	}

	if rulesErr != nil {
		if p.SyncStatus != "failed" {
			p.SyncStatus = "failed"
			p.SyncError = "无法连接爱快校验规则: " + rulesErr.Error()
			_ = e.db.Save(p).Error
		}
		return
	}

	// 兼容旧版超长 tagname，统一缩短为 ig_<mac后6位>_<id> 以满足爱快 4.0 tagname 长度限制
	if len(p.IkuaiTagName) > 15 || p.IkuaiTagName == "" {
		macCompact := strings.ToLower(strings.ReplaceAll(device.MAC, ":", ""))
		if len(macCompact) > 6 {
			macCompact = macCompact[len(macCompact)-6:]
		}
		p.IkuaiTagName = fmt.Sprintf("ig_%s_%d", macCompact, p.ID)
	}

	// 基于爱快真实规则列表进行存在性与状态对账：
	// 1. 先按 IkuaiRuleID 查找，找不到再按 IkuaiTagName 查找重新绑定
	var existing *ikuai.RuleRef
	if p.IkuaiRuleID != "" {
		if rr, ok := remoteByID[p.IkuaiRuleID]; ok {
			existing = &rr
		}
	}
	if existing == nil && p.IkuaiTagName != "" {
		if rr, ok := remoteByTag[p.IkuaiTagName]; ok {
			existing = &rr
			p.IkuaiRuleID = rr.ID
		}
	}

	// 2. 若爱快路由器上实际不存在该规则（新建或被外部删除），立即创建并回写新 rowid
	if existing == nil {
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
			p.IkuaiRuleID = ""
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

	// 3. 爱快侧确实存在该规则：
	// 严格遵循“状态变化触发”原则：仅当系统期望通断状态相对上次本系统下发状态发生变化（或服务启动首次同步）时才发 PATCH；
	// 同一状态持续期间尊重用户在爱快后台的手动开关干预，绝不在 3 分钟对账时强行覆盖回去。
	prev, known := e.lastEnf[p.ID]
	if known && prev == shouldBlock {
		if p.IkuaiRuleID != existing.ID || p.SyncStatus != "synced" || p.SyncError != "" {
			p.IkuaiRuleID = existing.ID
			p.SyncStatus = "synced"
			p.SyncError = ""
			_ = e.db.Save(p).Error
		}
		return
	}

	// 4. 首次同步或规则状态发生真实切换：若爱快侧已与目标一致则仅更新缓存，否则下发 PATCH
	if existing.Enabled == shouldBlock {
		p.IkuaiRuleID = existing.ID
		p.SyncStatus = "synced"
		p.SyncError = ""
		_ = e.db.Save(p).Error
		e.lastEnf[p.ID] = shouldBlock
		return
	}

	if err := client.ToggleMacRule(ctx, existing.ID, shouldBlock); err != nil {
		p.SyncStatus = "failed"
		p.SyncError = err.Error()
		_ = e.db.Save(p).Error
		return
	}

	p.IkuaiRuleID = existing.ID
	p.SyncStatus = "synced"
	p.SyncError = ""
	_ = e.db.Save(p).Error
	e.lastEnf[p.ID] = shouldBlock
}

// ComputePolicyLiveStatus 计算单条规则当前的实时执行状态与「还有多久即将执行什么操作」。
func ComputePolicyLiveStatus(
	deviceEnabled bool,
	deviceManualMode string,
	p *domain.ControlPolicy,
	now time.Time,
	overrides map[string]string,
) *domain.PolicyLiveStatus {
	if !deviceEnabled {
		return &domain.PolicyLiveStatus{
			CurrentState:    "paused_device",
			CurrentLabel:    "设备已停用（当前不受控，正常上网）",
			NextActionLabel: "启用设备总开关后将立即按此规则生效",
		}
	}
	if deviceManualMode == "allow" {
		return &domain.PolicyLiveStatus{
			CurrentState:    "manual_allow",
			CurrentLabel:    "已手动「允许上网」（最高优先级 · 规则暂不执行）",
			NextActionLabel: "点击取消「允许上网」或恢复按规则运行后重新生效",
		}
	}
	if deviceManualMode == "block" {
		return &domain.PolicyLiveStatus{
			CurrentState:    "manual_block",
			CurrentLabel:    "已手动「禁止上网」（最高优先级 · 规则暂不执行）",
			NextActionLabel: "点击取消「禁止上网」或恢复按规则运行后重新生效",
		}
	}
	if !p.Enabled {
		return &domain.PolicyLiveStatus{
			CurrentState:    "paused_policy",
			CurrentLabel:    "规则已暂停（当前不生效）",
			NextActionLabel: "点击启用规则后将立即参与控制",
		}
	}

	var cfg domain.WatchRestConfig
	if err := json.Unmarshal([]byte(p.ExtraConfig), &cfg); err != nil {
		return &domain.PolicyLiveStatus{
			CurrentState:    "allowed_idle",
			CurrentLabel:    "规则运行中",
			NextActionLabel: "等待调度器同步状态",
		}
	}
	cfg = normalizeWatchRestConfig(cfg)

	state := p.WatchRestState
	stateName := ""
	if state != nil {
		stateName = state.State
	}

	// 实时核验当前时刻是否处于本规则的允许窗口，避免跨时段边界（如刚过 07:00/21:00）或刚修改规则后的 15 秒内显示过期状态
	inWindowNow := IsInAllowedWindowWithOverrides(now, cfg, overrides)
	if !inWindowNow {
		stateName = "blocked_window"
	} else if stateName == "" || stateName == "blocked_window" {
		stateName = "idle"
	} else if stateName == "resting" && state != nil && state.RestUntil != nil && !now.Before(*state.RestUntil) {
		stateName = "idle"
	}

	trafficHint := ""
	if state != nil && cfg.CycleEnabled && cfg.WatchLimitMin > 0 {
		trafficHint = " · 1分钟均速 " + formatTrafficRate(state.LastTrafficBps)
	}

	switch stateName {
	case "resting":
		status := &domain.PolicyLiveStatus{
			CurrentState: "resting",
			CurrentLabel: "当前已断网 · 强制休息中",
		}
		nextBlock := nextBlockWindowStart(now, cfg, overrides)
		if state != nil && state.RestUntil != nil && state.RestUntil.After(now) {
			if nextBlock != nil && !state.RestUntil.Before(*nextBlock) {
				// 强制休息还没结束就已经进入非允许时段，不会在 RestUntil 恢复上网
				if nextAllow := nextAllowedWindowStart(*nextBlock, cfg, overrides); nextAllow != nil {
					status.NextTriggerAt = nextAllow
					status.NextActionLabel = fmt.Sprintf(
						"休息结束时已超出允许时段，预计 %s后（%s）恢复放行上网",
						formatDurationCN(nextAllow.Sub(now)),
						formatTriggerTimeCN(now, *nextAllow),
					)
				} else {
					status.NextActionLabel = "休息结束时已超出允许时段，将继续保持断网"
				}
			} else {
				status.NextTriggerAt = state.RestUntil
				status.NextActionLabel = fmt.Sprintf(
					"%s后（%s）结束强制休息并自动恢复上网",
					formatDurationCN(state.RestUntil.Sub(now)),
					state.RestUntil.Format("15:04:05"),
				)
			}
		} else {
			status.NextActionLabel = "即将结束强制休息并自动恢复上网"
		}
		return status

	case "blocked_window":
		label := "当前已断网（非允许上网时段）"
		if cfg.ActionMode == "block" {
			label = "当前已断网（处于禁止上网时段）"
		}
		status := &domain.PolicyLiveStatus{
			CurrentState: "blocked",
			CurrentLabel: label,
		}
		if nextAt := nextAllowedWindowStart(now, cfg, overrides); nextAt != nil {
			status.NextTriggerAt = nextAt
			status.NextActionLabel = fmt.Sprintf(
				"%s后（%s）自动恢复放行上网",
				formatDurationCN(nextAt.Sub(now)),
				formatTriggerTimeCN(now, *nextAt),
			)
		} else {
			status.NextActionLabel = "未来 30 天内无计划放行时段"
		}
		return status

	case "watching":
		status := &domain.PolicyLiveStatus{
			CurrentState: "allowed_watching",
		}
		nextBlock := nextBlockWindowStart(now, cfg, overrides)
		if cfg.CycleEnabled && cfg.WatchLimitMin > 0 && state != nil {
			usedMin := state.AccumulatedWatchSec / 60
			status.CurrentLabel = fmt.Sprintf("当前允许上网 · 正在使用（已用 %d/%d 分钟%s）", usedMin, cfg.WatchLimitMin, trafficHint)
			remSec := cfg.WatchLimitMin*60 - state.AccumulatedWatchSec
			if remSec < 0 {
				remSec = 0
			}
			restAt := now.Add(time.Duration(remSec) * time.Second)
			if nextBlock != nil && nextBlock.Before(restAt) {
				status.NextTriggerAt = nextBlock
				status.NextActionLabel = fmt.Sprintf(
					"%s后（%s）结束允许时段并自动断网",
					formatDurationCN(nextBlock.Sub(now)),
					formatTriggerTimeCN(now, *nextBlock),
				)
			} else {
				status.NextTriggerAt = &restAt
				status.NextActionLabel = fmt.Sprintf(
					"若持续使用，约 %s后（%s）将自动断网休息 %d 分钟",
					formatDurationCN(time.Duration(remSec)*time.Second),
					restAt.Format("15:04"),
					cfg.RestDurationMin,
				)
			}
		} else {
			status.CurrentLabel = "当前允许上网（设备在线活跃）"
			if nextBlock != nil {
				status.NextTriggerAt = nextBlock
				status.NextActionLabel = fmt.Sprintf(
					"%s后（%s）自动断网",
					formatDurationCN(nextBlock.Sub(now)),
					formatTriggerTimeCN(now, *nextBlock),
				)
			} else {
				status.NextActionLabel = "未来 30 天内持续允许上网"
			}
		}
		return status

	case "paused":
		usedMin := 0
		idleMin := 0
		remResetSec := cfg.RestDurationMin * 60
		if state != nil {
			usedMin = state.AccumulatedWatchSec / 60
			idleMin = state.AccumulatedIdleSec / 60
			remResetSec = cfg.RestDurationMin*60 - state.AccumulatedIdleSec
			if remResetSec < 0 {
				remResetSec = 0
			}
		}
		resetAt := now.Add(time.Duration(remResetSec) * time.Second)
		nextBlock := nextBlockWindowStart(now, cfg, overrides)
		status := &domain.PolicyLiveStatus{
			CurrentState: "allowed_paused",
			CurrentLabel: fmt.Sprintf("当前允许上网 · 暂停待机（已用 %d/%d 分 · 离线 %d/%d 分%s）", usedMin, cfg.WatchLimitMin, idleMin, cfg.RestDurationMin, trafficHint),
		}
		if nextBlock != nil && nextBlock.Before(resetAt) {
			status.NextTriggerAt = nextBlock
			status.NextActionLabel = fmt.Sprintf(
				"%s后（%s）结束允许时段并自动断网",
				formatDurationCN(nextBlock.Sub(now)),
				formatTriggerTimeCN(now, *nextBlock),
			)
		} else {
			status.NextTriggerAt = &resetAt
			status.NextActionLabel = fmt.Sprintf(
				"继续离线约 %s后（%s）清零已用时长；期间打开将继续累加",
				formatDurationCN(time.Duration(remResetSec)*time.Second),
				resetAt.Format("15:04"),
			)
		}
		return status

	default: // idle
		status := &domain.PolicyLiveStatus{
			CurrentState: "allowed_idle",
			CurrentLabel: "当前允许上网 · 空闲待机" + trafficHint,
		}
		nextBlock := nextBlockWindowStart(now, cfg, overrides)
		if nextBlock != nil {
			status.NextTriggerAt = nextBlock
			status.NextActionLabel = fmt.Sprintf(
				"%s后（%s）自动断网",
				formatDurationCN(nextBlock.Sub(now)),
				formatTriggerTimeCN(now, *nextBlock),
			)
		} else if cfg.CycleEnabled && cfg.WatchLimitMin > 0 {
			status.NextActionLabel = fmt.Sprintf("设备活跃后开始计时，累计满 %d 分钟自动断网休息 %d 分钟", cfg.WatchLimitMin, cfg.RestDurationMin)
		} else {
			status.NextActionLabel = "未来 30 天内持续允许上网"
		}
		return status
	}
}

func formatTrafficRate(bps int64) string {
	if bps < 1024 {
		return fmt.Sprintf("%d B/s", bps)
	}
	kb := float64(bps) / 1024.0
	if kb < 1024 {
		return fmt.Sprintf("%.1f KB/s", kb)
	}
	return fmt.Sprintf("%.2f MB/s", kb/1024.0)
}

// nextBlockWindowStart 计算当前处于允许上网状态时，下一次进入断网（非允许时段）的时刻。
func nextBlockWindowStart(now time.Time, cfg domain.WatchRestConfig, overrides map[string]string) *time.Time {
	cfg = normalizeWatchRestConfig(cfg)
	if cfg.ActionMode == "block" {
		// 禁止模式：寻找下一个适用日期的 StartTime（全天则为 00:00）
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
			cand := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
			if cand.After(now) {
				return &cand
			}
		}
		return nil
	}

	// 允许模式：若非全天，本允许窗口的结束时间即为下次断网时间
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
	// 全天允许：寻找下一个未命中适用日期的 00:00
	for offset := 1; offset <= 30; offset++ {
		day := now.AddDate(0, 0, offset)
		if !isDateMatched(day, cfg, IsHoliday(day, overrides)) {
			cand := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
			return &cand
		}
	}
	return nil
}

func formatDurationCN(d time.Duration) string {
	if d < time.Minute {
		sec := int(d.Seconds())
		if sec <= 1 {
			return "即将"
		}
		return fmt.Sprintf("%d 秒", sec)
	}
	totalMin := int(d.Minutes())
	days := totalMin / (24 * 60)
	hours := (totalMin % (24 * 60)) / 60
	mins := totalMin % 60
	if days > 0 {
		if hours > 0 {
			return fmt.Sprintf("%d 天 %d 小时", days, hours)
		}
		return fmt.Sprintf("%d 天", days)
	}
	if hours > 0 {
		if mins > 0 {
			return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
		}
		return fmt.Sprintf("%d 小时", hours)
	}
	return fmt.Sprintf("%d 分钟", mins)
}

func formatTriggerTimeCN(now, target time.Time) string {
	nowDate := now.Format("2006-01-02")
	targetDate := target.Format("2006-01-02")
	tomorrowDate := now.AddDate(0, 0, 1).Format("2006-01-02")
	switch targetDate {
	case nowDate:
		return "今日 " + target.Format("15:04")
	case tomorrowDate:
		return "明天 " + target.Format("15:04")
	default:
		return target.Format("01-02 15:04")
	}
}
