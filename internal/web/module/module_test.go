// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestCacheStoreReadWrite 验证课程/作业缓存读写链路（无 TTL、文件存在即有效）。
func TestCacheStoreReadWrite(t *testing.T) {
	dir := t.TempDir()
	cs := NewCacheStore(filepath.Join(dir, "profiles"))
	rows := []map[string]interface{}{
		{"platform": "chaoxing", "key": "c1", "name": "课1", "total": 10, "done": 5},
	}
	cs.Write("default", "courses_cache.json", rows)
	got := cs.Read("default", "courses_cache.json")
	if len(got) != 1 || got[0]["key"] != "c1" {
		t.Fatalf("缓存读写失败：%v", got)
	}
	// 文件确实落盘
	if _, err := os.Stat(filepath.Join(dir, "profiles", "default", "state", "courses_cache.json")); err != nil {
		t.Fatalf("缓存文件未落盘：%v", err)
	}
	// 非法 slug 不写
	cs.Write("..", "courses_cache.json", rows)
	if len(cs.Read("..", "courses_cache.json")) != 0 {
		t.Fatal("非法 slug 不应读写缓存")
	}
}

// TestProxyPoolCRUD 验证代理池增删导入/策略/统计链路。
func TestProxyPoolCRUD(t *testing.T) {
	p := NewProxyPool(filepath.Join(t.TempDir(), "proxies.json"))
	if !p.Add("1.2.3.4:8080") {
		t.Fatal("add failed")
	}
	if p.Add("1.2.3.4:8080") {
		t.Fatal("重复 add 应失败")
	}
	if n := p.ImportBatch("5.6.7.8:3128\n9.9.9.9:80"); n != 2 {
		t.Fatalf("import added=%d want 2", n)
	}
	st := p.Stats()
	if st["total"] != 3 {
		t.Fatalf("stats=%v", st)
	}
	p.SetStrategy("least-used")
	if p.Strategy() != "least-used" {
		t.Fatal("strategy 未生效")
	}
	if !p.Remove("1.2.3.4:8080") || len(p.List()) != 2 {
		t.Fatal("remove failed")
	}
	// 重启后持久化
	p2 := NewProxyPool(filepath.Join(filepath.Dir(p.file), "proxies.json"))
	if p2.Strategy() != "least-used" || len(p2.List()) != 2 {
		t.Fatalf("持久化失败：%v %v", p2.Strategy(), p2.List())
	}
}

// TestSchedulerMatch 验证计划任务三种调度表达式匹配（daily/weekly/interval）。
func TestSchedulerMatch(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 30, 10, 0, time.UTC) // 2026-12-14 是周一 09:30:10
	if !matchRule("daily", "09:30", "09:30", now) {
		t.Fatal("daily 不匹配")
	}
	if matchRule("daily", "09:31", "09:30", now) {
		t.Fatal("daily 不应匹配")
	}
	if !matchRule("weekly", "MON@09:30", "09:30", now) {
		t.Fatal("weekly 不匹配")
	}
	if !matchRule("interval", "5", "09:30", now) { // 分钟 30 % 5 == 0
		t.Fatal("interval 不匹配")
	}
	if matchRule("interval", "7", "09:30", now) { // 30 % 7 != 0
		t.Fatal("interval 不应匹配")
	}
}
