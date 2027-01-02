package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/homeassistant"
	"gorm.io/gorm"
)

type HomeAssistantHandler struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewHomeAssistantHandler(db *gorm.DB, cfg *config.Config) *HomeAssistantHandler {
	return &HomeAssistantHandler{db: db, cfg: cfg}
}

func (h *HomeAssistantHandler) loadConfig() domain.HomeAssistantConfig {
	var haCfg domain.HomeAssistantConfig
	if err := h.db.First(&haCfg, 1).Error; err != nil {
		return domain.HomeAssistantConfig{
			ID:     1,
			Status: "unknown",
		}
	}
	haCfg.HasToken = strings.TrimSpace(haCfg.Token) != ""
	return haCfg
}

func (h *HomeAssistantHandler) buildClient(baseURL, plainToken string) *homeassistant.Client {
	return homeassistant.NewClient(baseURL, plainToken)
}

func (h *HomeAssistantHandler) buildSavedClient() (*homeassistant.Client, domain.HomeAssistantConfig, error) {
	haCfg := h.loadConfig()
	if strings.TrimSpace(haCfg.BaseURL) == "" {
		return nil, haCfg, fmt.Errorf("尚未配置 Home Assistant 服务地址")
	}
	plainToken, err := crypto.Decrypt(h.cfg.SecretKey, haCfg.Token)
	if err != nil || strings.TrimSpace(plainToken) == "" {
		return nil, haCfg, fmt.Errorf("尚未配置有效的 Home Assistant 长期访问令牌")
	}
	return h.buildClient(haCfg.BaseURL, plainToken), haCfg, nil
}

// GetConfig 获取平台级 Home Assistant 接入配置（不返回令牌明文）。
func (h *HomeAssistantHandler) GetConfig(c *gin.Context) {
	haCfg := h.loadConfig()
	OK(c, haCfg)
}

type updateHAConfigRequest struct {
	Enabled          *bool  `json:"enabled"`
	BaseURL          string `json:"base_url"`
	Token            string `json:"token"`
	DefaultTTSEntity string `json:"default_tts_entity"`
}

// UpdateConfig 保存平台级 Home Assistant 接入配置。
func (h *HomeAssistantHandler) UpdateConfig(c *gin.Context) {
	var req updateHAConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	var haCfg domain.HomeAssistantConfig
	exists := h.db.First(&haCfg, 1).Error == nil
	if !exists {
		haCfg.ID = 1
		haCfg.Status = "unknown"
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL != "" && !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		Err(c, http.StatusBadRequest, "Home Assistant 地址必须以 http:// 或 https:// 开头")
		return
	}

	if req.Enabled != nil {
		haCfg.Enabled = *req.Enabled
	}
	haCfg.BaseURL = baseURL
	haCfg.DefaultTTSEntity = strings.TrimSpace(req.DefaultTTSEntity)

	if strings.TrimSpace(req.Token) != "" {
		enc, err := crypto.Encrypt(h.cfg.SecretKey, strings.TrimSpace(req.Token))
		if err != nil {
			Err(c, http.StatusInternalServerError, "加密 Home Assistant 令牌失败")
			return
		}
		haCfg.Token = enc
	}

	if haCfg.Enabled && (haCfg.BaseURL == "" || strings.TrimSpace(haCfg.Token) == "") {
		Err(c, http.StatusBadRequest, "启用 Home Assistant 集成前请填写服务地址和长期访问令牌")
		return
	}

	var saveErr error
	if exists {
		saveErr = h.db.Save(&haCfg).Error
	} else {
		saveErr = h.db.Create(&haCfg).Error
	}
	if saveErr != nil {
		Err(c, http.StatusInternalServerError, "保存 Home Assistant 配置失败")
		return
	}

	haCfg.HasToken = strings.TrimSpace(haCfg.Token) != ""
	statusText := "已停用"
	if haCfg.Enabled {
		statusText = "已启用"
	}
	recordOperation(h.db, c, nil, nil, "", "ha.config_update", "homeassistant", "1",
		fmt.Sprintf("更新 Home Assistant 接入配置（%s · %s）", statusText, haCfg.BaseURL))
	OK(c, haCfg)
}

type testHARequest struct {
	BaseURL string `json:"base_url"`
	Token   string `json:"token"`
}

