// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"testing"
	"time"

	"coursehub/internal/core"
)

// TestCaptchaStartReturnsImmediately 启动验证码必须立即返回 starting，
// 真实浏览器操作在后台 goroutine 进行，前端不会一直卡在「加载中」。
func TestCaptchaStartReturnsImmediately(t *testing.T) {
	root := t.TempDir()
	s := NewServer(root)
	t.Cleanup(func() { s.queue.Close() })
	// 写一个待处理验证码记录（zhs + rac），确保能通过 Start 前置校验。
	st := core.NewCaptchaStore(root)
	st.AddRac("test-account", "zhs", "brush", "测试刷课", "触发平台风控（code=-12：需要弹出滑块验证）", "RAC123", map[string]interface{}{"action": "brush"})
	items := st.List()
	if len(items) == 0 {
		t.Fatal("验证码记录未写入")
	}
	mgr := NewCaptchaBrowserMgr(s)
	block := make(chan struct{})
	mgr.runStartFn = func(*capBrowserSession) error {
		<-block
		return nil
	}
	defer close(block)
	begin := time.Now()
	sess, err := mgr.Start(items[0].ID)
	elapsed := time.Since(begin)
	if err != nil {
		t.Fatalf("Start 应异步返回不应报错：%v", err)
	}
	if sess["state"] != "starting" {
		t.Fatalf("Start 应立即返回 starting，实际 %v", sess["state"])
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("Start 阻塞了 %v，应立即返回", elapsed)
	}
	if stage, _ := sess["stage"].(string); stage == "" {
		t.Fatal("Start 应带阶段文案供前端显示进度")
	}
	if p, ok := sess["progress"].(int); !ok || p <= 0 || p > 100 {
		t.Fatalf("Start 应带 0-100 的初始进度，实际 %#v", sess["progress"])
	}
}
