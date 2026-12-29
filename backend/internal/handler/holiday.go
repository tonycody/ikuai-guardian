package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/scheduler"
	"gorm.io/gorm"
)

type HolidayHandler struct {
	db     *gorm.DB
	syncer *scheduler.HolidaySyncer
	engine *scheduler.WatchRestEngine
}

func NewHolidayHandler(db *gorm.DB, syncer *scheduler.HolidaySyncer, engine *scheduler.WatchRestEngine) *HolidayHandler {
	return &HolidayHandler{db: db, syncer: syncer, engine: engine}
}

func (h *HolidayHandler) List(c *gin.Context) {
	var list []domain.HolidayOverride
	query := h.db.Order("date asc")
	if year := strings.TrimSpace(c.Query("year")); year != "" {
		query = query.Where("year = ?", year)
	}
	if err := query.Find(&list).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询节假日配置失败")
		return
	}
	OK(c, list)
}

type upsertHolidayRequest struct {
	Date    string `json:"date" binding:"required"`     // YYYY-MM-DD
	DayType string `json:"day_type" binding:"required"` // holiday | workday
	Note    string `json:"note"`
}

func (h *HolidayHandler) Upsert(c *gin.Context) {
	var req upsertHolidayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请填写日期和类型")
		return
	}

	dateStr := strings.TrimSpace(req.Date)
	parsed, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		Err(c, http.StatusBadRequest, "日期格式需为 YYYY-MM-DD")
		return
	}
	if req.DayType != "holiday" && req.DayType != "workday" {
		Err(c, http.StatusBadRequest, "类型仅支持 holiday（节假日）或 workday（调休工作日）")
		return
	}

	var item domain.HolidayOverride
	if err := h.db.Where("date = ?", dateStr).First(&item).Error; err == nil {
		item.Year = parsed.Year()
		item.DayType = req.DayType
		item.Source = "manual"
		item.Note = strings.TrimSpace(req.Note)
		if err := h.db.Save(&item).Error; err != nil {
			Err(c, http.StatusInternalServerError, "更新节假日配置失败")
			return
		}
	} else {
		item = domain.HolidayOverride{
			Date:    dateStr,
			Year:    parsed.Year(),
			DayType: req.DayType,
			Source:  "manual",
			Note:    strings.TrimSpace(req.Note),
		}
		if err := h.db.Create(&item).Error; err != nil {
			Err(c, http.StatusInternalServerError, "保存节假日配置失败")
			return
		}
	}

	// 手动修改节假日后立即重评估运行中的观影休息规则
	if h.engine != nil {
		h.engine.OnHolidaysChanged(c.Request.Context())
	}

	OK(c, item)
}

func (h *HolidayHandler) Delete(c *gin.Context) {
	if err := h.db.Delete(&domain.HolidayOverride{}, c.Param("id")).Error; err != nil {
		Err(c, http.StatusInternalServerError, "删除节假日配置失败")
		return
	}
	if h.engine != nil {
		h.engine.OnHolidaysChanged(c.Request.Context())
	}
	OK(c, gin.H{"deleted": true})
}

func (h *HolidayHandler) Sync(c *gin.Context) {
	if h.syncer == nil {
		Err(c, http.StatusServiceUnavailable, "节假日同步服务未启用")
		return
	}
	var req struct {
		Year int `json:"year"`
	}
	_ = c.ShouldBindJSON(&req)

	var years []int
	if req.Year >= 2020 && req.Year <= 2035 {
		years = []int{req.Year}
	}

	results, err := h.syncer.SyncYears(c.Request.Context(), years)
	if err != nil {
		Err(c, http.StatusBadGateway, "同步节假日失败: "+err.Error())
		return
	}
	OK(c, gin.H{
		"results":     results,
		"reevaluated": true,
	})
}
