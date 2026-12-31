package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"gorm.io/gorm"
)

// HolidaySyncResult 记录单次节假日同步统计。
type HolidaySyncResult struct {
	Year    int    `json:"year"`
	Source  string `json:"source"`
	Added   int    `json:"added"`
	Updated int    `json:"updated"`
	Skipped int    `json:"skipped"` // 用户手动覆盖的日期不会被自动覆盖
	Error   string `json:"error,omitempty"`
}

// HolidaySyncer 负责定期从中国法定节假日数据源拉取放假/调休安排并触发运行中规则重评估。
type HolidaySyncer struct {
	db      *gorm.DB
	engine  *WatchRestEngine
	http    *http.Client
	sources []string
}

func NewHolidaySyncer(db *gorm.DB, engine *WatchRestEngine) *HolidaySyncer {
	return &HolidaySyncer{
		db:     db,
		engine: engine,
		http:   &http.Client{Timeout: 15 * time.Second},
		sources: []string{
			"https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json",
			"https://fastly.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json",
			"https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/%d.json",
		},
	}
}

// Start 启动后台定期同步：启动时检查当年数据，之后每 24 小时同步一次当年及次年。
func (s *HolidaySyncer) Start(ctx context.Context) {
	go func() {
		now := time.Now()
		var count int64
		s.db.Model(&domain.HolidayOverride{}).Where("year = ? AND source = ?", now.Year(), "auto").Count(&count)
		if count == 0 {
			log.Printf("[holiday-sync] no auto holiday records for %d, running initial sync...", now.Year())
			_, _ = s.SyncYears(ctx, s.defaultYears(now))
		}
	}()

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = s.SyncYears(ctx, s.defaultYears(time.Now()))
		}
	}
}

func (s *HolidaySyncer) defaultYears(now time.Time) []int {
	years := []int{now.Year()}
	// 每年 10 月后顺带尝试拉取次年国务院放假安排
	if now.Month() >= time.October {
		years = append(years, now.Year()+1)
	}
	return years
}

// SyncYears 同步指定年份列表，并在完成后立即重评估所有运行中的观影休息规则。
func (s *HolidaySyncer) SyncYears(ctx context.Context, years []int) ([]HolidaySyncResult, error) {
	if len(years) == 0 {
		years = s.defaultYears(time.Now())
	}

	results := make([]HolidaySyncResult, 0, len(years))
	anySuccess := false
	for _, y := range years {
		res := s.syncSingleYear(ctx, y)
		if res.Error == "" {
			anySuccess = true
		}
		results = append(results, res)
	}

	// 同步完成后立即重评估运行中的观影休息规则，确保今天若变为法定节假日或调休工作日能实时生效
	if anySuccess && s.engine != nil {
		s.engine.OnHolidaysChanged(ctx)
	}

	return results, nil
}

type holidayCNPayload struct {
	Year int `json:"year"`
	Days []struct {
		Name     string `json:"name"`
		Date     string `json:"date"`
		IsOffDay bool   `json:"isOffDay"`
	} `json:"days"`
}

func (s *HolidaySyncer) syncSingleYear(ctx context.Context, year int) HolidaySyncResult {
	res := HolidaySyncResult{Year: year}

	var payload holidayCNPayload
	var lastErr error
	for _, tmpl := range s.sources {
		url := fmt.Sprintf(tmpl, year)
		body, err := s.fetchURL(ctx, url)
		if err != nil {
			lastErr = err
			continue
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			lastErr = err
			continue
		}
		if len(payload.Days) > 0 {
			res.Source = url
			lastErr = nil
			break
		}
	}

	if lastErr != nil || len(payload.Days) == 0 {
		if lastErr != nil {
			res.Error = lastErr.Error()
		} else {
			res.Error = fmt.Sprintf("未获取到 %d 年节假日数据", year)
		}
		return res
	}

	for _, d := range payload.Days {
		dateStr := strings.TrimSpace(d.Date)
		if dateStr == "" {
			continue
		}
		dayType := "workday"
		note := d.Name + "（调休上班）"
		if d.IsOffDay {
			dayType = "holiday"
			note = d.Name + "（法定节假日）"
		}

		var existing domain.HolidayOverride
		err := s.db.Where("date = ?", dateStr).First(&existing).Error
		if err == nil {
			// 用户手动覆盖的日期优先级最高，自动同步绝不覆盖
			if existing.Source == "manual" {
				res.Skipped++
				continue
			}
			existing.Year = year
			existing.DayType = dayType
			existing.Note = note
			if err := s.db.Save(&existing).Error; err == nil {
				res.Updated++
			}
			continue
		}

		item := domain.HolidayOverride{
			Date:    dateStr,
			Year:    year,
			DayType: dayType,
			Source:  "auto",
			Note:    note,
		}
		if err := s.db.Create(&item).Error; err == nil {
			res.Added++
		}
	}

	_ = s.db.Create(&domain.AuditLog{
		Category:   "operation",
		Username:   "system",
		Action:     "holiday.sync",
		TargetType: "holiday",
		TargetID:   strconv.Itoa(year),
		Detail:     fmt.Sprintf("同步 %d 年中国法定节假日完成：新增 %d，更新 %d，保留手动覆盖 %d", year, res.Added, res.Updated, res.Skipped),
		Status:     "success",
	}).Error

	return res
}

func (s *HolidaySyncer) fetchURL(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ikuai-guardian")
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}
