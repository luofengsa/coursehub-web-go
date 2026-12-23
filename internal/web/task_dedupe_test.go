// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"testing"
	"time"

	"coursehub/internal/core"
)

func brushPayload(account, platform string, keys ...string) map[string]interface{} {
	arr := make([]interface{}, len(keys))
	for i, k := range keys {
		arr[i] = k
	}
	return map[string]interface{}{
		"action": "brush", "name": "刷课测试", "platform": platform,
		"account": account, "keys": arr,
	}
}

// 重复提交同一账号同平台、课程键重叠的任务时复用已有任务，不再堆积重复 queued。
func TestSubmitTaskDeduplicatesOverlap(t *testing.T) {
	srv := newTestServer(t)
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	srv.CoursesFn = func(platform, account string, deep bool) ([]core.CourseRow, error) {
		started <- struct{}{}
		<-release
		return nil, nil
	}
	srv.BrushFn = func(platform, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		return nil
	}
	id1, err := srv.submitTask("刷课 k1", brushPayload("acc1", "chaoxing", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("首个任务未启动")
	}
	// 完全相同键：复用
	if id2, _ := srv.submitTask("刷课 k1 重复", brushPayload("acc1", "chaoxing", "k1")); id2 != id1 {
		t.Fatalf("重复任务应复用 %s，实际新 id=%s", id1, id2)
	}
	// 包含已有键（批次重叠）：复用
	if id3, _ := srv.submitTask("刷课 k1+k2", brushPayload("acc1", "chaoxing", "k1", "k2")); id3 != id1 {
		t.Fatalf("重叠任务应复用 %s，实际新 id=%s", id1, id3)
	}
	// 不同课程键：允许排队
	id4, _ := srv.submitTask("刷课 k3", brushPayload("acc1", "chaoxing", "k3"))
	if id4 == id1 {
		t.Fatal("不同课程键不应被当作重复任务")
	}
	// 同账号不同平台：走独立通道，立即运行（不被 chaoxing 长任务挡住）
	if _, err := srv.submitTask("刷课 zhs", brushPayload("acc1", "zhs", "z1")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("同账号不同平台的任务应同时启动")
	}
	active := 0
	for _, it := range srv.queue.List("") {
		if st := core.JStr(it, "status"); st == "queued" || st == "running" {
			active++
		}
	}
	if active != 3 {
		t.Fatalf("活跃任务应为 3（chaoxing 运行、chaoxing k3 排队、zhs 运行），实际 %d", active)
	}
	close(release)
}

// 重启恢复前应清理重复排队任务、补齐旧任务的平台通道。
func TestPrepareQueuedTasksCleansDuplicatesAndSetsLane(t *testing.T) {
	srv := newTestServer(t)
	// 该测试验证旧版单通道串行恢复；临时期望学习通串行，避免第二个课程任务直接进入 running。
	srv.queue.SetPlatformConcurrency("chaoxing", 1)
	release := make(chan struct{})
	fn := func(t *core.Task, cb func(string, float64, string)) error {
		<-release
		return nil
	}
	mk := func(name, platform, key string) *core.Task {
		task := srv.queue.SubmitInLane(name, "brush", "acc1", taskLaneKey("acc1", platform), fn)
		task.SetPayload(brushPayload("acc1", platform, key))
		return task
	}
	running := mk("批量", "chaoxing", "k1")
	dup := mk("重复", "chaoxing", "k1")
	unique := mk("不同课", "chaoxing", "k2")
	otherPlat := mk("知到", "zhs", "z1")
	// 模拟旧版本持久化没有 lane，且 unique 尚未入队/在排队：清空 lane。
	srv.queue.SetLane(dup.ID, "")
	srv.queue.SetLane(unique.ID, "")
	waitDeadline := time.Now().Add(2 * time.Second)
	for srv.queue.Get(running.ID)["status"] != "running" {
		if time.Now().After(waitDeadline) {
			t.Fatal("首个任务未运行")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for srv.queue.Get(otherPlat.ID)["status"] != "running" {
		if time.Now().After(waitDeadline) {
			t.Fatal("其他平台任务未并行运行")
		}
		time.Sleep(5 * time.Millisecond)
	}
	canceled := srv.prepareQueuedTasks()
	if canceled != 1 {
		t.Fatalf("应清理 1 个重复排队任务，实际 %d", canceled)
	}
	if got := srv.queue.Get(dup.ID)["status"]; got != "cancelled" {
		t.Fatalf("重复任务应被取消，实际 %v", got)
	}
	if got := srv.queue.Get(unique.ID); got["lane"] != "acc1|chaoxing" {
		t.Fatalf("旧任务 lane 未按平台补齐：%v", got["lane"])
	}
	if got := srv.queue.Get(otherPlat.ID)["status"]; got != "running" {
		t.Fatalf("不同平台任务不应受影响，实际 %v", got)
	}
	close(release)
}
