// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
	"testing"

	"coursehub/internal/core"
)

// 在本项目验证码浏览器内验证通过后，必须自动确认记录并重新提交原任务，无需人工再点确认。
func TestCaptchaPassedAutoResumesTask(t *testing.T) {
	root := t.TempDir()
	srv := NewServer(root)
	defer srv.queue.Close()
	srv.CoursesFn = func(platform, account string, deep bool) ([]core.CourseRow, error) {
		return nil, nil
	}
	srv.BrushFn = func(platform, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		return nil
	}
	store := core.NewCaptchaStore(root)
	store.AddRac("acc1", "zhs", "brush", "测试续跑", "触发平台风控（code=-12：需要弹出滑块验证）",
		"RAC123", map[string]interface{}{
			"action": "brush", "platform": "zhs", "account": "acc1",
			"name": "测试续跑", "keys": []interface{}{"k1"},
		})
	items := store.List()
	if len(items) == 0 {
		t.Fatal("验证码记录未写入")
	}
	item := items[0]
	mgr := NewCaptchaBrowserMgr(srv)
	sess := &capBrowserSession{id: item.ID, account: item.Account, rac: item.Rac, state: "passed"}
	mgr.autoResume(sess)

	snap := sess.snapshot()
	if snap["autoResumed"] != true {
		t.Fatalf("验证通过后应自动续跑，session=%#v", snap)
	}
	tid, _ := snap["taskId"].(string)
	if tid == "" {
		t.Fatalf("自动续跑应返回任务 ID，session=%#v", snap)
	}
	if msg, _ := snap["message"].(string); !strings.Contains(msg, "自动继续任务") {
		t.Fatalf("提示应说明已自动继续任务，实际 %q", msg)
	}
	if fresh, ok := store.Get(item.ID); !ok || !fresh.Resolved {
		t.Fatalf("验证码记录应自动标记为已处理，实际 %#v", fresh)
	}
	if task := srv.queue.Get(tid); task == nil {
		t.Fatalf("自动续跑任务 %s 未进入队列", tid)
	}
}
