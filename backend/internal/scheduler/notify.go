package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tonycody/ikuai-guardian/backend/internal/crypto"
	"github.com/tonycody/ikuai-guardian/backend/internal/domain"
	"github.com/tonycody/ikuai-guardian/backend/internal/homeassistant"
)

const (
	DefaultTplBeforeBlock   = "{device}还有{minutes}分钟即将断网，请提前做好准备"
	DefaultTplBeforeRest    = "{device}还有{minutes}分钟即将进入强制休息，请提前做好准备"
	DefaultTplOnBlock       = "{device}可用时段已结束，已自动断网"
	DefaultTplOnRestStart   = "{device}使用时间已满，请休息{minutes}分钟"
	DefaultTplBeforeUnblock = "{device}还有{minutes}分钟即将恢复上网"
	DefaultTplOnUnblock     = "{device}已进入允许时段，已恢复上网"
	DefaultTplOnRestEnd     = "{device}休息时间已满，已恢复上网"
)

// RenderNotifyMessage 根据模板和变量渲染语音播报文案。
func RenderNotifyMessage(template, defaultTpl, deviceName, ruleName string, minutes int) string {
	tpl := strings.TrimSpace(template)
	if tpl == "" {
		tpl = defaultTpl
	}
	if minutes < 1 {
		minutes = 1
	}
	replacer := strings.NewReplacer(
		"{device}", deviceName,
		"{rule}", ruleName,
		"{minutes}", fmt.Sprintf("%d", minutes),
	)
	return replacer.Replace(tpl)
}

func (e *WatchRestEngine) markNotifyOnce(key string, now time.Time) bool {
	e.notifyMu.Lock()
	defer e.notifyMu.Unlock()

	// 顺带清理 24 小时前的去重键，避免内存增长
	if len(e.sentNotify) > 256 {
		cutoff := now.Add(-24 * time.Hour)
		for k, ts := range e.sentNotify {
			if ts.Before(cutoff) {
				delete(e.sentNotify, k)
			}
		}
	}
	if _, exists := e.sentNotify[key]; exists {
		return false
	}
	e.sentNotify[key] = now
	return true
}

func (e *WatchRestEngine) clearCycleNotifyKey(policyID uint) {
	e.notifyMu.Lock()
	delete(e.sentNotify, fmt.Sprintf("p%d:before_block:cycle", policyID))
	e.notifyMu.Unlock()
}

