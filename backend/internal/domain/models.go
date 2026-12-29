package domain

import "time"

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

type Profile struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Avatar    string    `gorm:"size:255" json:"avatar"`
	Note      string    `gorm:"size:255" json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Device 代表纳管到某台爱快路由器下的受控设备（路由 + MAC 唯一维度）。
type Device struct {
	ID          uint            `gorm:"primaryKey" json:"id"`
	RouterID    uint            `gorm:"uniqueIndex:idx_router_mac;not null" json:"router_id"`
	RouterName  string          `gorm:"-" json:"router_name,omitempty"`
	ProfileID   *uint           `gorm:"index" json:"profile_id,omitempty"`
	MAC         string          `gorm:"size:32;uniqueIndex:idx_router_mac;not null" json:"mac"`
	Alias       string          `gorm:"size:128" json:"alias"`
	Hostname    string          `gorm:"size:128" json:"hostname"`
	LastIP      string          `gorm:"size:64" json:"last_ip"`
	DeviceType  string          `gorm:"size:32;default:other" json:"device_type"` // phone | tablet | pc | tv | game | other
	IsProtected bool            `gorm:"not null;default:false" json:"is_protected"`
	IsOnline    bool            `gorm:"not null;default:false" json:"is_online"`
	LastSeenAt  *time.Time      `json:"last_seen_at,omitempty"`
	Policies    []ControlPolicy `gorm:"foreignKey:DeviceID" json:"policies,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type TimeSchedule struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	Name             string    `gorm:"size:128;not null" json:"name"`
	ScheduleType     string    `gorm:"size:16;not null;default:weekly" json:"schedule_type"` // weekly | date
	Weekdays         string    `gorm:"size:16" json:"weekdays"`                             // e.g. "12345"
	StartTime        string    `gorm:"size:32;not null" json:"start_time"`
	EndTime          string    `gorm:"size:32;not null" json:"end_time"`
	IkuaiTimeObjName string    `gorm:"size:128" json:"ikuai_time_obj_name"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ControlPolicy 代表针对某个受控设备配置的一条管控规则（断网 / QoS 限速 + 时间周期）。
type ControlPolicy struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	RouterID     uint      `gorm:"index;not null" json:"router_id"`
	DeviceID     uint      `gorm:"index;not null" json:"device_id"`
	ScheduleID   *uint     `gorm:"index" json:"schedule_id,omitempty"`
	Name         string    `gorm:"size:128;not null" json:"name"`
	PolicyType   string    `gorm:"size:32;not null" json:"policy_type"`                 // block | qos
	Interface    string    `gorm:"size:64;not null;default:all" json:"interface"`       // QoS 接口，默认 all
	UploadKbps   int       `gorm:"not null;default:0" json:"upload_kbps"`               // 上传限速 Kbps (0=不限)
	DownloadKbps int       `gorm:"not null;default:0" json:"download_kbps"`             // 下载限速 Kbps (0=不限)
	ScheduleType string    `gorm:"size:16;not null;default:always" json:"schedule_type"` // always | weekly | date
	Weekdays     string    `gorm:"size:16;not null;default:1234567" json:"weekdays"`    // 1~7 表示周一至周日
	StartTime    string    `gorm:"size:32;not null;default:00:00" json:"start_time"`
	EndTime      string    `gorm:"size:32;not null;default:23:59" json:"end_time"`
	Enabled      bool      `gorm:"not null;default:true" json:"enabled"`
	Priority     int       `gorm:"not null;default:50" json:"priority"`
	IkuaiRuleID  string    `gorm:"size:64" json:"ikuai_rule_id"`
	IkuaiTagName string    `gorm:"size:128" json:"ikuai_tagname"`
	SyncStatus   string    `gorm:"size:32;not null;default:pending" json:"sync_status"` // synced | pending | failed
	SyncError    string    `gorm:"type:text" json:"sync_error"`
	ExtraConfig  string    `gorm:"type:text" json:"extra_config"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	UserID     uint      `gorm:"index" json:"user_id"`
	Username   string    `gorm:"size:64" json:"username"`
	Action     string    `gorm:"size:64;not null" json:"action"`
	TargetType string    `gorm:"size:64" json:"target_type"`
	TargetID   string    `gorm:"size:64" json:"target_id"`
	Detail     string    `gorm:"type:text" json:"detail"`
	Status     string    `gorm:"size:32;not null;default:success" json:"status"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}
