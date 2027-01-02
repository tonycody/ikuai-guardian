package domain

import (
	"strings"
	"time"
)

const (
	RoleSuperAdmin = "super_admin"
	RoleParent     = "parent"
	RoleViewer     = "viewer"
)

type User struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Username     string     `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash string     `gorm:"size:255;not null" json:"-"`
	Role         string     `gorm:"size:32;not null;default:parent" json:"role"`
	Enabled      bool       `gorm:"not null;default:true" json:"enabled"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Router struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:128;not null" json:"name"`
	BaseURL   string    `gorm:"size:255;not null" json:"base_url"`
	Token     string    `gorm:"size:512;not null" json:"-"`
	HasToken  bool      `gorm:"-" json:"has_token"`
	IsDefault bool      `gorm:"not null;default:true" json:"is_default"`
	Status    string    `gorm:"size:32;not null;default:unknown" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Device 代表纳管到某台爱快路由器下的受控设备（路由 + MAC 唯一维度）。
type Device struct {
	ID            uint            `gorm:"primaryKey" json:"id"`
	RouterID      uint            `gorm:"uniqueIndex:idx_router_mac;not null" json:"router_id"`
	RouterName    string          `gorm:"-" json:"router_name,omitempty"`
	RouterBaseURL string          `gorm:"-" json:"router_base_url,omitempty"`
	MAC           string          `gorm:"size:32;uniqueIndex:idx_router_mac;not null" json:"mac"`
	Alias       string          `gorm:"size:128" json:"alias"`
	Hostname    string          `gorm:"size:128" json:"hostname"`
	LastIP      string          `gorm:"size:64" json:"last_ip"`
	DeviceType        string          `gorm:"size:32;default:other" json:"device_type"`
	Enabled           bool            `gorm:"not null;default:true" json:"enabled"`
	ManualMode        string          `gorm:"size:16;not null;default:auto" json:"manual_mode"` // auto | allow | block
	ManualIkuaiRuleID string          `gorm:"size:64" json:"manual_ikuai_rule_id,omitempty"`
	IsProtected       bool            `gorm:"not null;default:false" json:"is_protected"`
	IsOnline    bool            `gorm:"not null;default:false" json:"is_online"`
	LastSeenAt  *time.Time      `json:"last_seen_at,omitempty"`
	Policies    []ControlPolicy `gorm:"foreignKey:DeviceID" json:"policies,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type TimeSchedule struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	Name             string    `gorm:"size:128;not null" json:"name"`
	ScheduleType     string    `gorm:"size:16;not null;default:weekly" json:"schedule_type"`
	Weekdays         string    `gorm:"size:16" json:"weekdays"`
	StartTime        string    `gorm:"size:32;not null" json:"start_time"`
	EndTime          string    `gorm:"size:32;not null" json:"end_time"`
	IkuaiTimeObjName string    `gorm:"size:128" json:"ikuai_time_obj_name"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// HolidayOverride 用于覆盖默认“周一~周五工作日、周六~周日节假日”的特殊日期（法定节假日/调休补班日）。
type HolidayOverride struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Date      string    `gorm:"size:16;uniqueIndex;not null" json:"date"` // YYYY-MM-DD
	Year      int       `gorm:"index;not null;default:0" json:"year"`
	DayType   string    `gorm:"size:16;not null" json:"day_type"`               // holiday | workday
	Source    string    `gorm:"size:16;not null;default:manual" json:"source"`  // auto | manual
	Note      string    `gorm:"size:128" json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WatchRestConfig 统一设备网络控制规则配置（存于 ControlPolicy.ExtraConfig JSON 中）。
type WatchRestConfig struct {
	// 控制模式: allow（允许上网模式：默认断网，仅命中日期+时段时允许）| block（禁止上网模式：默认有网，命中日期+时段时断网）
	ActionMode string `json:"action_mode,omitempty"`
	// 1. 日期范围（三项可自由单选或多选）
	ApplyWorkday     bool   `json:"apply_workday"`
	ApplyHoliday     bool   `json:"apply_holiday"`
	ApplyCustomRange bool   `json:"apply_custom_range"`
	DateStart        string `json:"date_start,omitempty"` // YYYY-MM-DD
	DateEnd          string `json:"date_end,omitempty"`   // YYYY-MM-DD
	// 2. 当天时段范围
	AllDay    bool   `json:"all_day"`
	StartTime string `json:"start_time,omitempty"` // 如 "07:00" 或跨午夜 "22:00"
	EndTime   string `json:"end_time,omitempty"`   // 如 "21:00" 或跨午夜 "07:00"
	// 3. 使用计时循环（防沉迷休息，可选开关）
	CycleEnabled        bool `json:"cycle_enabled"`
	WatchLimitMin       int  `json:"watch_limit_min"`       // 单次可用分钟数（如 40）
	RestDurationMin     int  `json:"rest_duration_min"`     // 强制休息 / 离线清零分钟数（如 15）
	ActiveThresholdKBps int  `json:"active_threshold_kbps"` // 活跃判定流量阈值（KB/s，0 表示只要在线即计时）
	// 4. Home Assistant 语音通知（可选）
	Notification *PolicyNotifyConfig `json:"notification,omitempty"`
	// 旧版兼容字段
	DateScope     string `json:"date_scope,omitempty"`
	BlockWorkdays bool   `json:"block_workdays,omitempty"`
	HolidayAllDay bool   `json:"holiday_all_day,omitempty"`
	HolidayStart  string `json:"holiday_start,omitempty"`
	HolidayEnd    string `json:"holiday_end,omitempty"`
}

