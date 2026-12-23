// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitTaskStatus(t *testing.T, q *TaskQueue, id, want string) map[string]interface{} {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if m := q.Get(id); m != nil && m["status"] == want {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %s did not reach %s: %#v", id, want, q.Get(id))
	return nil
}

func TestTaskLogsRetainedRunningFinishedAndPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	q := NewTaskQueueWithPersist(1, path)
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		q.Close()
	})
	task := q.Submit("刷课 测试课程", "brush", "acc", func(_ *Task, cb func(string, float64, string)) error {
		cb("课程A", 50, "第一章 · 章节检测 ✓")
		close(started)
		<-release
		return nil
	})
	<-started
	waitTaskStatus(t, q, task.ID, "running")

	// 运行中就能查到详细日志。
	runningLogs, ok := q.Logs(task.ID)
	if !ok || len(runningLogs) < 3 {
		t.Fatalf("running logs=%d ok=%v: %+v", len(runningLogs), ok, runningLogs)
	}
	joined := ""
	for _, l := range runningLogs {
		joined += l.Message + "\n"
	}
	for _, want := range []string{"任务已提交，等待执行", "开始执行任务", "课程A", "章节检测 ✓"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("running logs missing %q: %s", want, joined)
		}
	}
	// 运行中快照含 logCount 与可落盘 logs。
	if got := q.Get(task.ID)["logCount"]; got == nil || int(got.(int)) < 3 {
		t.Fatalf("logCount=%v", got)
	}
	if _, has := q.Get(task.ID)["logs"]; has {
		t.Fatal("任务列表快照不应携带完整日志，避免 /api/tasks 过大")
	}

	close(release)
	waitTaskStatus(t, q, task.ID, "done")
	finishedLogs, ok := q.Logs(task.ID)
	if !ok || len(finishedLogs) < len(runningLogs)+1 {
		t.Fatalf("finished logs=%d running=%d", len(finishedLogs), len(runningLogs))
	}
	last := finishedLogs[len(finishedLogs)-1]
	if last.Level != "ok" || !strings.Contains(last.Message, "任务执行完成") {
		t.Fatalf("completion log=%+v", last)
	}
	// 落盘后重启仍保留完整日志。
	q.flush()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "章节检测 ✓") || !strings.Contains(string(raw), "任务执行完成") {
		t.Fatalf("tasks.json missing detailed logs: %s", string(raw))
	}
	var arr []map[string]interface{}
	if err := json.Unmarshal(raw, &arr); err != nil || len(arr) != 1 {
		t.Fatalf("persisted tasks parse: err=%v len=%d", err, len(arr))
	}
	q2 := NewTaskQueueWithPersist(1, path)
	t.Cleanup(q2.Close)
	reloaded, ok := q2.Logs(task.ID)
	if !ok || len(reloaded) != len(finishedLogs) {
		t.Fatalf("reloaded logs=%d want=%d ok=%v", len(reloaded), len(finishedLogs), ok)
	}
}

func TestTaskLogsDeleteSingleTaskOnly(t *testing.T) {
	q := NewTaskQueue(1)
	t.Cleanup(q.Close)
	a := q.Submit("任务A", "brush", "acc", func(_ *Task, cb func(string, float64, string)) error {
		cb("A课程", 100, "完成")
		return nil
	})
	b := q.Submit("任务B", "doHomework", "acc", func(_ *Task, cb func(string, float64, string)) error {
		cb("B作业", 100, "提交成功")
		return nil
	})
	waitTaskStatus(t, q, a.ID, "done")
	waitTaskStatus(t, q, b.ID, "done")
	if ok, msg := q.Delete(a.ID); !ok {
		t.Fatalf("delete done task failed: %s", msg)
	}
	if _, ok := q.Logs(a.ID); ok || q.Get(a.ID) != nil {
		t.Fatal("deleted task log/record still accessible")
	}
	if _, ok := q.Logs(b.ID); !ok {
		t.Fatal("deleting one task removed another task's logs")
	}
	if ok, _ := q.Delete("missing-id"); ok {
		t.Fatal("deleting missing task should fail")
	}
}

func TestTaskLogTrimAndAtomicSnapshot(t *testing.T) {
	q := NewTaskQueue(1)
	t.Cleanup(q.Close)
	task := q.Submit("日志上限", "brush", "acc", func(_ *Task, cb func(string, float64, string)) error {
		cb("课程", 100, "完成")
		return nil
	})
	waitTaskStatus(t, q, task.ID, "done")
	for i := 0; i <= maxTaskLogs+5; i++ {
		task.AddLog("info", fmt.Sprintf("log-%d", i), i%101)
	}
	logs, ok := q.Logs(task.ID)
	if !ok || len(logs) == 0 || len(logs) > maxTaskLogs {
		t.Fatalf("trimmed logs=%d ok=%v", len(logs), ok)
	}
	if logs[len(logs)-1].Message != fmt.Sprintf("log-%d", maxTaskLogs+5) {
		t.Fatalf("newest log lost: %+v", logs[len(logs)-1])
	}
	if logs[0].Message == "log-0" {
		t.Fatal("oldest logs should be dropped after cap")
	}
	m, snapLogs, ok := q.GetWithLogs(task.ID)
	if !ok || len(snapLogs) != len(logs) || m["logCount"] != len(logs) {
		t.Fatalf("atomic snapshot mismatch: ok=%v logs=%d want=%d count=%v", ok, len(snapLogs), len(logs), m["logCount"])
	}
}

func TestDeleteCancelledTaskDoesNotGhostTerminal(t *testing.T) {
	q := NewTaskQueue(1)
	t.Cleanup(q.Close)
	started := make(chan struct{})
	release := make(chan struct{})
	task := q.Submit("取消后删除", "brush", "acc", func(_ *Task, _ func(string, float64, string)) error {
		close(started)
		<-release
		return nil
	})
	<-started
	if !q.Cancel(task.ID) {
		t.Fatal("cancel active task failed")
	}
	if ok, msg := q.Delete(task.ID); !ok {
		t.Fatalf("delete cancelled task failed: %s", msg)
	}
	close(release)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		q.terminalMu.Lock()
		_, ghost := q.terminalSet[task.ID]
		q.terminalMu.Unlock()
		if !ghost {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("deleted task ID was re-added to terminal list by exiting goroutine")
}

func TestSubmitPayloadAvailableBeforeTaskStarts(t *testing.T) {
	q := NewTaskQueue(1)
	t.Cleanup(q.Close)
	payload := map[string]interface{}{"action": "brush", "account": "acc", "keys": []interface{}{"k1"}}
	started := make(chan interface{}, 1)
	task := q.SubmitInLaneWithPayload("参数时序", "brush", "acc", "acc|zhs", payload,
		func(rt *Task, _ func(string, float64, string)) error {
			started <- rt.Payload["action"]
			// 调用方后续修改原 map 不应影响任务快照。
			payload["action"] = "mutated"
			return nil
		})
	select {
	case got := <-started:
		if got != "brush" {
			t.Fatalf("start payload action=%v want brush", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("task did not start")
	}
	waitTaskStatus(t, q, task.ID, "done")
	m, logs, ok := q.GetWithLogs(task.ID)
	pm, _ := m["payload"].(map[string]interface{})
	if !ok || len(logs) == 0 || pm == nil || pm["action"] != "brush" {
		t.Fatalf("snapshot missing payload/logs: %v", m)
	}
}
