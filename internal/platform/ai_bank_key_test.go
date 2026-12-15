// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import "testing"

// TestAIBankKey 验证 AI 题库 key 用规范化题干（同一题唯一，不因选项不同重复存储）。
func TestAIBankKey(t *testing.T) {
	title := "哪个阶段需要人生规划？"
	opts := []string{"大学以前", "大学期间", "人生的任一阶段", "工作以后"}
	key := aiBankKey(title, opts)
	// 规范化题干：去掉标点疑问号
	want := aiBankKey(title, nil)
	if key != want {
		t.Fatalf("同题不同选项应生成相同 key：%q vs %q", key, want)
	}
	if key == "" {
		t.Fatal("key 不应为空")
	}
	// 不同题 key 不同
	other := aiBankKey("完全不同的另一道题？", opts)
	if key == other {
		t.Fatal("不同题应有不同 key")
	}
}
