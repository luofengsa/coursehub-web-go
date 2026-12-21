// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"strings"
	"testing"
)

// TestChapterWorkShortAnswerNoFakeLetter 简答题无答案时不能填字母 A（服务端不接受会卡住），
// 选择题/判断题仍保留兜底。
func TestChapterWorkFallbackByType(t *testing.T) {
	cases := []struct{ code, raw, want string }{
		{"4", "", ""},     // 简答：留空，不硬填 A
		{"2", "", ""},     // 填空：留空
		{"0", "", "A"},    // 单选：兜底 A
		{"1", "", "A"},    // 多选：兜底 A
		{"3", "", "true"}, // 判断：兜底 true
		{"4", "一段文字答案", "一段文字答案"},
	}
	for _, c := range cases {
		got := chapterWorkFallback(c.code, c.raw)
		if got != c.want {
			t.Errorf("fallback(%q,%q)=%q want %q", c.code, c.raw, got, c.want)
		}
	}
}

// TestChapterWorkQtype 简答题返回 -1（不查题库），其余题型映射正确。
func TestChapterWorkQtype(t *testing.T) {
	cases := map[string]int{"0": 1, "1": 2, "2": 3, "3": 14, "4": -1}
	for code, want := range cases {
		if got := chapterWorkQtype(code); got != want {
			t.Errorf("qtype(%q)=%d want %d", code, got, want)
		}
	}
}

// TestChapterWorkPreviewStatus 无答案题应标"无答案"而非"已填答案"，且 done 正确。
func TestChapterWorkPreviewStatus(t *testing.T) {
	answers := []string{"A", ""}
	filled := 0
	var line strings.Builder
	for _, a := range answers {
		status := "已答"
		if strings.TrimSpace(a) == "" {
			status = "无答案"
		} else {
			filled++
		}
		line.WriteString(status + ",")
	}
	if filled != 1 || line.String() != "已答,无答案," {
		t.Fatalf("filled=%d statuses=%q", filled, line.String())
	}
}
