// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestBankCacheInvalidation 验证题库文件被外部修改后，进程内缓存自动失效。
func TestBankCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	path := filepath.Join(dir, "question-bank.json")
	title := "缓存失效测试题"
	key := "1|" + title
	// 初始写入答案A
	os.WriteFile(path, []byte(`{"`+key+`":"答案A"}`), 0644)
	b := &questionBank{stateDir: dir, root: root, cache: map[string]string{}}
	b.load()
	if got := b.cache[key]; got != "答案A" {
		t.Fatalf("初次加载 = %q", got)
	}
	// 外部修改文件为答案B；显式设置一个不同的 mtime，避免文件系统时间精度导致偶发误判。
	os.WriteFile(path, []byte(`{"`+key+`":"答案B"}`), 0644)
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)
	if !b.stale() {
		t.Fatal("文件修改后应判定为 stale")
	}
	b.refresh()
	if got := b.cache[key]; got != "答案B" {
		t.Fatalf("刷新后 = %q，期望 答案B", got)
	}
}
