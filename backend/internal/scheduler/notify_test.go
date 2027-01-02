package scheduler

import (
	"testing"
	"time"
)

func TestRenderNotifyMessageAndDedupe(t *testing.T) {
	msg := RenderNotifyMessage("", DefaultTplBeforeBlock, "小米电视", "用 40 分钟休 15 分钟", 3)
	if msg != "小米电视还有3分钟即将断网，请提前做好准备" {
		t.Fatalf("unexpected default rendered message: %s", msg)
	}

	custom := RenderNotifyMessage("{device}（{rule}）将在{minutes}分钟后休息", DefaultTplBeforeBlock, "小米电视", "客厅规则", 5)
	if custom != "小米电视（客厅规则）将在5分钟后休息" {
		t.Fatalf("unexpected custom rendered message: %s", custom)
	}

	engine := NewWatchRestEngine(nil, "secret", 15*time.Second)
	now := time.Now()
	if !engine.markNotifyOnce("p1:before_block:cycle", now) {
		t.Fatal("first markNotifyOnce should return true")
	}
	if engine.markNotifyOnce("p1:before_block:cycle", now.Add(15*time.Second)) {
		t.Fatal("second markNotifyOnce with same key should return false")
	}
	engine.clearCycleNotifyKey(1)
	if !engine.markNotifyOnce("p1:before_block:cycle", now.Add(20*time.Minute)) {
		t.Fatal("markNotifyOnce after clearCycleNotifyKey should return true")
	}
}
