package core

import (
	"fmt"
	"testing"
	"time"
)

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(msg)
}

// 全局不再有 4 worker 上限：6 个不同账号的任务应同时进入 running。
func TestTaskQueuePerAccountUnlimitedAcrossAccounts(t *testing.T) {
	q := NewTaskQueue(1)
	releases := make([]chan struct{}, 6)
	tasks := make([]*Task, 6)
	for i := range tasks {
		releases[i] = make(chan struct{})
		release := releases[i]
		tasks[i] = q.Submit(fmt.Sprintf("acc-%d", i), "brush", fmt.Sprintf("acc-%d", i),
			func(t *Task, cb func(string, float64, string)) error {
				<-release
				return nil
			})
	}
	waitFor(t, 2*time.Second, func() bool {
		m := q.Stats()
		return m["running"] == len(tasks)
	}, "不同账号任务未全部并行，共享了全局 worker 上限")
	if got := q.Stats()["queued"]; got != 0 {
		t.Fatalf("不同账号不应排队，queued=%v", got)
	}
	for _, ch := range releases {
		close(ch)
	}
	waitFor(t, 2*time.Second, func() bool {
		for _, task := range tasks {
			if task.status() != "done" {
				return false
			}
		}
		return true
	}, "任务未全部完成")
}

// 同一账号最多同时执行 1 个任务；第二个任务保持 queued，直到前一个任务结束。
func TestTaskQueueSingleAccountSerial(t *testing.T) {
	q := NewTaskQueue(1)
	releaseFirst := make(chan struct{})
	secondStarted := make(chan struct{}, 1)
	releaseOther := make(chan struct{})

	first := q.Submit("first", "brush", "acc-A", func(t *Task, cb func(string, float64, string)) error {
		<-releaseFirst
		return nil
	})
	waitFor(t, 2*time.Second, func() bool { return first.status() == "running" }, "首个账号任务未启动")

	second := q.Submit("second", "brush", "acc-A", func(t *Task, cb func(string, float64, string)) error {
		secondStarted <- struct{}{}
		return nil
	})
	other := q.Submit("other", "brush", "acc-B", func(t *Task, cb func(string, float64, string)) error {
		<-releaseOther
		return nil
	})
	waitFor(t, 2*time.Second, func() bool { return other.status() == "running" }, "其他账号应不受 acc-A 占用影响")

	if second.status() != "queued" {
		t.Fatalf("同账号第二个任务应 queued，实际 %s", second.status())
	}
	st := q.Stats()
	if st["running"] != 2 || st["queued"] != 1 {
		t.Fatalf("并发状态异常：running=%v queued=%v", st["running"], st["queued"])
	}

	close(releaseFirst)
	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("同账号前一个任务结束后，排队任务未启动")
	}
	waitFor(t, 2*time.Second, func() bool { return second.status() == "done" }, "同账号第二个任务未完成")
	close(releaseOther)
	waitFor(t, 2*time.Second, func() bool { return other.status() == "done" }, "其他账号任务未完成")
}
