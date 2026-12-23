// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"coursehub/internal/core"
)

func TestTaskLogsAndSingleDeleteAPI(t *testing.T) {
	srv := newTestServer(t)
	task := srv.queue.Submit("刷课 测试课程", "brush", "acc", func(_ *core.Task, cb func(string, float64, string)) error {
		cb("测试课程A", 50, "第一章 · 视频 ✓")
		cb("测试课程A", 100, "第二章 · 未完成")
		return nil
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && srv.queue.Get(task.ID)["status"] != "done" {
		time.Sleep(10 * time.Millisecond)
	}
	if srv.queue.Get(task.ID)["status"] != "done" {
		t.Fatalf("task not done: %#v", srv.queue.Get(task.ID))
	}

	// 列表带 logCount 但不带完整日志。
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/tasks", nil))
	var list struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("tasks list: err=%v body=%s", err, w.Body.String())
	}
	if _, has := list.Items[0]["logs"]; has || int(list.Items[0]["logCount"].(float64)) < 3 {
		t.Fatalf("list should expose logCount without full logs: %v", list.Items[0])
	}
	// 详细日志接口返回运行中/完成后保留的全部日志，包含课程/问题。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/tasks/logs?id="+task.ID, nil))
	var detail struct {
		OK    bool                     `json:"ok"`
		ID    string                   `json:"id"`
		Task  map[string]interface{}   `json:"task"`
		Logs  []map[string]interface{} `json:"logs"`
		Error string                   `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil || !detail.OK || len(detail.Logs) < 3 {
		t.Fatalf("task detail: err=%v body=%s", err, w.Body.String())
	}
	var all strings.Builder
	for _, l := range detail.Logs {
		all.WriteString(core.JStr(l, "message") + "\n")
	}
	for _, want := range []string{"测试课程A", "视频 ✓", "未完成", "任务执行完成"} {
		if !strings.Contains(all.String(), want) {
			t.Fatalf("detail logs missing %q: %s", want, all.String())
		}
	}
	// 删除单个任务记录及详细日志，不影响其他任务；任务不存在后详情接口返回明确错误。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/delete", strings.NewReader(`{"id":"`+task.ID+`"}`)))
	var del struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &del); err != nil || !del.OK {
		t.Fatalf("delete single task: err=%v body=%s", err, w.Body.String())
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/tasks/logs?id="+task.ID, nil))
	var missing struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &missing); err != nil || missing.OK || missing.Error == "" {
		t.Fatalf("deleted task detail should fail: err=%v body=%s", err, w.Body.String())
	}
}
