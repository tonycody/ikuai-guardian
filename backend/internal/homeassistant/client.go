package homeassistant

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

var ErrSpeakerOffline = errors.New("speaker is offline")

// Client 封装 Home Assistant REST API（https://developers.home-assistant.io/docs/api/rest/）。
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
				IdleConnTimeout:     15 * time.Second,
				MaxIdleConnsPerHost: 4,
			},
		},
	}
}

type ConnectionInfo struct {
	Message      string `json:"message"`
	Version      string `json:"version"`
	LocationName string `json:"location_name"`
}

type StateItem struct {
	EntityID    string         `json:"entity_id"`
	State       string         `json:"state"`
	Attributes  map[string]any `json:"attributes"`
	LastChanged string         `json:"last_changed"`
}

type serviceDomain struct {
	Domain   string         `json:"domain"`
	Services map[string]any `json:"services"`
}

// SpeakerEntity 代表从 Home Assistant 发现的可语音播报音箱实体。
type SpeakerEntity struct {
	EntityID     string `json:"entity_id"`
	Name         string `json:"name"`
	Domain       string `json:"domain"`
	State        string `json:"state"`
	IsOffline    bool   `json:"is_offline"`
	SpeakMode    string `json:"speak_mode"`    // tts_speak | notify | text_play | xiaomi_miot
	PlatformHint string `json:"platform_hint"` // 前端可读说明
}

// TTSEngine 代表 Home Assistant 中可用的 TTS 实体或服务。
type TTSEngine struct {
	ID   string `json:"id"`   // 如 tts.edge_tts 或 tts.edge_tts_say
	Name string `json:"name"` // 友好名称
	Kind string `json:"kind"` // entity (tts.speak) | service (tts.<name>)
}

type DiscoveryResult struct {
	Speakers   []SpeakerEntity `json:"speakers"`
	TTSEngines []TTSEngine     `json:"tts_engines"`
}

type SpeakRequest struct {
	EntityID   string
	EntityName string
	SpeakMode  string // auto | tts_speak | tts_service | notify | text_play | xiaomi_miot
	TTSEntity  string // 可选，如 tts.edge_tts 或 tts.edge_tts_say
	Message    string
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) (int, []byte, error) {
	if c.baseURL == "" {
		return 0, nil, errors.New("Home Assistant 地址未配置")
	}
	if c.token == "" {
		return 0, nil, errors.New("Home Assistant 长期访问令牌未配置")
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("连接 Home Assistant 失败: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, raw, errors.New("Home Assistant 认证失败（401），请检查长期访问令牌")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return resp.StatusCode, raw, fmt.Errorf("Home Assistant 返回 HTTP %d: %s", resp.StatusCode, msg)
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, raw, fmt.Errorf("解析 Home Assistant 响应失败: %w", err)
		}
	}
	return resp.StatusCode, raw, nil
}

// TestConnection 校验 Home Assistant API 连通性与访问令牌。
func (c *Client) TestConnection(ctx context.Context) (*ConnectionInfo, error) {
	var apiResp struct {
		Message string `json:"message"`
	}
	if _, _, err := c.doJSON(ctx, http.MethodGet, "/api/", nil, &apiResp); err != nil {
		return nil, err
	}

	info := &ConnectionInfo{Message: apiResp.Message}
	var cfgResp struct {
		Version      string `json:"version"`
		LocationName string `json:"location_name"`
	}
	if _, _, err := c.doJSON(ctx, http.MethodGet, "/api/config", nil, &cfgResp); err == nil {
		info.Version = cfgResp.Version
		info.LocationName = cfgResp.LocationName
	}
	return info, nil
}

// GetState 获取单个实体当前状态（用于播报前离线校验）。
func (c *Client) GetState(ctx context.Context, entityID string) (*StateItem, int, error) {
	var st StateItem
	code, _, err := c.doJSON(ctx, http.MethodGet, "/api/states/"+entityID, nil, &st)
	if err != nil {
		return nil, code, err
	}
	return &st, code, nil
}

