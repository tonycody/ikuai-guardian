package scheduler

import (
	"testing"
	"time"

	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
)

func advanceMinutes(state *domain.WatchRestState, cfg domain.WatchRestConfig, start time.Time, minutes int, isHoliday, isActive bool) (time.Time, bool) {
	t := start
	var blocked bool
	for i := 0; i < minutes; i++ {
		t = t.Add(time.Minute)
		blocked = EvaluateWatchRestStep(state, cfg, t, isHoliday, isActive, 500*1024)
	}
	return t, blocked
}

func TestWatchRest_WorkdayBlockedAndHolidayWindow(t *testing.T) {
	cfg := domain.WatchRestConfig{
		ActionMode:      "allow",
		ApplyHoliday:    true,
		AllDay:          false,
		StartTime:       "07:00",
		EndTime:         "21:00",
		CycleEnabled:    true,
		WatchLimitMin:   40,
		RestDurationMin: 15,
	}

	// 1. 周三（工作日）不允许使用
	wed := time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local)
	if IsHoliday(wed, nil) {
		t.Fatal("expected Wednesday to be workday")
	}
	st := &domain.WatchRestState{State: "idle"}
	if blocked := EvaluateWatchRestStep(st, cfg, wed, false, true, 0); !blocked || st.State != "blocked_window" {
		t.Fatalf("expected workday blocked_window, got blocked=%v state=%s", blocked, st.State)
	}

	// 2. 周三若被标记为法定节假日，则允许使用
	overrides := map[string]string{"2026-12-30": "holiday"}
	if !IsHoliday(wed, overrides) {
		t.Fatal("expected overridden Wednesday to be holiday")
	}

	// 3. 周六（节假日）06:50 在 07:00~21:00 窗口外 -> 阻断
	satEarly := time.Date(2026, 12, 26, 6, 50, 0, 0, time.Local)
	if blocked := EvaluateWatchRestStep(st, cfg, satEarly, true, true, 0); !blocked || st.State != "blocked_window" {
		t.Fatalf("expected early holiday blocked_window, got blocked=%v state=%s", blocked, st.State)
	}

	// 4. 周六 07:05 进入窗口 -> 放行
	satOpen := time.Date(2026, 12, 26, 7, 5, 0, 0, time.Local)
	if blocked := EvaluateWatchRestStep(st, cfg, satOpen, true, false, 0); blocked || st.State != "idle" {
		t.Fatalf("expected holiday in window allowed, got blocked=%v state=%s", blocked, st.State)
	}
}

