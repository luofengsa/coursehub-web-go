// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"os"
	"testing"
)

// TestAiBankPutGet 验证 AI 题库落盘与命中：题干归一化后再匹配，空答案不写入。
func TestAiBankPutGet(t *testing.T) {
	b := NewAiBank(t.TempDir())
	if got := b.Get("什么是人工智能？"); got != "" {
		t.Fatalf("初始应为空，实际 %q", got)
	}
	b.Put("什么是人工智能？", "计算机科学的一个分支")
	// 归一化命中：标点/空白差异应仍能命中。
	if got := b.Get("什么是人工智能?"); got != "计算机科学的一个分支" {
		t.Fatalf("AI 题库未命中：%q", got)
	}
	// 空答案不写入。
	b.Put("空答案题", "   ")
	if got := b.Get("空答案题"); got != "" {
		t.Fatalf("空答案不应写入，实际 %q", got)
	}
	// 确认落盘文件存在且是 JSON。
	if _, err := os.Stat(b.Path); err != nil {
		t.Fatalf("AI 题库未落盘：%v", err)
	}
	raw, _ := os.ReadFile(b.Path)
	if len(raw) == 0 || string(raw[:1]) != "{" {
		t.Fatalf("AI 题库格式错误：%s", string(raw))
	}
}