// DiscoverSpeakers 拉取 Home Assistant 中所有可用于语音播报的音箱实体及可用 TTS 引擎。
func (c *Client) DiscoverSpeakers(ctx context.Context) (*DiscoveryResult, error) {
	var states []StateItem
	if _, _, err := c.doJSON(ctx, http.MethodGet, "/api/states", nil, &states); err != nil {
		return nil, err
	}

	var services []serviceDomain
	_, _, _ = c.doJSON(ctx, http.MethodGet, "/api/services", nil, &services)

	hasXiaomiMiotSpeaker := false
	hasNotifySendMessage := false
	ttsServices := make([]string, 0)
	for _, sd := range services {
		switch sd.Domain {
		case "xiaomi_miot":
			if _, ok := sd.Services["intelligent_speaker"]; ok {
				hasXiaomiMiotSpeaker = true
			}
		case "notify":
			if _, ok := sd.Services["send_message"]; ok {
				hasNotifySendMessage = true
			}
		case "tts":
			for svcName := range sd.Services {
				if svcName == "speak" || svcName == "clear_cache" {
					continue
				}
				ttsServices = append(ttsServices, svcName)
			}
		}
	}
	sort.Strings(ttsServices)

	// 预扫描同设备前缀的关联实体状态（用于解决 xiaomi_home / xiaomi_miot 中 notify.* / text.* 实体自身为 unknown，但同设备 media_player/sensor 已 unavailable 的情况）
	devicePrefixOffline := make(map[string]bool)
	devicePrefixOnline := make(map[string]bool)
	for _, st := range states {
		prefix := extractDevicePrefix(st.EntityID)
		if prefix == "" {
			continue
		}
		dom := strings.SplitN(st.EntityID, ".", 2)[0]
		s := strings.ToLower(strings.TrimSpace(st.State))
		if s == "unavailable" || s == "offline" || s == "disconnected" {
			devicePrefixOffline[prefix] = true
		} else if dom != "notify" && dom != "text" && s != "unknown" && s != "" && s != "off" {
			devicePrefixOnline[prefix] = true
		}
	}

	speakers := make([]SpeakerEntity, 0)
	ttsEngines := make([]TTSEngine, 0)
	seenTTS := make(map[string]struct{})

	for _, st := range states {
		parts := strings.SplitN(st.EntityID, ".", 2)
		if len(parts) != 2 {
			continue
		}
		domainName := parts[0]
		friendly := friendlyName(st)
		offline := isEntityOffline(domainName, st)
		if !offline && (domainName == "notify" || domainName == "text") {
			if prefix := extractDevicePrefix(st.EntityID); prefix != "" {
				if devicePrefixOffline[prefix] && !devicePrefixOnline[prefix] {
					offline = true
				}
			}
		}

		switch domainName {
		case "tts":
			ttsEngines = append(ttsEngines, TTSEngine{
				ID:   st.EntityID,
				Name: friendly,
				Kind: "entity",
			})
			seenTTS[st.EntityID] = struct{}{}

		case "media_player":
			mode := "tts_speak"
			hint := "标准音箱 (media_player)"
			if hasXiaomiMiotSpeaker && isXiaomiMiotSpeaker(st) {
				mode = "xiaomi_miot"
				hint = "小爱音箱 (xiaomi_miot)"
			}
			speakers = append(speakers, SpeakerEntity{
				EntityID:     st.EntityID,
				Name:         friendly,
				Domain:       domainName,
				State:        st.State,
				IsOffline:    offline,
				SpeakMode:    mode,
				PlatformHint: hint,
			})

		case "notify":
			if isSpeakerNotifyEntity(st.EntityID, friendly) {
				hint := "语音通知实体 (notify)"
				if !hasNotifySendMessage {
					hint = "通知服务实体 (notify)"
				}
				speakers = append(speakers, SpeakerEntity{
					EntityID:     st.EntityID,
					Name:         friendly,
					Domain:       domainName,
					State:        st.State,
					IsOffline:    offline,
					SpeakMode:    "notify",
					PlatformHint: hint,
				})
			}

		case "text":
			if isSpeakerTextEntity(st.EntityID, friendly) {
				speakers = append(speakers, SpeakerEntity{
					EntityID:     st.EntityID,
					Name:         friendly,
					Domain:       domainName,
					State:        st.State,
					IsOffline:    offline,
					SpeakMode:    "text_play",
					PlatformHint: "音箱文本播报 (text)",
				})
			}
		}
	}

	for _, svcName := range ttsServices {
		id := "tts." + svcName
		if _, ok := seenTTS[id]; ok {
			continue
		}
		ttsEngines = append(ttsEngines, TTSEngine{
			ID:   id,
			Name: svcName + " (TTS 服务)",
			Kind: "service",
		})
	}

	sort.Slice(speakers, func(i, j int) bool {
		if speakers[i].IsOffline != speakers[j].IsOffline {
			return !speakers[i].IsOffline
		}
		return speakers[i].Name < speakers[j].Name
	})

	return &DiscoveryResult{
		Speakers:   speakers,
		TTSEngines: ttsEngines,
	}, nil
}