func TestWatchRest_AccumulateWhenOffLessThanRest(t *testing.T) {
	// 场景：可看 40 分钟、休 15 分钟。
	// 看 20 分钟 -> 关电视 5 分钟(<15m) -> 再看 20 分钟 -> 累加达 40 分钟触发 15 分钟强制休息 -> 15 分钟后恢复
	cfg := domain.WatchRestConfig{
		ActionMode:      "allow",
		ApplyHoliday:    true,
		AllDay:          false,
		StartTime:       "07:00",
		EndTime:         "21:00",
		CycleEnabled:    true,
		WatchLimitMin:   40,
		RestDurationMin: 15,
	}

	t0 := time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)
	st := &domain.WatchRestState{State: "idle", LastTickAt: &t0}

	// 连续看 20 分钟
	t1, blocked := advanceMinutes(st, cfg, t0, 20, true, true)
	if blocked || st.State != "watching" || st.AccumulatedWatchSec != 20*60 {
		t.Fatalf("after 20m watch: blocked=%v state=%s watchSec=%d", blocked, st.State, st.AccumulatedWatchSec)
	}

	// 关电视 5 分钟（< 15 分钟），应保持 paused 且保留 20 分钟观看累计
	t2, blocked := advanceMinutes(st, cfg, t1, 5, true, false)
	if blocked || st.State != "paused" || st.AccumulatedWatchSec != 20*60 || st.AccumulatedIdleSec != 5*60 {
		t.Fatalf("after 5m pause: blocked=%v state=%s watchSec=%d idleSec=%d", blocked, st.State, st.AccumulatedWatchSec, st.AccumulatedIdleSec)
	}

	// 再打开看 19 分钟 -> 累计 39 分钟，仍允许观看
	t3, blocked := advanceMinutes(st, cfg, t2, 19, true, true)
	if blocked || st.State != "watching" || st.AccumulatedWatchSec != 39*60 {
		t.Fatalf("after +19m watch: blocked=%v state=%s watchSec=%d", blocked, st.State, st.AccumulatedWatchSec)
	}

	// 再看 1 分钟 -> 累计满 40 分钟，触发 15 分钟强制休息（断网）
	t4, blocked := advanceMinutes(st, cfg, t3, 1, true, true)
	if !blocked || st.State != "resting" || st.RestUntil == nil {
		t.Fatalf("at 40m limit expected resting: blocked=%v state=%s", blocked, st.State)
	}

	// 强制休息 14 分钟时仍阻断
	t5, blocked := advanceMinutes(st, cfg, t4, 14, true, true)
	if !blocked || st.State != "resting" {
		t.Fatalf("after 14m rest expected still resting: blocked=%v state=%s", blocked, st.State)
	}

	// 满 15 分钟后自动解除限制
	_, blocked = advanceMinutes(st, cfg, t5, 1, true, false)
	if blocked || st.State != "idle" {
		t.Fatalf("after 15m rest expected idle & unblocked: blocked=%v state=%s", blocked, st.State)
	}
}

func TestWatchRest_ResetWhenOffReachesRestDuration(t *testing.T) {
	// 场景：看 20 分钟 -> 关电视 >= 15 分钟 -> 再打开观看，时间应从头计算，再看 20 分钟不会触发休息
	cfg := domain.WatchRestConfig{
		ActionMode:      "allow",
		ApplyHoliday:    true,
		AllDay:          true,
		CycleEnabled:    true,
		WatchLimitMin:   40,
		RestDurationMin: 15,
	}

	t0 := time.Date(2026, 12, 26, 14, 0, 0, 0, time.Local)
	st := &domain.WatchRestState{State: "idle", LastTickAt: &t0}

	// 看 20 分钟
	t1, _ := advanceMinutes(st, cfg, t0, 20, true, true)
	if st.AccumulatedWatchSec != 20*60 {
		t.Fatalf("expected 1200s, got %d", st.AccumulatedWatchSec)
	}

	// 关电视 15 分钟 -> 应清零重置回 idle
	t2, blocked := advanceMinutes(st, cfg, t1, 15, true, false)
	if blocked || st.State != "idle" || st.AccumulatedWatchSec != 0 {
		t.Fatalf("after 15m off expected reset: blocked=%v state=%s watchSec=%d", blocked, st.State, st.AccumulatedWatchSec)
	}

	// 重新打开看 20 分钟 -> 从头计算，此时仅累计 20 分钟，不触发休息
	_, blocked = advanceMinutes(st, cfg, t2, 20, true, true)
	if blocked || st.State != "watching" || st.AccumulatedWatchSec != 20*60 {
		t.Fatalf("after restart 20m expected watching 1200s: blocked=%v state=%s watchSec=%d", blocked, st.State, st.AccumulatedWatchSec)
	}
}

