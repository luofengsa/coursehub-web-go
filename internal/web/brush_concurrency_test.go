// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"coursehub/internal/core"
)

// TestBrushJobsReadsConfig 验证设置页的线程数配置真正被读取（不再写死 4/5）。
func TestBrushJobsReadsConfig(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "web-data")
	_ = os.MkdirAll(dataDir, 0755)
	ini := "[plats]\nchaoxing_jobs = 8\nzhs_jobs = 6\nicve_jobs = 3\n"
	_ = os.WriteFile(filepath.Join(dataDir, "config.ini"), []byte(ini), 0644)
	s := NewServer(dir)
	t.Cleanup(func() { s.queue.Close() })
	cases := map[string]int{"chaoxing": 8, "zhs": 6, "icve": 3, "unknown": 8} // 未知平台默认用 chaoxing_jobs
	for plat, want := range cases {
		if got := s.brushJobs(plat); got != want {
			t.Errorf("brushJobs(%q) = %d, want %d", plat, got, want)
		}
	}
	// 越界钳制
	_ = os.WriteFile(filepath.Join(dataDir, "config.ini"), []byte("[plats]\nchaoxing_jobs = 99\n"), 0644)
	s2 := NewServer(dir)
	t.Cleanup(func() { s2.queue.Close() })
	if got := s2.brushJobs("chaoxing"); got != 32 {
		t.Errorf("clamp high: got %d, want 32", got)
	}
}

// TestRunTaskBrushCoursesConcurrent 验证刷课按配置并发处理多门课（峰值并发 == jobs）。
func TestRunTaskBrushCoursesConcurrent(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "web-data")
	_ = os.MkdirAll(dataDir, 0755)
	_ = os.WriteFile(filepath.Join(dataDir, "config.ini"), []byte("[plats]\nchaoxing_jobs = 4\n"), 0644)
	s := NewServer(dir)
	t.Cleanup(func() { s.queue.Close() })
	const wantJobs = 4
	const courseCount = 12

	rows := make([]core.CourseRow, courseCount)
	for i := range rows {
		rows[i] = core.CourseRow{Platform: "chaoxing", Key: fmt.Sprintf("c%d", i), Name: fmt.Sprintf("课%d", i)}
	}
	s.CoursesFn = func(plat, acc string, deep bool) ([]core.CourseRow, error) { return rows, nil }

	var cur, peak int32
	s.BrushFn = func(plat, acc string, rs []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		c := atomic.AddInt32(&cur, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if c <= p || atomic.CompareAndSwapInt32(&peak, p, c) {
				break
			}
		}
		time.Sleep(60 * time.Millisecond) // 制造并发窗口
		cb(rs[0].Name, 100, "done")
		atomic.AddInt32(&cur, -1)
		return nil
	}

	d := map[string]interface{}{"platform": "chaoxing", "keys": []interface{}{}}
	realTask := s.queue.Submit("t", "brush", "", func(t *core.Task, cb func(string, float64, string)) error {
		return s.runTask(t, "brush", d, cb)
	})
	// 等任务完成
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := realTask.ToMap()["status"]
		if st == "done" || st == "failed" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	got := atomic.LoadInt32(&peak)
	if int(got) != wantJobs {
		t.Fatalf("并发峰值 = %d, want %d（配置线程数未生效）", got, wantJobs)
	}
}