// Speak 向指定 Home Assistant 音箱实体发送语音播报，并在播报前校验音箱是否在线。
func (c *Client) Speak(ctx context.Context, req SpeakRequest) error {
	entityID := strings.TrimSpace(req.EntityID)
	msg := strings.TrimSpace(req.Message)
	if entityID == "" {
		return errors.New("未选择目标音箱实体")
	}
	if msg == "" {
		return errors.New("语音播报内容为空")
	}

	// 1. 播报前先查询实体当前状态，识别离线 / 不存在
	st, code, err := c.GetState(ctx, entityID)
	if err != nil {
		if code == http.StatusNotFound {
			return fmt.Errorf("%w: Home Assistant 中未找到音箱实体 %s", ErrSpeakerOffline, entityID)
		}
		return fmt.Errorf("检查音箱在线状态失败: %w", err)
	}
	displayName := strings.TrimSpace(req.EntityName)
	if displayName == "" {
		displayName = friendlyName(*st)
	}
	domainName := strings.SplitN(entityID, ".", 2)[0]
	if isEntityOffline(domainName, *st) {
		return fmt.Errorf("%w: 音箱「%s」(%s) 当前离线（状态：%s）", ErrSpeakerOffline, displayName, entityID, st.State)
	}

	// 2. 自动确定播报方式
	mode := strings.TrimSpace(req.SpeakMode)
	if mode == "" || mode == "auto" {
		mode = inferSpeakMode(entityID, *st, req.TTSEntity)
	}

	switch mode {
	case "text_play":
		_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/text/set_value", map[string]any{
			"entity_id": entityID,
			"value":     msg,
		}, nil)
		return err

	case "notify":
		// HA 2024.5+（含小米官方 xiaomi_home）使用 notify.send_message
		code, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/notify/send_message", map[string]any{
			"entity_id": entityID,
			"message":   msg,
		}, nil)
		if err != nil && (code == http.StatusNotFound || code == http.StatusBadRequest) {
			// 回退旧版 notify.<service>
			svc := strings.TrimPrefix(entityID, "notify.")
			_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/notify/"+svc, map[string]any{
				"message": msg,
			}, nil)
		}
		return err

	case "xiaomi_miot":
		_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/xiaomi_miot/intelligent_speaker", map[string]any{
			"entity_id": entityID,
			"text":      msg,
			"execute":   false,
			"silent":    false,
		}, nil)
		return err

	case "tts_service":
		ttsSvc := strings.TrimSpace(req.TTSEntity)
		ttsSvc = strings.TrimPrefix(ttsSvc, "tts.")
		if ttsSvc == "" {
			return errors.New("未配置 TTS 播报服务（请在系统设置中选择默认 TTS 引擎）")
		}
		_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/tts/"+ttsSvc, map[string]any{
			"entity_id": entityID,
			"message":   msg,
		}, nil)
		return err

	default: // tts_speak
		ttsEntity := strings.TrimSpace(req.TTSEntity)
		if ttsEntity == "" {
			// 尝试自动发现第一个可用 TTS 引擎
			disc, derr := c.DiscoverSpeakers(ctx)
			if derr == nil && len(disc.TTSEngines) > 0 {
				ttsEntity = disc.TTSEngines[0].ID
				if disc.TTSEngines[0].Kind == "service" {
					svc := strings.TrimPrefix(ttsEntity, "tts.")
					_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/tts/"+svc, map[string]any{
						"entity_id": entityID,
						"message":   msg,
					}, nil)
					return err
				}
			}
		}
		if ttsEntity == "" {
			return errors.New("Home Assistant 中未找到可用的 TTS 引擎，请在系统设置中指定默认 TTS 引擎")
		}
		if strings.HasSuffix(ttsEntity, "_say") {
			svc := strings.TrimPrefix(ttsEntity, "tts.")
			_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/tts/"+svc, map[string]any{
				"entity_id": entityID,
				"message":   msg,
			}, nil)
			return err
		}
		_, _, err = c.doJSON(ctx, http.MethodPost, "/api/services/tts/speak", map[string]any{
			"entity_id":              ttsEntity,
			"media_player_entity_id": entityID,
			"message":                msg,
		}, nil)
		return err
	}
}