func TestWatchRest_DateScopesAndCustomRange(t *testing.T) {
	// 1. 仅勾选工作日 18:00~20:00
	workdayCfg := domain.WatchRestConfig{
		ApplyWorkday: true,
		AllDay:       false,
		StartTime:    "18:00",
		EndTime:      "20:00",
	}
	wedEvening := time.Date(2026, 12, 30, 19, 0, 0, 0, time.Local)
	satEvening := time.Date(2026, 12, 26, 19, 0, 0, 0, time.Local)
	if !IsInAllowedWindow(wedEvening, workdayCfg, false) {
		t.Fatal("expected workday 19:00 allowed")
	}
	if IsInAllowedWindow(satEvening, workdayCfg, true) {
		t.Fatal("expected holiday blocked when only apply_workday=true")
	}

	// 2. 同时勾选工作日 + 节假日 07:00~21:00
	bothCfg := domain.WatchRestConfig{
		ApplyWorkday: true,
		ApplyHoliday: true,
		AllDay:       false,
		StartTime:    "07:00",
		EndTime:      "21:00",
	}
	if !IsInAllowedWindow(wedEvening, bothCfg, false) || !IsInAllowedWindow(satEvening, bothCfg, true) {
		t.Fatal("expected both workday and holiday allowed")
	}

	// 3. 勾选节假日 + 暑假自定义日期区间（2026-07-01 ~ 2026-08-31）
	comboCfg := domain.WatchRestConfig{
		ApplyHoliday:     true,
		ApplyCustomRange: true,
		DateStart:        "2026-07-01",
		DateEnd:          "2026-08-31",
		AllDay:           true,
	}
	summerWorkday := time.Date(2026, 7, 15, 10, 0, 0, 0, time.Local)
	autumnWorkday := time.Date(2026, 9, 1, 10, 0, 0, 0, time.Local)
	autumnWeekend := time.Date(2026, 9, 5, 10, 0, 0, 0, time.Local)
	if !IsInAllowedWindow(summerWorkday, comboCfg, false) {
		t.Fatal("expected summer workday allowed by custom_range")
	}
	if IsInAllowedWindow(autumnWorkday, comboCfg, false) {
		t.Fatal("expected autumn workday blocked")
	}
	if !IsInAllowedWindow(autumnWeekend, comboCfg, true) {
		t.Fatal("expected autumn weekend allowed by apply_holiday")
	}

	// 4. 禁止上网模式（block）：默认有网，工作日 22:00~次日 07:00 禁止上网
	curfewCfg := domain.WatchRestConfig{
		ActionMode:   "block",
		ApplyWorkday: true,
		AllDay:       false,
		StartTime:    "22:00",
		EndTime:      "07:00",
	}
	wedNight := time.Date(2026, 12, 30, 22, 30, 0, 0, time.Local)
	wedAfternoon := time.Date(2026, 12, 30, 15, 0, 0, 0, time.Local)
	satNight := time.Date(2026, 12, 26, 22, 30, 0, 0, time.Local)
	if IsInAllowedWindow(wedNight, curfewCfg, false) {
		t.Fatal("expected workday 22:30 blocked in block mode")
	}
	if !IsInAllowedWindow(wedAfternoon, curfewCfg, false) {
		t.Fatal("expected workday 15:00 allowed in block mode")
	}
	if !IsInAllowedWindow(satNight, curfewCfg, true) {
		t.Fatal("expected holiday 22:30 allowed when block mode only applies to workdays")
	}
}

func TestWatchRest_CrossMidnightYesterdayHoliday(t *testing.T) {
	// 场景：仅工作日 22:00 ~ 次日 07:00 禁止上网（block 模式）
	// 周五 22:00 开始禁止 -> 周六 02:00 仍属于周五跨午夜的禁止段，应禁止上网！
	// 周日 02:00 属于周六（节假日）跨午夜，不应禁止上网！
	curfewCfg := domain.WatchRestConfig{
		ActionMode:   "block",
		ApplyWorkday: true,
		AllDay:       false,
		StartTime:    "22:00",
		EndTime:      "07:00",
	}

	// 2026-12-25 是周五(工作日)，2026-12-26 是周六(节假日)，2026-12-27 是周日(节假日)
	satEarlyMorning := time.Date(2026, 12, 26, 2, 0, 0, 0, time.Local)
	sunEarlyMorning := time.Date(2026, 12, 27, 2, 0, 0, 0, time.Local)
	monEarlyMorning := time.Date(2026, 12, 28, 2, 0, 0, 0, time.Local)

	if IsInAllowedWindowWithOverrides(satEarlyMorning, curfewCfg, nil) {
		t.Fatal("expected Saturday 02:00 blocked because Friday (workday) 22:00~07:00 curfew spans midnight")
	}
	if !IsInAllowedWindowWithOverrides(sunEarlyMorning, curfewCfg, nil) {
		t.Fatal("expected Sunday 02:00 allowed because Saturday is holiday")
	}
	if !IsInAllowedWindowWithOverrides(monEarlyMorning, curfewCfg, nil) {
		t.Fatal("expected Monday 02:00 allowed because Sunday is holiday")
	}
}