// evaluatePolicyNotifications 检查并触发规则关联的 Home Assistant 语音通知（即将断网、已断网、即将解除断网、已解除断网）。
func (e *WatchRestEngine) evaluatePolicyNotifications(
	device *domain.Device,
	p *domain.ControlPolicy,
	cfg domain.WatchRestConfig,
	prevState string,
	isNewState bool,
	state *domain.WatchRestState,
	now time.Time,
	overrides map[string]string,
) {
	nc := cfg.Notification
	if nc == nil || !nc.Enabled || len(nc.ResolveSpeakers()) == 0 {
		return
	}

	// 新周期开始或离开 watching/paused 时重置本周期的「即将断网」提醒标记
	if state.State == "resting" || state.State == "blocked_window" || (state.State == "idle" && state.AccumulatedWatchSec < 60) {
		e.clearCycleNotifyKey(p.ID)
	}

	advanceMin := nc.AdvanceMinutes
	if advanceMin <= 0 {
		advanceMin = 3
	}
	advanceSec := advanceMin * 60

	// 1. 状态跃迁类通知：已断网 / 已恢复上网（跳过首次新建规则时的初始态）
	if !isNewState && prevState != "" && prevState != state.State {
		wasBlocked := prevState == "resting" || prevState == "blocked_window"
		nowBlocked := state.State == "resting" || state.State == "blocked_window"

		if !wasBlocked && nowBlocked && nc.NotifyOnBlock {
			mins := cfg.RestDurationMin
			defaultTpl := DefaultTplOnRestStart
			if state.State == "blocked_window" {
				defaultTpl = DefaultTplOnBlock
				if nextAt := nextAllowedWindowStart(now, cfg, overrides); nextAt != nil {
					mins = int(math.Ceil(nextAt.Sub(now).Minutes()))
				}
			}
			msg := RenderNotifyMessage(nc.TemplateOnBlock, defaultTpl, device.Alias, p.Name, mins)
			e.dispatchVoiceNotification(device, p, *nc, "notify.on_block", msg)
		} else if wasBlocked && !nowBlocked && nc.NotifyOnUnblock {
			defaultTpl := DefaultTplOnUnblock
			if prevState == "resting" {
				defaultTpl = DefaultTplOnRestEnd
			}
			msg := RenderNotifyMessage(nc.TemplateOnUnblock, defaultTpl, device.Alias, p.Name, 0)
			e.dispatchVoiceNotification(device, p, *nc, "notify.on_unblock", msg)
		}
	}

	// 2. 提前提醒：即将断网前 N 分钟
	if nc.NotifyBeforeBlock {
		// 2a. 计时循环即将满时长触发休息
		if state.State == "watching" && cfg.CycleEnabled && cfg.WatchLimitMin > 0 {
			remSec := cfg.WatchLimitMin*60 - state.AccumulatedWatchSec
			if remSec > 0 && remSec <= advanceSec {
				if e.markNotifyOnce(fmt.Sprintf("p%d:before_block:cycle", p.ID), now) {
					remMin := int(math.Ceil(float64(remSec) / 60.0))
					msg := RenderNotifyMessage(nc.TemplateBeforeBlock, DefaultTplBeforeRest, device.Alias, p.Name, remMin)
					e.dispatchVoiceNotification(device, p, *nc, "notify.before_block", msg)
				}
			}
		}

		// 2b. 允许时段即将结束（或禁止时段即将开始）
		if state.State != "blocked_window" && state.State != "resting" {
			if endT, _ := nextWindowEndHint(now, cfg); endT != nil {
				remSec := int(endT.Sub(now).Seconds())
				if remSec > 0 && remSec <= advanceSec {
					key := fmt.Sprintf("p%d:before_block:win:%s", p.ID, endT.Format("2006-01-02T15:04"))
					if e.markNotifyOnce(key, now) {
						remMin := int(math.Ceil(float64(remSec) / 60.0))
						msg := RenderNotifyMessage(nc.TemplateBeforeBlock, DefaultTplBeforeBlock, device.Alias, p.Name, remMin)
						e.dispatchVoiceNotification(device, p, *nc, "notify.before_block", msg)
					}
				}
			}
		}
	}

	// 3. 提前提醒：即将解除断网前 N 分钟
	if nc.NotifyBeforeUnblock {
		// 3a. 强制休息即将结束
		if state.State == "resting" && state.RestUntil != nil {
			remSec := int(state.RestUntil.Sub(now).Seconds())
			if remSec > 0 && remSec <= advanceSec {
				key := fmt.Sprintf("p%d:before_unblock:rest:%d", p.ID, state.RestUntil.Unix()/60)
				if e.markNotifyOnce(key, now) {
					remMin := int(math.Ceil(float64(remSec) / 60.0))
					msg := RenderNotifyMessage(nc.TemplateBeforeUnblock, DefaultTplBeforeUnblock, device.Alias, p.Name, remMin)
					e.dispatchVoiceNotification(device, p, *nc, "notify.before_unblock", msg)
				}
			}
		}

		// 3b. 断网时间段即将结束
		if state.State == "blocked_window" {
			if nextAt := nextAllowedWindowStart(now, cfg, overrides); nextAt != nil {
				remSec := int(nextAt.Sub(now).Seconds())
				if remSec > 0 && remSec <= advanceSec {
					key := fmt.Sprintf("p%d:before_unblock:win:%s", p.ID, nextAt.Format("2006-01-02T15:04"))
					if e.markNotifyOnce(key, now) {
						remMin := int(math.Ceil(float64(remSec) / 60.0))
						msg := RenderNotifyMessage(nc.TemplateBeforeUnblock, DefaultTplBeforeUnblock, device.Alias, p.Name, remMin)
						e.dispatchVoiceNotification(device, p, *nc, "notify.before_unblock", msg)
					}
				}
			}
		}
	}
}

// NotifyPolicyEvent 在单条规则发生重置计时/启停等变更时，按规则配置异步向绑定音箱发送语音提醒。
func (e *WatchRestEngine) NotifyPolicyEvent(device *domain.Device, p *domain.ControlPolicy, eventKind, action, message string) {
	if device == nil || p == nil || strings.TrimSpace(p.ExtraConfig) == "" {
		return
	}
	var cfg domain.WatchRestConfig
	if err := json.Unmarshal([]byte(p.ExtraConfig), &cfg); err != nil {
		return
	}
	nc := cfg.Notification
	if nc == nil || !nc.Enabled || len(nc.ResolveSpeakers()) == 0 {
		return
	}
	if eventKind == "manual" && nc.NotifyOnManual != nil && !*nc.NotifyOnManual {
		return
	}
	if eventKind == "rule_change" && nc.NotifyOnRuleChange != nil && !*nc.NotifyOnRuleChange {
		return
	}
	e.dispatchVoiceNotification(device, p, *nc, action, message)
}

