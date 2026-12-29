package handler

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/ikuai"
	"github.com/tonycody/ikuai-guardian/backend/internal/scheduler"
	"gorm.io/gorm"
)

type RouterHandler struct {
	db     *gorm.DB
	cfg    *config.Config
	engine *scheduler.WatchRestEngine
}

func NewRouterHandler(db *gorm.DB, cfg *config.Config, engine *scheduler.WatchRestEngine) *RouterHandler {
	return &RouterHandler{db: db, cfg: cfg, engine: engine}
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

	encToken, err := crypto.Encrypt(h.cfg.SecretKey, token)
	if err != nil {
		Err(c, http.StatusInternalServerError, "令牌加密失败")
		return
	}

	router := domain.Router{
		Name:      name,
		BaseURL:   baseURL,
		Token:     encToken,
		IsDefault: isDefault,
		Status:    "unknown",
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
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
	rid := router.ID
	recordOperation(h.db, c, &rid, nil, "", "router.create", "router", strconv.FormatUint(uint64(router.ID), 10),
		fmt.Sprintf("添加爱快路由器「%s」(%s)", router.Name, router.BaseURL))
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
		encToken, err := crypto.Encrypt(h.cfg.SecretKey, token)
		if err != nil {
			Err(c, http.StatusInternalServerError, "令牌加密失败")
			return
		}
		router.Token = encToken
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
	rid := router.ID
	recordOperation(h.db, c, &rid, nil, "", "router.update", "router", strconv.FormatUint(uint64(router.ID), 10),
		fmt.Sprintf("修改爱快路由器「%s」(%s)", router.Name, router.BaseURL))
	OK(c, router)
}

func (h *RouterHandler) Delete(c *gin.Context) {
	var router domain.Router
	if err := h.db.First(&router, c.Param("id")).Error; err != nil {
		Err(c, http.StatusNotFound, "路由器配置不存在")
		return
	}

	force := c.Query("force") == "true"

	var policies []domain.ControlPolicy
	h.db.Where("router_id = ?", router.ID).Find(&policies)

	var devices []domain.Device
	h.db.Where("router_id = ?", router.ID).Find(&devices)

	cleanedRemote := 0
	var cleanupErrs []string

	// 逆向清理：只要该路由器存在配置过的托管规则（或已配置连接信息），先清理爱快路由器上的全部 ig_ 托管规则
	if router.BaseURL != "" && router.Token != "" && (len(policies) > 0 || len(devices) > 0) {
		rawToken, decErr := crypto.Decrypt(h.cfg.SecretKey, router.Token)
		if decErr != nil {
			cleanupErrs = append(cleanupErrs, "解密路由令牌失败: "+decErr.Error())
		} else {
			client := ikuai.NewClient(router.BaseURL, rawToken)
			for _, p := range policies {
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

			// 按 ig_ 前缀全量扫尾，确保路由器上不残留任何本项目创建的孤儿规则
			swept, sweepErr := client.CleanupManagedRules(c.Request.Context(), func(tag string) bool {
				return true
			})
			cleanedRemote += swept
			if sweepErr != nil {
				cleanupErrs = append(cleanupErrs, sweepErr.Error())
			}
		}
	}

	if len(cleanupErrs) > 0 && !force {
		Err(c, http.StatusBadGateway, fmt.Sprintf("清理爱快路由器托管规则失败，为防止路由器残留脏规则已中止删除：%s。请恢复路由连通性后重试，或使用强制删除。", strings.Join(cleanupErrs, "; ")))
		return
	}

	for _, p := range policies {
		if h.engine != nil {
			h.engine.ClearCache(p.ID)
		}
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if len(devices) > 0 {
			deviceIDs := make([]uint, 0, len(devices))
			for _, d := range devices {
				deviceIDs = append(deviceIDs, d.ID)
			}
			if err := tx.Where("device_id IN ?", deviceIDs).Delete(&domain.WatchRestState{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("router_id = ?", router.ID).Delete(&domain.ControlPolicy{}).Error; err != nil {
			return err
		}
		if err := tx.Where("router_id = ?", router.ID).Delete(&domain.Device{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&router).Error; err != nil {
			return err
		}
		if router.IsDefault {
			var next domain.Router
			if err := tx.Order("id asc").First(&next).Error; err == nil {
				if err := tx.Model(&next).Update("is_default", true).Error; err != nil {
					return err
				}
			}
		}
		uid, uname := currentActor(c)
		rid := router.ID
		return tx.Create(&domain.AuditLog{
			Category:   "operation",
			UserID:     uid,
			Username:   uname,
			RouterID:   &rid,
			Action:     "router.delete",
			TargetType: "router",
			TargetID:   strconv.FormatUint(uint64(router.ID), 10),
			Detail:     fmt.Sprintf("删除路由器 %s(%s)，级联清理设备 %d 台、策略 %d 条、爱快远端规则 %d 条 (force=%v)", router.Name, router.BaseURL, len(devices), len(policies), cleanedRemote, force),
			ClientIP:   c.ClientIP(),
			Status:     "success",
		}).Error
	})
	if err != nil {
		Err(c, http.StatusInternalServerError, "删除路由器失败: "+err.Error())
		return
	}

	OK(c, gin.H{
		"deleted_id":     router.ID,
		"cleaned_remote": cleanedRemote,
		"cleaned_device": len(devices),
		"cleaned_policy": len(policies),
	})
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
	rid := router.ID
	recordOperation(h.db, c, &rid, nil, "", "router.update", "router", strconv.FormatUint(uint64(router.ID), 10),
		fmt.Sprintf("修改爱快路由器「%s」(%s)", router.Name, router.BaseURL))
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

	rawToken, err := crypto.Decrypt(h.cfg.SecretKey, router.Token)
	if err != nil {
		Err(c, http.StatusInternalServerError, "解密路由令牌失败")
		return
	}
	client := ikuai.NewClient(router.BaseURL, rawToken)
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