func isEntityOffline(domainName string, st StateItem) bool {
	s := strings.ToLower(strings.TrimSpace(st.State))
	switch s {
	case "unavailable", "offline", "disconnected", "dead":
		return true
	}

	// 检查常见集成的离线属性字段
	if st.Attributes != nil {
		if v, ok := st.Attributes["available"].(bool); ok && !v {
			return true
		}
		if v, ok := st.Attributes["online"].(bool); ok && !v {
			return true
		}
		if v, ok := st.Attributes["connected"].(bool); ok && !v {
			return true
		}
		if v, ok := st.Attributes["status"].(string); ok {
			sv := strings.ToLower(strings.TrimSpace(v))
			if sv == "offline" || sv == "unavailable" || sv == "disconnected" {
				return true
			}
		}
	}

	// notify.* / text.* 实体在 HA 启动后未触发过时状态常为 unknown，不能单凭 unknown 判离线（由同设备关联实体补充判断）
	if domainName == "notify" || domainName == "text" {
		return false
	}

	// media_player.*：处于 unknown / off / 空 时视为离线或已关机不可播报
	return s == "unknown" || s == "off" || s == ""
}

// extractDevicePrefix 提取同一物理设备的实体前缀（如 xiaomi_cn_123456_l05c），用于关联判定 notify/text 的设备在线状态。
func extractDevicePrefix(entityID string) string {
	parts := strings.SplitN(entityID, ".", 2)
	if len(parts) != 2 {
		return ""
	}
	tokens := strings.Split(parts[1], "_")
	if len(tokens) >= 4 && (tokens[0] == "xiaomi" || tokens[0] == "mico" || tokens[0] == "xiaoai") {
		return strings.Join(tokens[:4], "_")
	}
	return ""
}

func friendlyName(st StateItem) string {
	if st.Attributes != nil {
		if fn, ok := st.Attributes["friendly_name"].(string); ok && strings.TrimSpace(fn) != "" {
			return strings.TrimSpace(fn)
		}
	}
	return st.EntityID
}

func isXiaomiMiotSpeaker(st StateItem) bool {
	if st.Attributes == nil {
		return false
	}
	if _, ok := st.Attributes["miot_type"]; ok {
		return true
	}
	if _, ok := st.Attributes["xiaoai_id"]; ok {
		return true
	}
	id := strings.ToLower(st.EntityID)
	return strings.Contains(id, "xiaomi") || strings.Contains(id, "xiaoai") || strings.Contains(id, "mico")
}

func isSpeakerNotifyEntity(entityID, friendly string) bool {
	low := strings.ToLower(entityID + " " + friendly)
	for _, kw := range []string{"play_text", "tts", "speak", "speaker", "xiaoai", "xiaomi", "音箱", "小爱", "播报", "语音"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func isSpeakerTextEntity(entityID, friendly string) bool {
	low := strings.ToLower(entityID + " " + friendly)
	for _, kw := range []string{"play_text", "tts", "播报", "播放文本", "小爱"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func inferSpeakMode(entityID string, st StateItem, ttsEntity string) string {
	if strings.HasPrefix(entityID, "text.") {
		return "text_play"
	}
	if strings.HasPrefix(entityID, "notify.") {
		return "notify"
	}
	if strings.HasSuffix(strings.TrimSpace(ttsEntity), "_say") {
		return "tts_service"
	}
	return "tts_speak"
}
