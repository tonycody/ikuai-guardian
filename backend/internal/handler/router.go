package handler

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"gorm.io/gorm"
)

type RouterHandler struct {
	db *gorm.DB
}

func NewRouterHandler(db *gorm.DB) *RouterHandler {
	return &RouterHandler{db: db}
}

func (h *RouterHandler) List(c *gin.Context) {
	var routers []domain.Router
	if err := h.db.Order("is_default desc, id asc").Find(&routers).Error; err != nil {
		Err(c, http.StatusInternalServerError, "查询路由器列表失败")
		return
	}
	for i := range routers {
		routers[i].HasToken = routers[i].Token != ""
	}
	OK(c, routers)
}

type createRouterRequest struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url" binding:"required"`
	Token     string `json:"token" binding:"required"`
	IsDefault bool   `json:"is_default"`
}

func normalizeBaseURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", false
	}
	return strings.TrimRight(s, "/"), true
}

func (h *RouterHandler) Create(c *gin.Context) {
	var req createRouterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请填写爱快路由器主机地址和 API 令牌")
		return
	}

	baseURL, ok := normalizeBaseURL(req.BaseURL)
	if !ok {
		Err(c, http.StatusBadRequest, "主机地址格式不正确，例如 https://192.168.1.1")
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		Err(c, http.StatusBadRequest, "API 令牌不能为空")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = baseURL
	}

	var count int64
	h.db.Model(&domain.Router{}).Count(&count)
	isDefault := req.IsDefault || count == 0

	router := domain.Router{
		Name:      name,
		BaseURL:   baseURL,
		Token:     token,
		IsDefault: isDefault,
		Status:    "unknown",
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if isDefault {
			if err := tx.Model(&domain.Router{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&router).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "添加路由器失败: "+err.Error())
		return
	}

	router.HasToken = true
	OK(c, router)
}

type updateRouterRequest struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	Token     string `json:"token"`
	IsDefault *bool  `json:"is_default"`
}

func (h *RouterHandler) Update(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器配置不存在")
		return
	}

	var req updateRouterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "参数格式错误")
		return
	}

	if name := strings.TrimSpace(req.Name); name != "" {
		router.Name = name
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		baseURL, ok := normalizeBaseURL(req.BaseURL)
		if !ok {
			Err(c, http.StatusBadRequest, "主机地址格式不正确")
			return
		}
		router.BaseURL = baseURL
	}
	if token := strings.TrimSpace(req.Token); token != "" {
		router.Token = token
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault != nil && *req.IsDefault {
			if err := tx.Model(&domain.Router{}).Where("id != ?", router.ID).Update("is_default", false).Error; err != nil {
				return err
			}
			router.IsDefault = true
		}
		return tx.Save(&router).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "保存配置失败")
		return
	}
	router.HasToken = router.Token != ""
	OK(c, router)
}

func (h *RouterHandler) Delete(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器配置不存在")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&router).Error; err != nil {
			return err
		}
		// 若删除的是默认路由，自动将剩余的第一个路由设为默认
		if router.IsDefault {
			var next domain.Router
			if err := tx.Order("id asc").First(&next).Error; err == nil {
				return tx.Model(&next).Update("is_default", true).Error
			}
		}
		return nil
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "删除路由器失败: "+err.Error())
		return
	}

	OK(c, gin.H{"deleted_id": router.ID})
}

func (h *RouterHandler) SetDefault(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器配置不存在")
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&domain.Router{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&router).Update("is_default", true).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "设置默认路由失败")
		return
	}

	router.IsDefault = true
	router.HasToken = router.Token != ""
	OK(c, router)
}

func (h *RouterHandler) TestConnection(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器配置不存在")
		return
	}
	if router.BaseURL == "" || router.Token == "" {
		Err(c, http.StatusBadRequest, "请先配置爱快路由器主机地址和 API 令牌")
		return
	}

	client := ikuai.NewClient(router.BaseURL, router.Token)
	sysRaw, err := client.Ping(c.Request.Context())
	if err != nil {
		h.db.Model(&router).Update("status", "offline")
		Err(c, http.StatusBadGateway, "连接爱快 4.0 失败: "+err.Error())
		return
	}

	macModeRaw, _ := client.GetMacMode(c.Request.Context())
	h.db.Model(&router).Update("status", "online")

	OK(c, gin.H{
		"status":   "online",
		"system":   sysRaw,
		"mac_mode": macModeRaw,
	})
}