// NotifySpeakerTarget 单个被选中的 Home Assistant 音箱目标。
type NotifySpeakerTarget struct {
	EntityID   string `json:"entity_id"`
	EntityName string `json:"entity_name,omitempty"`
	SpeakMode  string `json:"speak_mode,omitempty"` // auto | tts_speak | tts_service | notify | text_play | xiaomi_miot
}

// PolicyNotifyConfig 规则级 Home Assistant 音箱语音通知配置（可选，支持多音箱同时播报）。
type PolicyNotifyConfig struct {
	Enabled               bool                  `json:"enabled"`
	Speakers              []NotifySpeakerTarget `json:"speakers,omitempty"`               // 多选音箱目标列表
	EntityID              string                `json:"entity_id,omitempty"`              // 兼容单选旧字段（自动与 Speakers[0] 对齐）
	EntityName            string                `json:"entity_name,omitempty"`            // 兼容单选旧字段
	SpeakMode             string                `json:"speak_mode,omitempty"`             // 兼容单选旧字段
	TTSEntity             string                `json:"tts_entity,omitempty"`             // 可选覆盖平台默认 TTS 引擎
	AdvanceMinutes        int                   `json:"advance_minutes"`                  // 提前提醒分钟数（默认 3）
	NotifyBeforeBlock     bool                  `json:"notify_before_block"`              // 即将断网前提醒
	NotifyOnBlock         bool                  `json:"notify_on_block"`                  // 已断网/进入休息时提醒
	NotifyBeforeUnblock   bool                  `json:"notify_before_unblock"`            // 即将解除断网前提醒
	NotifyOnUnblock       bool                  `json:"notify_on_unblock"`                // 已解除断网/恢复上网时提醒
	NotifyOnManual        *bool                 `json:"notify_on_manual,omitempty"`       // 家长手动允许/禁止/恢复按规则切换时提醒（nil 兼容默认 true）
	NotifyOnRuleChange    *bool                 `json:"notify_on_rule_change,omitempty"`  // 手动重置计时或规则/设备启停变更时提醒（nil 兼容默认 true）
	TemplateBeforeBlock   string                `json:"template_before_block,omitempty"`  // 支持 {device} {minutes} {rule}
	TemplateOnBlock       string                `json:"template_on_block,omitempty"`      // 支持 {device} {minutes} {rule}
	TemplateBeforeUnblock string                `json:"template_before_unblock,omitempty"` // 支持 {device} {minutes} {rule}
	TemplateOnUnblock     string                `json:"template_on_unblock,omitempty"`    // 支持 {device} {minutes} {rule}
}

// ResolveSpeakers 规范化并返回当前生效的音箱列表（自动兼容历史单选字段并按 entity_id 去重）。
func (n *PolicyNotifyConfig) ResolveSpeakers() []NotifySpeakerTarget {
	if n == nil {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]NotifySpeakerTarget, 0, len(n.Speakers)+1)
	for _, sp := range n.Speakers {
		eid := strings.TrimSpace(sp.EntityID)
		if eid == "" {
			continue
		}
		if _, dup := seen[eid]; dup {
			continue
		}
		seen[eid] = struct{}{}
		out = append(out, NotifySpeakerTarget{
			EntityID:   eid,
			EntityName: strings.TrimSpace(sp.EntityName),
			SpeakMode:  strings.TrimSpace(sp.SpeakMode),
		})
	}
	if len(out) == 0 {
		eid := strings.TrimSpace(n.EntityID)
		if eid != "" {
			out = append(out, NotifySpeakerTarget{
				EntityID:   eid,
				EntityName: strings.TrimSpace(n.EntityName),
				SpeakMode:  strings.TrimSpace(n.SpeakMode),
			})
		}
	}
	return out
}

