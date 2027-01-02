package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscoverSpeakersAndSpeakDispatch(t *testing.T) {
	var calledPath string
	var calledBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/states":
			_ = json.NewEncoder(w).Encode([]StateItem{
				{
					EntityID:   "media_player.living_room_speaker",
					State:      "idle",
					Attributes: map[string]any{"friendly_name": "客厅音箱"},
				},
				{
					EntityID:   "media_player.xiaomi_l05c",
					State:      "unavailable",
					Attributes: map[string]any{"friendly_name": "卧室小爱", "miot_type": "urn:miot-spec-v2:device:speaker"},
				},
				{
					EntityID:   "notify.xiaomi_cn_123_play_text",
					State:      "unknown",
					Attributes: map[string]any{"friendly_name": "小爱音箱播放文本"},
				},
				{
					EntityID:   "text.xiaomi_cn_456_play_text",
					State:      "idle",
					Attributes: map[string]any{"friendly_name": "书房小爱播报"},
				},
				{
					EntityID:   "tts.edge_tts",
					State:      "unknown",
					Attributes: map[string]any{"friendly_name": "Edge TTS"},
				},
			})
		case "/api/services":
			_ = json.NewEncoder(w).Encode([]serviceDomain{
				{Domain: "xiaomi_miot", Services: map[string]any{"intelligent_speaker": map[string]any{}}},
				{Domain: "notify", Services: map[string]any{"send_message": map[string]any{}}},
				{Domain: "tts", Services: map[string]any{"speak": map[string]any{}, "cloud_say": map[string]any{}}},
			})
		case "/api/states/media_player.xiaomi_l05c":
			_ = json.NewEncoder(w).Encode(StateItem{
				EntityID:   "media_player.xiaomi_l05c",
				State:      "unavailable",
				Attributes: map[string]any{"friendly_name": "卧室小爱"},
			})
		case "/api/states/media_player.living_room_speaker":
			_ = json.NewEncoder(w).Encode(StateItem{
				EntityID:   "media_player.living_room_speaker",
				State:      "idle",
				Attributes: map[string]any{"friendly_name": "客厅音箱"},
			})
		case "/api/states/text.xiaomi_cn_456_play_text":
			_ = json.NewEncoder(w).Encode(StateItem{
				EntityID:   "text.xiaomi_cn_456_play_text",
				State:      "idle",
				Attributes: map[string]any{"friendly_name": "书房小爱播报"},
			})
		default:
			calledPath = r.URL.Path
			calledBody = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&calledBody)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("[]"))
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-token")
	ctx := context.Background()

	// 1. DiscoverSpeakers
	disc, err := client.DiscoverSpeakers(ctx)
	if err != nil {
		t.Fatalf("DiscoverSpeakers failed: %v", err)
	}
	if len(disc.Speakers) != 4 {
		t.Fatalf("expected 4 speakers, got %d: %+v", len(disc.Speakers), disc.Speakers)
	}
	if len(disc.TTSEngines) != 2 {
		t.Fatalf("expected 2 TTS engines, got %d: %+v", len(disc.TTSEngines), disc.TTSEngines)
	}

	// 2. Offline speaker must return ErrSpeakerOffline without calling service
	err = client.Speak(ctx, SpeakRequest{
		EntityID:   "media_player.xiaomi_l05c",
		EntityName: "卧室小爱",
		SpeakMode:  "xiaomi_miot",
		Message:    "即将断网",
	})
	if !errors.Is(err, ErrSpeakerOffline) {
		t.Fatalf("expected ErrSpeakerOffline for unavailable speaker, got: %v", err)
	}
	if calledPath != "" {
		t.Fatalf("expected no service call when speaker is offline, got %s", calledPath)
	}

	// 3. Standard media_player + tts.speak
	err = client.Speak(ctx, SpeakRequest{
		EntityID:  "media_player.living_room_speaker",
		SpeakMode: "tts_speak",
		TTSEntity: "tts.edge_tts",
		Message:   "电视还有3分钟断网",
	})
	if err != nil {
		t.Fatalf("Speak tts_speak failed: %v", err)
	}
	if calledPath != "/api/services/tts/speak" || calledBody["media_player_entity_id"] != "media_player.living_room_speaker" {
		t.Fatalf("unexpected tts_speak call: path=%s body=%+v", calledPath, calledBody)
	}

	// 4. text_play entity
	err = client.Speak(ctx, SpeakRequest{
		EntityID:  "text.xiaomi_cn_456_play_text",
		SpeakMode: "text_play",
		Message:   "电视已恢复上网",
	})
	if err != nil {
		t.Fatalf("Speak text_play failed: %v", err)
	}
	if calledPath != "/api/services/text/set_value" || calledBody["value"] != "电视已恢复上网" {
		t.Fatalf("unexpected text_play call: path=%s body=%+v", calledPath, calledBody)
	}
}

func TestOfflineDetectionAllStates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/states":
			_ = json.NewEncoder(w).Encode([]StateItem{
				{EntityID: "media_player.tv_off", State: "off", Attributes: map[string]any{"friendly_name": "已关机音箱"}},
				{EntityID: "media_player.online_idle", State: "idle", Attributes: map[string]any{"friendly_name": "在线待机音箱"}},
				{EntityID: "notify.xiaomi_cn_999_l05c_play_text", State: "unknown", Attributes: map[string]any{"friendly_name": "断电小爱"}},
				{EntityID: "sensor.xiaomi_cn_999_l05c_status", State: "unavailable", Attributes: map[string]any{}},
			})
		case "/api/services":
			_ = json.NewEncoder(w).Encode([]serviceDomain{})
		}
	}))
	defer srv.Close()

	disc, err := NewClient(srv.URL, "tok").DiscoverSpeakers(context.Background())
	if err != nil {
		t.Fatalf("DiscoverSpeakers failed: %v", err)
	}
	byID := map[string]SpeakerEntity{}
	for _, s := range disc.Speakers {
		byID[s.EntityID] = s
	}
	if !byID["media_player.tv_off"].IsOffline {
		t.Fatal("media_player with state=off should be marked offline")
	}
	if byID["media_player.online_idle"].IsOffline {
		t.Fatal("media_player with state=idle should be marked online")
	}
	if !byID["notify.xiaomi_cn_999_l05c_play_text"].IsOffline {
		t.Fatal("xiaomi notify entity whose sibling sensor is unavailable should be marked offline")
	}
}
