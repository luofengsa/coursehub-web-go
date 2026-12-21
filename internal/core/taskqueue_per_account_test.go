package core

import (
	"fmt"
	"path/filepath"
	"sync"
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

// 同一账号的不同平台走不同调度通道：互不阻塞；同一通道内仍按并发上限串行。
func TestTaskQueueLanesIsolatePlatforms(t *testing.T) {
	q := NewTaskQueue(1)
	releaseA := make(chan struct{})
	releaseB := make(chan struct{})
	a := q.SubmitInLane("cx", "brush", "acc-A", "acc-A|chaoxing", func(t *Task, cb func(string, float64, string)) error {
		<-releaseA
		return nil
	})
	b := q.SubmitInLane("zhs", "brush", "acc-A", "acc-A|zhs", func(t *Task, cb func(string, float64, string)) error {
		<-releaseB
		return nil
	})
	a2 := q.SubmitInLane("cx2", "brush", "acc-A", "acc-A|chaoxing", func(t *Task, cb func(string, float64, string)) error {
		return nil
	})
	waitFor(t, 2*time.Second, func() bool {
		return a.status() == "running" && b.status() == "running"
	}, "同账号不同平台应同时运行")
	if a2.status() != "queued" {
		t.Fatalf("同账号同平台第二个任务应 queued，实际 %s", a2.status())
	}
	close(releaseA)
	close(releaseB)
	waitFor(t, 2*time.Second, func() bool {
		return a.status() == "done" && b.status() == "done" && a2.status() == "done"
	}, "通道任务未全部完成")
}

// 重启恢复出来的 queued/resumable 任务可以被取消（不能因 done 已关闭而 panic），且取消后不再被 Resume。
func TestRestoredResumableTaskCanBeCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	q1 := NewTaskQueueWithPersist(1, path)
	release := make(chan struct{})
	task := q1.Submit("running", "brush", "acc-A", func(t *Task, cb func(string, float64, string)) error {
		<-release
		return nil
	})
	task.SetPayload(map[string]interface{}{"action": "brush", "account": "acc-A"})
	waitFor(t, 2*time.Second, func() bool { return task.status() == "running" }, "任务未启动")
	q1.Close()

	q2 := NewTaskQueueWithPersist(1, path)
	defer q2.Close()
	close(release)
	if got := q2.Get(task.ID); got == nil || got["status"] != "queued" || got["resumable"] != true {
		t.Fatalf("重启后应为 queued+resumable，实际 %#v", got)
	}
	if !q2.Cancel(task.ID) {
		t.Fatal("恢复出来的 queued 任务应可取消")
	}
	if got := q2.Get(task.ID); got["status"] != "cancelled" {
		t.Fatalf("取消后应为 cancelled，实际 %v", got["status"])
	}
	if n := q2.Resume(func(tt *Task, payload map[string]interface{}, cb func(string, float64, string)) error {
		t.Error("已取消的恢复任务不应被 Resume 执行")
		return nil
	}); n != 0 {
		t.Fatalf("Resume 应忽略已取消任务，实际恢复 %d", n)
	}
}

// 重启恢复后同通道任务仍按创建顺序/序号 FIFO 入队，不受 sync.Map 遍历随机顺序影响。
func TestResumePreservesOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.json")
	q1 := NewTaskQueueWithPersist(1, path)
	block := make(chan struct{})
	ids := []string{}
	for i := 0; i < 3; i++ {
		id := ""
		task := q1.SubmitInLane(fmt.Sprintf("t%d", i), "brush", "acc", "acc|plat", func(tt *Task, cb func(string, float64, string)) error {
			<-block
			return nil
		})
		task.SetPayload(map[string]interface{}{"action": "brush", "account": "acc"})
		id = task.ID
		ids = append(ids, id)
	}
	waitFor(t, 2*time.Second, func() bool { return q1.Get(ids[0])["status"] == "running" }, "首个任务未启动")
	q1.Close()
	close(block)

	q2 := NewTaskQueueWithPersist(1, path)
	defer q2.Close()
	var mu sync.Mutex
	order := []string{}
	firstStarted := make(chan struct{})
	allDone := make(chan struct{})
	release := make(chan struct{})
	n := q2.Resume(func(tt *Task, payload map[string]interface{}, cb func(string, float64, string)) error {
		mu.Lock()
		order = append(order, tt.ID)
		count := len(order)
		mu.Unlock()
		if count == 1 {
			close(firstStarted)
			<-release
		}
		if count == 3 {
			close(allDone)
		}
		return nil
	})
	if n != 3 {
		t.Fatalf("Resume 应恢复 3 个任务，实际 %d", n)
	}
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("恢复后的首个任务未启动")
	}
	close(release)
	select {
	case <-allDone:
	case <-time.After(2 * time.Second):
		t.Fatal("恢复后的任务未全部完成")
	}
	mu.Lock()
	defer mu.Unlock()
	for i := range ids {
		if order[i] != ids[i] {
			t.Fatalf("恢复执行顺序应为 %v，实际 %v", ids, order)
		}
	}
}