func TestWatchRest_MultiRuleDeviceCoexistence(t *testing.T) {
	// 场景：同一台设备配置了两条 allow 规则 + 一条 block 宵禁规则：
	// 规则1：工作日 18:00~20:00 允许上网
	// 规则2：节假日 07:00~21:00 允许上网
	// 规则3：自定义 2026-12-26 12:00~14:00 午休禁止上网
	cfgs := []domain.WatchRestConfig{
		{ActionMode: "allow", ApplyWorkday: true, StartTime: "18:00", EndTime: "20:00"},
		{ActionMode: "allow", ApplyHoliday: true, StartTime: "07:00", EndTime: "21:00"},
		{ActionMode: "block", ApplyCustomRange: true, DateStart: "2026-12-26", DateEnd: "2026-12-26", StartTime: "12:00", EndTime: "14:00"},
	}

	wed19 := time.Date(2026, 12, 30, 19, 0, 0, 0, time.Local) // 周三 19:00 -> 命中规则1，放行
	wed15 := time.Date(2026, 12, 30, 15, 0, 0, 0, time.Local) // 周三 15:00 -> 两条 allow 均未命中，禁止
	sat10 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local) // 周六 10:00 -> 命中规则2，放行
	sat13 := time.Date(2026, 12, 26, 13, 0, 0, 0, time.Local) // 周六 13:00 -> 虽命中规则2，但被规则3午休 block 拦截，禁止

	if !EvaluateDeviceWindowAllowance(wed19, cfgs, nil) {
		t.Fatal("expected Wednesday 19:00 allowed by rule 1")
	}
	if EvaluateDeviceWindowAllowance(wed15, cfgs, nil) {
		t.Fatal("expected Wednesday 15:00 blocked")
	}
	if !EvaluateDeviceWindowAllowance(sat10, cfgs, nil) {
		t.Fatal("expected Saturday 10:00 allowed by rule 2")
	}
	if EvaluateDeviceWindowAllowance(sat13, cfgs, nil) {
		t.Fatal("expected Saturday 13:00 blocked by midday block rule 3")
	}
}