// HomeAssistantConfig 平台级 Home Assistant 接入配置（单例记录）。
type HomeAssistantConfig struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	Enabled          bool       `gorm:"not null;default:false" json:"enabled"`
	BaseURL          string     `gorm:"size:255" json:"base_url"`
	Token            string     `gorm:"size:1024" json:"-"`
	HasToken         bool       `gorm:"-" json:"has_token"`
	DefaultTTSEntity string     `gorm:"size:128" json:"default_tts_entity"`
	Status           string     `gorm:"size:32;not null;default:unknown" json:"status"` // unknown | online | offline
	LastCheckedAt    *time.Time `json:"last_checked_at,omitempty"`
	LastError        string     `gorm:"type:text" json:"last_error,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// WatchRestState 观影/使用-休息策略的运行时持久化状态（重启不丢失）。
type WatchRestState struct {
	ID                  uint       `gorm:"primaryKey" json:"id"`
	PolicyID            uint       `gorm:"uniqueIndex;not null" json:"policy_id"`
	DeviceID            uint       `gorm:"index;not null" json:"device_id"`
	State               string     `gorm:"size:32;not null;default:idle" json:"state"` // idle | watching | paused | resting | blocked_window
	AccumulatedWatchSec int        `gorm:"not null;default:0" json:"accumulated_watch_sec"`
	AccumulatedIdleSec  int        `gorm:"not null;default:0" json:"accumulated_idle_sec"`
	RestUntil           *time.Time `json:"rest_until,omitempty"`
	LastTickAt          *time.Time `json:"last_tick_at,omitempty"`
	LastActive          bool       `gorm:"not null;default:false" json:"last_active"`
	LastTrafficBps      int64      `gorm:"not null;default:0" json:"last_traffic_bps"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// PolicyLiveStatus 规则实时执行状态与下一次触发倒计时（后端实时计算，不入库）。
type PolicyLiveStatus struct {
	CurrentState    string     `json:"current_state"`     // blocked | resting | allowed_watching | allowed_paused | allowed_idle | paused_policy | paused_device
	CurrentLabel    string     `json:"current_label"`     // 当前所处状态清晰文案
	NextActionLabel string     `json:"next_action_label"` // 还有多久即将执行什么操作
	NextTriggerAt   *time.Time `json:"next_trigger_at,omitempty"`
}

// ControlPolicy 代表针对某个受控设备配置的一条管控规则（断网 / QoS 限速 / 观影休息循环）。
type ControlPolicy struct {
	ID             uint              `gorm:"primaryKey" json:"id"`
	RouterID       uint              `gorm:"index;not null" json:"router_id"`
	DeviceID       uint              `gorm:"index;not null" json:"device_id"`
	ScheduleID     *uint             `gorm:"index" json:"schedule_id,omitempty"`
	Name           string            `gorm:"size:128;not null" json:"name"`
	PolicyType     string            `gorm:"size:32;not null" json:"policy_type"`                 // block | qos | watch_rest
	Interface      string            `gorm:"size:64;not null;default:all" json:"interface"`
	UploadKbps     int               `gorm:"not null;default:0" json:"upload_kbps"`
	DownloadKbps   int               `gorm:"not null;default:0" json:"download_kbps"`
	ScheduleType   string            `gorm:"size:16;not null;default:always" json:"schedule_type"` // always | weekly | date
	Weekdays       string            `gorm:"size:16;not null;default:1234567" json:"weekdays"`
	StartTime      string            `gorm:"size:32;not null;default:00:00" json:"start_time"`
	EndTime        string            `gorm:"size:32;not null;default:23:59" json:"end_time"`
	Enabled        bool              `gorm:"not null;default:true" json:"enabled"`
	Priority       int               `gorm:"not null;default:50" json:"priority"`
	IkuaiRuleID    string            `gorm:"size:64" json:"ikuai_rule_id"`
	IkuaiTagName   string            `gorm:"size:128" json:"ikuai_tagname"`
	SyncStatus     string            `gorm:"size:32;not null;default:pending" json:"sync_status"` // synced | pending | failed
	SyncError      string            `gorm:"type:text" json:"sync_error"`
	ExtraConfig    string            `gorm:"type:text" json:"extra_config"`
	WatchRestState *WatchRestState   `gorm:"foreignKey:PolicyID" json:"watch_rest_state,omitempty"`
	LiveStatus     *PolicyLiveStatus `gorm:"-" json:"live_status,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

type AuditLog struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	Category        string     `gorm:"size:32;index;not null;default:operation" json:"category"` // operation | execution
	UserID          uint       `gorm:"index" json:"user_id"`
	Username        string     `gorm:"size:64" json:"username"`
	ClientIP        string     `gorm:"size:64" json:"client_ip,omitempty"`
	RouterID        *uint      `gorm:"index" json:"router_id,omitempty"`
	DeviceID        *uint      `gorm:"index" json:"device_id,omitempty"`
	DeviceName      string     `gorm:"size:128" json:"device_name,omitempty"`
	Action          string     `gorm:"size:64;index;not null" json:"action"`
	TargetType      string     `gorm:"size:64" json:"target_type"`
	TargetID        string     `gorm:"size:64" json:"target_id"`
	Detail          string     `gorm:"type:text" json:"detail"`
	NextTriggerAt   *time.Time `json:"next_trigger_at,omitempty"`
	NextTriggerDesc string     `gorm:"size:255" json:"next_trigger_desc,omitempty"`
	Status          string     `gorm:"size:32;not null;default:success" json:"status"`
	CreatedAt       time.Time  `gorm:"index" json:"created_at"`
}
