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
	"coursehub/internal/platform"
)

func TestHomeworkPageOnlyTeacherAndOtherNotTaskPoints(t *testing.T) {
	srv := newTestServer(t)
	srv.HomeworkFn = func(plat, account string) []core.HomeworkItem {
		switch plat {
		case "chaoxing":
			return []core.HomeworkItem{
				{Platform: "chaoxing", Course: "课程A", Name: "老师布置作业", State: "未完成", Key: "cxhw:1:2", Category: "teacher"},
				{Platform: "chaoxing", Course: "课程A", Name: "章节任务点", State: "待完成", Key: "cx:1:3:章节", Category: "taskpoint"},
			}
		case "zhs":
			return []core.HomeworkItem{{Platform: "zhs", Course: "课程B", Name: "知到作业", State: "未完成", Key: "zhs:1:2", Category: "teacher"}}
		case "icve":
			return []core.HomeworkItem{{Platform: "icve", Course: "课程C", Name: "课件测验", State: "未完成", Key: "icve-1", Category: "other"}}
		}
		return nil
	}
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/homework?account=wzj", nil))
	var out struct {
		Count int                      `json:"count"`
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Count != 3 || len(out.Items) != 3 {
		t.Fatalf("homework should exclude taskpoint items: %+v", out)
	}
	cats := map[string]int{}
	for _, it := range out.Items {
		if strings.HasPrefix(core.JStr(it, "key"), "cx:") {
			t.Fatalf("cx taskpoint leaked into homework page: %v", it)
		}
		cats[core.JStr(it, "category")]++
	}
	if cats["teacher"] != 2 || cats["other"] != 1 || cats["taskpoint"] != 0 {
		t.Fatalf("categories=%v", cats)
	}
}

func TestCourseTaskPointsDedicatedEndpointAndCache(t *testing.T) {
	srv := newTestServer(t)
	fake := []core.HomeworkItem{{
		Platform: "chaoxing", Course: "测试课程", Name: "章节测验", State: "待完成",
		Key: "cx:111:222:章节测验", Category: "taskpoint",
		Extra: map[string]string{"courseId": "111", "workId": "w1"},
	}}
	srv.TaskPointHomeworkFn = func(account string) []core.HomeworkItem { return fake }
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/course/taskpoints?account=default", nil))
	var out struct {
		OK    bool                     `json:"ok"`
		Count int                      `json:"count"`
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Count != 1 || core.JStr(out.Items[0], "courseKey") != "111" || core.JStr(out.Items[0], "category") != "taskpoint" {
		t.Fatalf("taskpoints response=%+v", out)
	}
	// 写入任务点缓存后，下线扫描源仍可秒读缓存。
	srv.TaskPointHomeworkFn = func(account string) []core.HomeworkItem { return nil }
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/course/taskpoints?account=default&cached=1", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || core.JStr(out.Items[0], "key") != "cx:111:222:章节测验" {
		t.Fatalf("taskpoint cache=%+v", out)
	}
	// 章节任务点作业使用独立动作提交，老师作业动作不再接受 cx:
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/submit",
		strings.NewReader(`{"action":"doHomework","platform":"chaoxing","account":"default","keys":["cx:111:222:章节测验"]}`)))
	if w.Code != 400 {
		t.Fatalf("doHomework should reject cx keys: %d %s", w.Code, w.Body.String())
	}
	called := make(chan struct{}, 1)
	srv.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		called <- struct{}{}
		return nil
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/submit",
		strings.NewReader(`{"action":"doTaskPointHomework","platform":"chaoxing","account":"default","keys":["cx:111:222:章节测验"],"items":[{"key":"cx:111:222:章节测验","name":"章节测验","platform":"chaoxing","extra":{"courseId":"111"}}]}`)))
	if w.Code != 200 {
		t.Fatalf("taskpoint submit failed: %d %s", w.Code, w.Body.String())
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("taskpoint homework task did not run")
	}
}

func TestConfigSaveHotAppliesQueueAndAI(t *testing.T) {
	srv := newTestServer(t)
	_ = srv.config.Set("ai_answer", "enabled", "false")
	ai := platform.NewAiAnswerClient(srv.config, func(string, string) {})
	srv.aiClient = ai
	if ai.Available() {
		t.Fatal("AI should start disabled")
	}
	items := []map[string]string{
		{"section": "plats", "key": "chaoxing_jobs", "value": "3"},
		{"section": "ai_answer", "key": "enabled", "value": "true"},
		{"section": "ai_answer", "key": "endpoint", "value": "http://127.0.0.1:9/v1"},
		{"section": "ai_answer", "key": "model", "value": "hot-reload-model"},
	}
	bodyBytes, _ := json.Marshal(map[string]interface{}{"items": items})
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/config/save", strings.NewReader(string(bodyBytes))))
	if w.Code != 200 {
		t.Fatalf("config save failed: %d %s", w.Code, w.Body.String())
	}
	if got := srv.queue.PlatformConcurrency()["chaoxing"]; got != 3 {
		t.Fatalf("queue platform concurrency hot update=%d want 3", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ai.Available() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !ai.Available() {
		t.Fatal("AI client did not hot reload enabled endpoint/model")
	}
}