func TestWatchRest_StreamingBufferingDebounce(t *testing.T) {
	// 场景：基于爱快累计总流量差值计算 1 分钟真实平均速率：
	// - 视频 2 秒突发缓冲下载 4MB，随后 45 秒瞬时流量仅 500 B/s，1 分钟均速仍达 ~68 KB/s (>= 50 KB/s)，稳定 watching；
	// - 真正停止播放超过 1 分钟后，均速跌至 500 B/s (< 50 KB/s)，立即切入 paused。
	cfg := domain.WatchRestConfig{
		ActionMode:          "allow",
		ApplyHoliday:        true,
		AllDay:              true,
		CycleEnabled:        true,
		WatchLimitMin:       40,
		RestDurationMin:     15,
		ActiveThresholdKBps: 50,
	}
	thresholdBytes := int64(cfg.ActiveThresholdKBps) * 1024
	eng := NewWatchRestEngine(nil, "", 15*time.Second)

	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	st := &domain.WatchRestState{State: "idle", LastTickAt: &t0}

	// 基线：100 MB
	eng.recordTrafficAvg1m(1, t0, true, 100*1024*1024, 0)

	// t1 (+15s): 突发下载 4MB（累计 104MB），即使此刻瞬时已降到 500 B/s，均速 = 4MB/15s = 273 KB/s -> watching
	t1 := t0.Add(15 * time.Second)
	a1 := eng.recordTrafficAvg1m(1, t1, true, 104*1024*1024, 500)
	EvaluateWatchRestStep(st, cfg, t1, true, a1 >= thresholdBytes, a1)
	if st.State != "watching" || st.AccumulatedWatchSec != 15 {
		t.Fatalf("t1 expected watching 15s, got %s %ds (avg=%d)", st.State, st.AccumulatedWatchSec, a1)
	}

	// t2 (+60s): 接下来 45s 播放缓存几乎无下载（累计 104MB + 20KB），1 分钟均速 = 4.02MB/60s ≈ 68.6 KB/s >= 50KB/s -> 仍稳稳 watching
	t2 := t0.Add(60 * time.Second)
	a2 := eng.recordTrafficAvg1m(1, t2, true, 104*1024*1024+20*1024, 500)
	EvaluateWatchRestStep(st, cfg, t2, true, a2 >= thresholdBytes, a2)
	if st.State != "watching" || st.AccumulatedWatchSec != 60 {
		t.Fatalf("t2 expected watching 60s, got %s %ds (avg=%d)", st.State, st.AccumulatedWatchSec, a2)
	}

	// t3 (+125s): 停播超过 1 分钟，仅待机心跳 30KB，1 分钟均速 ≈ 460 B/s < 50 KB/s -> 立即转 paused
	t3 := t2.Add(65 * time.Second)
	a3 := eng.recordTrafficAvg1m(1, t3, true, 104*1024*1024+50*1024, 500)
	if a3 >= thresholdBytes {
		t.Fatalf("expected 1m avg %d < threshold %d", a3, thresholdBytes)
	}
	EvaluateWatchRestStep(st, cfg, t3, true, a3 >= thresholdBytes, a3)
	if st.State != "paused" || st.AccumulatedWatchSec != 60 {
		t.Fatalf("t3 expected immediate paused watch=60s, got %s watch=%ds", st.State, st.AccumulatedWatchSec)
	}
}

func TestWatchRest_OneMinuteAvgStandbySpikeAndFallback(t *testing.T) {
	eng := NewWatchRestEngine(nil, "", 15*time.Second)
	t0 := time.Date(2026, 12, 29, 19, 30, 0, 0, time.Local)

	// 1. 待机 1 秒钟后台拉了 80 KB 广告，摊到 60 秒均速仅 ~1.3 KB/s（远低于 50 KB/s，绝不误判）
	eng.recordTrafficAvg1m(1, t0, true, 10*1024*1024, 0)
	avgSpike := eng.recordTrafficAvg1m(1, t0.Add(60*time.Second), true, 10*1024*1024+80*1024, 0)
	if avgSpike >= 50*1024 {
		t.Fatalf("expected 80KB standby spike over 60s to be < 50KB/s, got %d B/s", avgSpike)
	}

	// 2. 路由器重启导致累计流量计数清零（回绕变小）：不出现负数，平滑降级
	avgReset := eng.recordTrafficAvg1m(1, t0.Add(75*time.Second), true, 100*1024, 2000)
	if avgReset != 2000 {
		t.Fatalf("expected fallback to instantBps=2000 on counter reset, got %d", avgReset)
	}

	// 3. 无累计流量时的降级模式：按 1 分钟瞬时采样平均值计算
	eng.recordTrafficAvg1m(2, t0, false, 0, 80*1024)
	avgFallback := eng.recordTrafficAvg1m(2, t0.Add(15*time.Second), false, 0, 0)
	if avgFallback != 40*1024 {
		t.Fatalf("expected fallback 1m avg = 40KB/s, got %d", avgFallback)
	}
}
