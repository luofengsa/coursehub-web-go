// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"os"
	"strings"
	"testing"
)

// TestParseHwQuestionsRealDump 用真实答题页 HTML 验证解析：26 道单选题、题干/选项/题型正确。
func TestNormalizeWorkAnswer(t *testing.T) {
	cases := []struct{ code, in, want string }{
		{"3", "对", "true"}, {"3", "正确", "true"}, {"3", "true", "true"},
		{"3", "错", "false"}, {"3", "错误", "false"}, {"3", "false", "false"},
		{"3", "正确答案是错误", "false"}, {"3", "无法判断", ""},
		{"3", "√", "true"}, {"3", "×", "false"}, {"3", "1", "true"}, {"3", "0", "false"},
		{"3", "t", "true"}, {"3", "f", "false"}, {"3", "yes", "true"}, {"3", "no", "false"},
		{"0", "A", "A"}, {"0", "选B", "B"}, {"1", "答案：B,A", "AB"}, {"1", "A,A,C", "AC"},
		{"4", "一段文字答案", "一段文字答案"},
	}
	for _, c := range cases {
		if got := normalizeWorkAnswer(c.code, c.in); got != c.want {
			t.Errorf("normalizeWorkAnswer(%q,%q)=%q want %q", c.code, c.in, got, c.want)
		}
	}
}

func TestParseHwQuestionsRealDump(t *testing.T) {
	b, err := os.ReadFile("hw_task_dump.html")
	if err != nil {
		t.Skip("无 hw_task_dump.html（真实抓取样本），跳过")
	}
	qs := parseHwQuestions(string(b))
	if len(qs) != 26 {
		t.Fatalf("题目数 = %d, want 26", len(qs))
	}
	q := qs[0]
	if q.id != "405981917" {
		t.Fatalf("第一题 id = %q", q.id)
	}
	if q.code != "0" {
		t.Fatalf("第一题题型 = %q, want 0(单选)", q.code)
	}
	if !strings.Contains(q.title, "自然语言处理") {
		t.Fatalf("题干解析错误：%q", q.title)
	}
	if len(q.opts) != 4 {
		t.Fatalf("选项数 = %d, want 4: %v", len(q.opts), q.opts)
	}
	got := normalizeHwAnswer(q, "感知智能")
	if got != "A" {
		t.Fatalf("选项文本归一 = %q, want A（opts=%v）", got, q.opts)
	}
	got = normalizeHwAnswer(q, "B")
	if got != "B" {
		t.Fatalf("选项字母归一 = %q, want B", got)
	}
}
