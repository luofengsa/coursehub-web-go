// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

// TestConcurrentHttpCookies 并发读写 Http 的 cookie/header。
// 修复前是无锁 map，Go runtime 会抛 fatal: concurrent map read and map write（不可 recover）；
// 修复后应稳定通过。无 cgo 环境跑不了 -race，用压力测试兜底。
func TestConcurrentHttpCookies(t *testing.T) {
	h := NewHttp()
	for i := 0; i < 8; i++ {
		h.SetCookie(fmt.Sprintf("k%d", i), fmt.Sprintf("v%d", i))
		h.SetDefaultHeader(fmt.Sprintf("h%d", i), fmt.Sprintf("v%d", i))
	}
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				h.SetCookie(fmt.Sprintf("c%d_%d", g, i), "v")
				_ = h.Cookie(fmt.Sprintf("k%d", i%8))
				_ = h.CookieHeader()
				_ = h.Cookies() // 必须返回副本
				_ = h.headersSnapshot()
			}
		}(g)
	}
	wg.Wait()
}

// TestConcurrentConfigSave 并发保存配置：修复前逐字段无锁读改写会丢失更新/读到半写。
func TestConcurrentConfigSave(t *testing.T) {
	c := NewConfig(filepath.Join(t.TempDir(), "config.ini"))
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				_ = c.Set("s", fmt.Sprintf("k%d_%d", g, i), "v")
				_ = c.Get("s", fmt.Sprintf("k%d_%d", g, i))
			}
		}(g)
	}
	wg.Wait()
	// 抽查：每个写入的键都应可读回（不丢失更新）。
	for g := 0; g < 8; g++ {
		if got := c.Get("s", fmt.Sprintf("k%d_%d", g, 19)); got != "v" {
			t.Fatalf("key g%d 丢失：got %q", g, got)
		}
	}
}

// TestConcurrentManualBank 并发写题库：修复前 load→改→save 无锁会丢失更新。
func TestConcurrentManualBank(t *testing.T) {
	b := &ManualBank{Path: filepath.Join(t.TempDir(), "answers.json")}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				b.Put(fmt.Sprintf("题%d_%d", g, i), fmt.Sprintf("答案%d", g))
				_ = b.Get(fmt.Sprintf("题%d_%d", g, i))
				_ = b.All()
			}
		}(g)
	}
	wg.Wait()
	for g := 0; g < 8; g++ {
		if got := b.Get(fmt.Sprintf("题%d_%d", g, 19)); got != fmt.Sprintf("答案%d", g) {
			t.Fatalf("题库条目 g%d 丢失：got %q", g, got)
		}
	}
}

// TestConcurrentTaskToMap 并发更新任务进度 + 读取快照：修复前 ToMap 直接返回内部 slice/map 引用，
// json.Marshal 遍历时会与 SetVideo/SetPreview 写并发 → fatal 竞态。
func TestConcurrentTaskToMap(t *testing.T) {
	task := &Task{ID: "T1", Status: "running", done: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			task.SetVideo(VideoProgress{Name: fmt.Sprintf("v%d", i%3), Pct: float64(i % 101)})
			task.SetPreview(map[string]interface{}{"n": i, "nested": map[string]string{"x": "y"}})
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			m := task.ToMap()
			// 模拟 json.Marshal 遍历快照（若 ToMap 返回内部引用，这里会与写入并发）
			_ = fmt.Sprint(m["videos"], m["workPreview"])
		}
	}()
	wg.Wait()
}