// NotifyDeviceEvent 在设备发生手动允许/禁止/恢复按规则或总开关切换时，向该设备规则绑定的所有音箱（按实体去重）同时播报提醒。
func (e *WatchRestEngine) NotifyDeviceEvent(device *domain.Device, eventKind, action, message string) {
	if device == nil {
		return
	}
	policies := device.Policies
	if len(policies) == 0 {
		_ = e.db.Where("device_id = ?", device.ID).Find(&policies).Error
	}
	sentEntity := make(map[string]struct{})
	for i := range policies {
		p := &policies[i]
		if strings.TrimSpace(p.ExtraConfig) == "" {
			continue
		}
		var cfg domain.WatchRestConfig
		if err := json.Unmarshal([]byte(p.ExtraConfig), &cfg); err != nil {
			continue
		}
		nc := cfg.Notification
		if nc == nil || !nc.Enabled {
			continue
		}
		if eventKind == "manual" && nc.NotifyOnManual != nil && !*nc.NotifyOnManual {
			continue
		}
		if eventKind == "rule_change" && nc.NotifyOnRuleChange != nil && !*nc.NotifyOnRuleChange {
			continue
		}
		for _, sp := range nc.ResolveSpeakers() {
			if _, dup := sentEntity[sp.EntityID]; dup {
				continue
			}
			sentEntity[sp.EntityID] = struct{}{}
			e.dispatchSingleSpeaker(device, p, sp, nc.TTSEntity, action, message)
		}
	}
}

func (e *WatchRestEngine) dispatchVoiceNotification(
	device *domain.Device,
	p *domain.ControlPolicy,
	nc domain.PolicyNotifyConfig,
	action string,
	message string,
) {
	for _, sp := range nc.ResolveSpeakers() {
		e.dispatchSingleSpeaker(device, p, sp, nc.TTSEntity, action, message)
	}
}

func (e *WatchRestEngine) dispatchSingleSpeaker(
	device *domain.Device,
	p *domain.ControlPolicy,
	sp domain.NotifySpeakerTarget,
	ruleTTSEntity string,
	action string,
	message string,
) {
	rid := device.RouterID
	did := device.ID
	deviceAlias := device.Alias
	policyID := p.ID
	speakerLabel := strings.TrimSpace(sp.EntityName)
	if speakerLabel == "" {
		speakerLabel = sp.EntityID
	}

	go func() {
		var haCfg domain.HomeAssistantConfig
		if err := e.db.First(&haCfg, 1).Error; err != nil || !haCfg.Enabled || strings.TrimSpace(haCfg.BaseURL) == "" {
			_ = e.db.Create(&domain.AuditLog{
				Category:   "execution",
				Username:   "system",
				RouterID:   &rid,
				DeviceID:   &did,
				DeviceName: deviceAlias,
				Action:     action,
				TargetType: "policy",
				TargetID:   fmt.Sprintf("%d", policyID),
				Detail:     fmt.Sprintf("向音箱「%s」(%s) 发送语音通知失败：平台未启用或未配置 Home Assistant（原计划播报：%s）", speakerLabel, sp.EntityID, message),
				Status:     "failed",
			}).Error
			return
		}

		plainToken, err := crypto.Decrypt(e.secretKey, haCfg.Token)
		if err != nil || strings.TrimSpace(plainToken) == "" {
			_ = e.db.Create(&domain.AuditLog{
				Category:   "execution",
				Username:   "system",
				RouterID:   &rid,
				DeviceID:   &did,
				DeviceName: deviceAlias,
				Action:     action,
				TargetType: "policy",
				TargetID:   fmt.Sprintf("%d", policyID),
				Detail:     fmt.Sprintf("向音箱「%s」(%s) 发送语音通知失败：Home Assistant 访问令牌无效（原计划播报：%s）", speakerLabel, sp.EntityID, message),
				Status:     "failed",
			}).Error
			return
		}

		ttsEntity := strings.TrimSpace(ruleTTSEntity)
		if ttsEntity == "" {
			ttsEntity = haCfg.DefaultTTSEntity
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		client := homeassistant.NewClient(haCfg.BaseURL, plainToken)
		err = client.Speak(ctx, homeassistant.SpeakRequest{
			EntityID:   sp.EntityID,
			EntityName: speakerLabel,
			SpeakMode:  sp.SpeakMode,
			TTSEntity:  ttsEntity,
			Message:    message,
		})

		if err != nil {
			_ = e.db.Create(&domain.AuditLog{
				Category:   "execution",
				Username:   "system",
				RouterID:   &rid,
				DeviceID:   &did,
				DeviceName: deviceAlias,
				Action:     action,
				TargetType: "policy",
				TargetID:   fmt.Sprintf("%d", policyID),
				Detail:     fmt.Sprintf("向音箱「%s」(%s) 发送语音通知失败：%s（原计划播报：%s）", speakerLabel, sp.EntityID, err.Error(), message),
				Status:     "failed",
			}).Error
			return
		}

		_ = e.db.Create(&domain.AuditLog{
			Category:   "execution",
			Username:   "system",
			RouterID:   &rid,
			DeviceID:   &did,
			DeviceName: deviceAlias,
			Action:     action,
			TargetType: "policy",
			TargetID:   fmt.Sprintf("%d", policyID),
			Detail:     fmt.Sprintf("已向音箱「%s」(%s) 发送语音通知：%s", speakerLabel, sp.EntityID, message),
			Status:     "success",
		}).Error
	}()
}
