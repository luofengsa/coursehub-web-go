// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 多章节必须按配置的线程数并行调度，而不是一章跑完才开下一章。
func TestRunCxChapterPoolUsesConfiguredWorkers(t *testing.T) {
	pending := make([]cxPoint, 8)
	for i := range pending {
		pending[i] = cxPoint{ID: string(rune('A' + i)), Title: "章节"}
	}
	var active, peak int32
	results := runCxChapterPool(pending, 4, 3, func(p cxPoint) StudyResult {
		n := atomic.AddInt32(&active, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		return resSuccess
	})
	if len(results) != 8 {
		t.Fatalf("results=%d want 8", len(results))
	}
	if peak != 4 {
		t.Fatalf("章节并发峰值=%d want 4（配置 4 线程应真正跑满）", peak)
	}
	for _, r := range results {
		if r.Result != resSuccess || r.Attempts != 1 {
			t.Fatalf("bad result: %+v", r)
		}
	}
}

// 失败章节在 worker 内按 maxTries 重试，禁止章节不再重试。
func TestRunCxChapterPoolRetriesAndForbidden(t *testing.T) {
	pending := []cxPoint{{ID: "retry"}, {ID: "forbidden"}}
	var mu sync.Mutex
	calls := map[string]int{}
	results := runCxChapterPool(pending, 2, 3, func(p cxPoint) StudyResult {
		mu.Lock()
		calls[p.ID]++
		n := calls[p.ID]
		mu.Unlock()
		if p.ID == "forbidden" {
			return resForbidden
		}
		if n < 3 {
			return resError
		}
		return resSuccess
	})
	byID := map[string]cxChapterResult{}
	for _, r := range results {
		byID[r.Point.ID] = r
	}
	if r := byID["retry"]; r.Result != resSuccess || r.Attempts != 3 {
		t.Fatalf("retry result=%+v", r)
	}
	if r := byID["forbidden"]; r.Result != resForbidden || r.Attempts != 1 {
		t.Fatalf("forbidden result=%+v", r)
	}
}

// 共享任务点信号量保证多章节的总任务点并发不超过 chapterJobs。
func TestSharedJobSemaphoreCapsGlobalConcurrency(t *testing.T) {
	pending := make([]cxPoint, 6)
	for i := range pending {
		pending[i] = cxPoint{ID: string(rune('a' + i))}
	}
	sem := make(chan struct{}, 4)
	var active, peak int32
	results := runCxChapterPool(pending, 4, 1, func(p cxPoint) StudyResult {
		// 模拟每章有 4 个任务点，均使用共享 sem 限流。
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				n := atomic.AddInt32(&active, 1)
				for {
					old := atomic.LoadInt32(&peak)
					if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
				atomic.AddInt32(&active, -1)
			}()
		}
		wg.Wait()
		return resSuccess
	})
	if len(results) != len(pending) {
		t.Fatalf("results=%d", len(results))
	}
	if peak > 4 {
		t.Fatalf("全局任务点并发峰值=%d 超过 4", peak)
	}
	if peak < 2 {
		t.Fatalf("全局任务点并发峰值=%d 未利用多线程", peak)
	}
}
