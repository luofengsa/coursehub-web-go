// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCxFlatJobsPrioritizeNormalTaskPointsBeforeWorkID(t *testing.T) {
	preps := []cxPrepChapter{
		{Index: 0, Status: cxPrepJobs, Point: cxPoint{ID: "ch0"}, Jobs: []cxJob{{Type: "workid", Name: "quiz0"}, {Type: "video", Name: "video0"}}},
		{Index: 1, Status: cxPrepJobs, Point: cxPoint{ID: "ch1"}, Jobs: []cxJob{{Type: "workid", Name: "quiz1"}, {Type: "document", Name: "doc1"}, {Type: "video", Name: "video1"}}},
		{Index: 2, Status: cxPrepDone, Point: cxPoint{ID: "ch2"}},
	}
	jobs := buildCxFlatJobs(preps)
	if len(jobs) != 5 {
		t.Fatalf("flat jobs=%d want 5", len(jobs))
	}
	seenWork := false
	normal := 0
	for _, j := range jobs {
		if j.Job.Type == "workid" {
			seenWork = true
			continue
		}
		if seenWork {
			t.Fatalf("normal job scheduled after workid: %+v", jobs)
		}
		normal++
	}
	if normal != 3 {
		t.Fatalf("normal jobs=%d want 3", normal)
	}
}

func TestCxFlatJobPoolRunsAcrossChaptersAndStreamsProgress(t *testing.T) {
	jobs := []cxFlatJob{
		{ChapterIdx: 0, Chapter: cxPoint{ID: "ch0"}, Job: cxJob{Type: "video", Name: "v0"}},
		{ChapterIdx: 0, Chapter: cxPoint{ID: "ch0"}, Job: cxJob{Type: "document", Name: "d0"}},
		{ChapterIdx: 1, Chapter: cxPoint{ID: "ch1"}, Job: cxJob{Type: "video", Name: "v1"}},
		{ChapterIdx: 2, Chapter: cxPoint{ID: "ch2"}, Job: cxJob{Type: "workid", Name: "w2"}},
	}
	var mu sync.Mutex
	var active, peak int32
	started := []string{}
	doneOrder := []int{}
	attempts := map[string]int{}
	results := runCxFlatJobPool(jobs, 2, 3, func(j cxFlatJob) StudyResult {
		n := atomic.AddInt32(&active, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
				break
			}
		}
		mu.Lock()
		started = append(started, j.Job.Name)
		attempts[j.Job.Name]++
		try := attempts[j.Job.Name]
		mu.Unlock()
		time.Sleep(15 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		if j.Job.Name == "v1" && try == 1 {
			return resError // verify per-job retry without rerunning successful chapter jobs
		}
		return resSuccess
	}, func(r cxFlatJobResult) {
		doneOrder = append(doneOrder, r.Job.ChapterIdx)
	})
	if len(results) != 4 || len(doneOrder) != 4 {
		t.Fatalf("results=%d done=%d", len(results), len(doneOrder))
	}
	if peak != 2 {
		t.Fatalf("pool peak=%d want 2", peak)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts["v1"] != 2 {
		t.Fatalf("v1 attempts=%d want 2", attempts["v1"])
	}
	if attempts["v0"] != 1 || attempts["d0"] != 1 || attempts["w2"] != 1 {
		t.Fatalf("successful jobs must not rerun: %v", attempts)
	}
	if len(started) < 2 || started[0] != "v0" || started[1] != "d0" {
		t.Fatalf("worker queue order=%v", started)
	}
}

func TestCxAccountJobSemaphoreSharedAcrossSameAccountInstances(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	a, b := NewChaoxing(dir), NewChaoxing(dir)
	a.SetJobs(3)
	b.SetJobs(3)
	if a.accountJobSemaphore() != b.accountJobSemaphore() {
		t.Fatal("same account instances must share job semaphore")
	}
	if cap(a.accountJobSemaphore()) != 3 {
		t.Fatalf("semaphore cap=%d want 3", cap(a.accountJobSemaphore()))
	}
}

func TestChapterHasNoTasksZeroPoints(t *testing.T) {
	empty := `<li><div class="chapter_item" id="cur1"><a class="catalog_title" title="空章节"></a><div class="catalog_task"><div class="catalog_jindu catalog_tishi120"><span class="catalog_points_yi">0</span></div></div></div></li>`
	if !chapterHasNoTasks(empty) {
		t.Fatal("zero-point chapter should be detected as no tasks")
	}
	pending := `<li><div class="chapter_item" id="cur2"><div class="catalog_task"><span class="catalog_points_yi">2</span><b class="bntHoverTips">2个待完成任务点</b></div></div></li>`
	if chapterHasNoTasks(pending) || chapterFinished(pending) {
		t.Fatal("pending chapter must not be treated as no-task/completed")
	}
	done := `<li><div class="chapter_item" id="cur3"><div class="catalog_task"><span class="catalog_points_yi">2</span><b class="bntHoverTips">已完成</b></div></div></li>`
	if chapterHasNoTasks(done) || !chapterFinished(done) {
		t.Fatal("completed chapter recognition broken")
	}
}
