package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"gorm.io/gorm"
)

type HolidayHandler struct {
	db *gorm.DB
}

func NewHolidayHandler(db *gorm.DB) *HolidayHandler {
	return &HolidayHandler{db: db}
}

func (h *HolidayHandler) List(c *gin.Context) {
	var list []domain.HolidayOverride
	if err := h.db.Order("date asc").Find(&list).Error; err != nil {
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
	if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		Err(c, http.StatusBadRequest, "日期格式需为 YYYY-MM-DD")
		return
	}
	if req.DayType != "holiday" && req.DayType != "workday" {
		Err(c, http.StatusBadRequest, "类型仅支持 holiday（节假日）或 workday（调休工作日）")
		return
	}

	var item domain.HolidayOverride
	if err := h.db.Where("date = ?", dateStr).First(&item).Error; err == nil {
		item.DayType = req.DayType
		item.Note = strings.TrimSpace(req.Note)
		if err := h.db.Save(&item).Error; err != nil {
			Err(c, http.StatusInternalServerError, "更新节假日配置失败")
			return
		}
		OK(c, item)
		return
	}

	item = domain.HolidayOverride{
		Date:    dateStr,
		DayType: req.DayType,
		Note:    strings.TrimSpace(req.Note),
	}
	if err := h.db.Create(&item).Error; err != nil {
		Err(c, http.StatusInternalServerError, "保存节假日配置失败")
		return
	}
	OK(c, item)
}

func (h *HolidayHandler) Delete(c *gin.Context) {
	if err := h.db.Delete(&domain.HolidayOverride{}, c.Param("id")).Error; err != nil {
		Err(c, http.StatusInternalServerError, "删除节假日配置失败")
		return
	}
	OK(c, gin.H{"deleted": true})
}
