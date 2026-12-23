// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"testing"
	"time"

	"coursehub/internal/core"
)

// 同账号正在刷课时，新提交的学习通作业任务必须同时进入 running，而不是排在 queued。
func TestHomeworkRunsWhileBrushSameAccount(t *testing.T) {
	srv := newTestServer(t)
	// 默认配置 chaoxing_jobs=8，确认平台并发覆盖已生效。
	release := make(chan struct{})
	brushStarted := make(chan struct{})
	hwStarted := make(chan struct{})
	srv.CoursesFn = func(plat, account string, deep bool) ([]core.CourseRow, error) {
		return []core.CourseRow{{Key: "course1", Name: "测试课程"}}, nil
	}
	srv.BrushFn = func(plat, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		close(brushStarted)
		<-release
		return nil
	}
	srv.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		close(hwStarted)
		<-release
		return nil
	}
	brushID, err := srv.submitTask("刷课", map[string]interface{}{
		"action": "brush", "platform": "chaoxing", "account": "wzj", "keys": []string{"course1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-brushStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("brush did not start")
	}
	hwID, err := srv.submitTask("做作业", map[string]interface{}{
		"action": "doHomework", "platform": "chaoxing", "account": "wzj",
		"keys": []interface{}{"cxhw:course1:work1"}, "items": []interface{}{},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-hwStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("homework stayed queued while brush running: brush=%v hw=%v", srv.queue.Get(brushID)["status"], srv.queue.Get(hwID)["status"])
	}
	if st := srv.queue.Get(brushID)["status"]; st != "running" {
		t.Fatalf("brush status=%v want running", st)
	}
	if st := srv.queue.Get(hwID)["status"]; st != "running" {
		t.Fatalf("homework status=%v want running", st)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if srv.queue.Get(brushID)["status"] == "done" && srv.queue.Get(hwID)["status"] == "done" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("tasks did not finish: brush=%v hw=%v", srv.queue.Get(brushID)["status"], srv.queue.Get(hwID)["status"])
}

func TestSleepHomeworkPaceHonorsCancel(t *testing.T) {
	start := time.Now()
	if sleepHomeworkPace(func() bool { return true }, 20) {
		t.Fatal("cancelled pacing should return false")
	}
	if time.Since(start) > 300*time.Millisecond {
		t.Fatal("cancelled pacing slept too long")
	}
}
