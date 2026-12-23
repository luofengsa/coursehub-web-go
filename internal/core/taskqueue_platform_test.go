// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"testing"
	"time"
)

func waitTaskCondition(t *testing.T, timeout time.Duration, fn func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", msg)
}

func countTaskStatus(q *TaskQueue, lane, status string) int {
	n := 0
	for _, it := range q.List("") {
		if JStr(it, "lane") == lane && JStr(it, "status") == status {
			n++
		}
	}
	return n
}

func TestTaskQueuePlatformConcurrencyOverridesSinglePlatformLane(t *testing.T) {
	q := NewTaskQueue(1)
	q.SetPlatformConcurrency("chaoxing", 3)
	started := make(chan string, 8)
	release := make(chan struct{}, 8)
	submit := func(lane, name string) string {
		for i := 0; i < 4; i++ {
			task := q.SubmitInLane(name, "brush", "acc", lane, func(t *Task, cb func(string, float64, string)) error {
				started <- t.ID
				<-release
				return nil
			})
			if task != nil {
				return task.ID
			}
		}
		return ""
	}
	for i := 0; i < 4; i++ {
		if id := submit("acc|chaoxing", "cx"); id == "" {
			t.Fatalf("submit cx failed")
		}
	}
	got := []string{}
	for len(got) < 3 {
		select {
		case id := <-started:
			got = append(got, id)
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d chaoxing tasks started, want 3", len(got))
		}
	}
	if c := countTaskStatus(q, "acc|chaoxing", "running"); c != 3 {
		t.Fatalf("chaoxing running=%d want 3", c)
	}
	if c := countTaskStatus(q, "acc|chaoxing", "queued"); c != 1 {
		t.Fatalf("chaoxing queued=%d want 1", c)
	}
	release <- struct{}{}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("fourth chaoxing task did not start after slot freed")
	}
	for i := 0; i < 3; i++ {
		release <- struct{}{}
	}
	waitTaskCondition(t, 2*time.Second, func() bool {
		return countTaskStatus(q, "acc|chaoxing", "running") == 0 && countTaskStatus(q, "acc|chaoxing", "queued") == 0
	}, "chaoxing tasks finish")
	if c := countTaskStatus(q, "acc|chaoxing", "done"); c != 4 {
		t.Fatalf("chaoxing done=%d want 4", c)
	}
}

func TestTaskQueuePlatformConcurrencyLeavesOtherPlatformsSerial(t *testing.T) {
	q := NewTaskQueue(1)
	q.SetPlatformConcurrency("chaoxing", 4)
	started := make(chan string, 4)
	release := make(chan struct{}, 4)
	for i := 0; i < 2; i++ {
		q.SubmitInLane("zhs", "brush", "acc", "acc|zhs", func(t *Task, cb func(string, float64, string)) error {
			started <- t.ID
			<-release
			return nil
		})
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first zhs task did not start")
	}
	time.Sleep(60 * time.Millisecond)
	if c := countTaskStatus(q, "acc|zhs", "running"); c != 1 || countTaskStatus(q, "acc|zhs", "queued") != 1 {
		t.Fatalf("zhs should remain serial: running=%d", c)
	}
	select {
	case id := <-started:
		t.Fatalf("unexpected second zhs task started: %s", id)
	default:
	}
	release <- struct{}{}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("second zhs task did not start after first done")
	}
	release <- struct{}{}
	waitTaskCondition(t, 2*time.Second, func() bool {
		return countTaskStatus(q, "acc|zhs", "done") == 2
	}, "zhs tasks finish")
}