// TestConnection 测试 Home Assistant API 连通性并顺带拉取可用音箱/TTS 摘要。
func (h *HomeAssistantHandler) TestConnection(c *gin.Context) {
	var req testHARequest
	_ = c.ShouldBindJSON(&req)

	haCfg := h.loadConfig()
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = haCfg.BaseURL
	}
	plainToken := strings.TrimSpace(req.Token)
	if plainToken == "" && strings.TrimSpace(haCfg.Token) != "" {
		dec, err := crypto.Decrypt(h.cfg.SecretKey, haCfg.Token)
		if err == nil {
			plainToken = dec
		}
	}
	if baseURL == "" || plainToken == "" {
		Err(c, http.StatusBadRequest, "请填写 Home Assistant 地址和长期访问令牌后再测试")
		return
	}

	client := h.buildClient(baseURL, plainToken)
	start := time.Now()
	info, err := client.TestConnection(c.Request.Context())
	latencyMs := time.Since(start).Milliseconds()

	now := time.Now()
	if err != nil {
		if h.db.First(&haCfg, 1).Error == nil {
			haCfg.Status = "offline"
			haCfg.LastCheckedAt = &now
			haCfg.LastError = err.Error()
			_ = h.db.Save(&haCfg).Error
		}
		Err(c, http.StatusBadGateway, err.Error())
		return
	}

	disc, _ := client.DiscoverSpeakers(c.Request.Context())
	speakerCount := 0
	var ttsEngines []homeassistant.TTSEngine
	if disc != nil {
		speakerCount = len(disc.Speakers)
		ttsEngines = disc.TTSEngines
	}

	if h.db.First(&haCfg, 1).Error == nil {
		haCfg.Status = "online"
		haCfg.LastCheckedAt = &now
		haCfg.LastError = ""
		_ = h.db.Save(&haCfg).Error
	}

	OK(c, gin.H{
		"status":        "online",
		"version":       info.Version,
		"location_name": info.LocationName,
		"latency_ms":    latencyMs,
		"speaker_count": speakerCount,
		"tts_engines":   ttsEngines,
	})
}

// ListSpeakers 从 Home Assistant 实时拉取音箱实体和可用 TTS 引擎列表。
func (h *HomeAssistantHandler) ListSpeakers(c *gin.Context) {
	client, haCfg, err := h.buildSavedClient()
	if err != nil {
		Err(c, http.StatusBadRequest, err.Error())
		return
	}

	disc, err := client.DiscoverSpeakers(c.Request.Context())
	now := time.Now()
	if err != nil {
		haCfg.Status = "offline"
		haCfg.LastCheckedAt = &now
		haCfg.LastError = err.Error()
		_ = h.db.Save(&haCfg).Error
		Err(c, http.StatusBadGateway, "拉取 Home Assistant 音箱列表失败: "+err.Error())
		return
	}

	haCfg.Status = "online"
	haCfg.LastCheckedAt = &now
	haCfg.LastError = ""
	_ = h.db.Save(&haCfg).Error

	OK(c, gin.H{
		"enabled":            haCfg.Enabled,
		"default_tts_entity": haCfg.DefaultTTSEntity,
		"speakers":           disc.Speakers,
		"tts_engines":        disc.TTSEngines,
	})
}

type testSpeakRequest struct {
	EntityID   string `json:"entity_id" binding:"required"`
	EntityName string `json:"entity_name"`
	SpeakMode  string `json:"speak_mode"`
	TTSEntity  string `json:"tts_entity"`
	Message    string `json:"message"`
}

// TestSpeak 向指定音箱发送一条测试语音提醒，验证音箱在线与播报链路。
func (h *HomeAssistantHandler) TestSpeak(c *gin.Context) {
	var req testSpeakRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Err(c, http.StatusBadRequest, "请选择要试播的音箱")
		return
	}
	client, haCfg, err := h.buildSavedClient()
	if err != nil {
		Err(c, http.StatusBadRequest, err.Error())
		return
	}

	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		msg = "你好，这是爱快守护发来的 Home Assistant 语音通知测试。"
	}
	ttsEntity := strings.TrimSpace(req.TTSEntity)
	if ttsEntity == "" {
		ttsEntity = haCfg.DefaultTTSEntity
	}

	err = client.Speak(c.Request.Context(), homeassistant.SpeakRequest{
		EntityID:   req.EntityID,
		EntityName: req.EntityName,
		SpeakMode:  req.SpeakMode,
		TTSEntity:  ttsEntity,
		Message:    msg,
	})
	speakerLabel := req.EntityName
	if speakerLabel == "" {
		speakerLabel = req.EntityID
	}
	if err != nil {
		_ = h.db.Create(&domain.AuditLog{
			Category:   "execution",
			Username:   c.GetString("username"),
			ClientIP:   c.ClientIP(),
			Action:     "notify.test",
			TargetType: "homeassistant",
			TargetID:   req.EntityID,
			Detail:     fmt.Sprintf("向音箱「%s」(%s) 发送测试语音失败：%s", speakerLabel, req.EntityID, err.Error()),
			Status:     "failed",
		}).Error
		Err(c, http.StatusBadGateway, err.Error())
		return
	}

	_ = h.db.Create(&domain.AuditLog{
		Category:   "execution",
		Username:   c.GetString("username"),
		ClientIP:   c.ClientIP(),
		Action:     "notify.test",
		TargetType: "homeassistant",
		TargetID:   req.EntityID,
		Detail:     fmt.Sprintf("向音箱「%s」(%s) 发送测试语音成功：%s", speakerLabel, req.EntityID, msg),
		Status:     "success",
	}).Error
	OK(c, gin.H{"message": "语音测试发送成功"})
}
