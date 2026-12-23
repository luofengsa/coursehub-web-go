// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"testing"

	"coursehub/internal/core"
)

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

func TestPreparedCourseHomeworkPreviewAndSkipped(t *testing.T) {
	skip := &PreparedCourseHomework{status: "skipped", skipMsg: "无题目"}
	if !skip.Skipped() || skip.QuestionCount() != 0 || skip.PreviewPayload() != nil || skip.SkipMessage() != "无题目" {
		t.Fatalf("skipped prepared homework mismatch")
	}
	prep := &PreparedCourseHomework{
		hw:     core.HomeworkItem{Name: "测试课程作业"},
		status: "ready",
		qs:     []hwQ{{id: "1", code: "0", title: "单选题"}},
		raw:    []string{"A"},
		src:    []string{"AI"},
	}
	if prep.Skipped() || prep.QuestionCount() != 1 {
		t.Fatalf("ready prepared mismatch count=%d", prep.QuestionCount())
	}
	pay := prep.PreviewPayload()
	if pay["total"] != 1 || pay["done"] != 1 || pay["phase"] != "已答完，等待提交" {
		t.Fatalf("preview=%v", pay)
	}
}

// TestParseHwQuestionsSynthetic 用合成 HTML 验证课程作业题干、题型与选项解析，不依赖真实抓取样本。
func TestParseHwQuestionsSynthetic(t *testing.T) {
	page := `<div class="questionLi singleQuesId" id="question100001" data="100001">
	  <h3 class="mark_name">1.<span>(单选题, 5分)</span>测试题干</h3>
	  <input type="hidden" name="answertype100001" value="0">
	  <input type="hidden" name="answer100001" value="">
	  <div role="radio" aria-label='A 选项一' qid="100001" qtype="0"></div>
	  <div role="radio" aria-label='B 选项二' qid="100001" qtype="0"></div>
	  <div role="radio" aria-label='C 选项三' qid="100001" qtype="0"></div>
	  <div role="radio" aria-label='D 选项四' qid="100001" qtype="0"></div>
	</div>
	<div class="questionLi" id="question100002" data="100002">
	  <h3 class="mark_name">2.<span>(多选题, 5分)</span>测试多选题</h3>
	  <input type="hidden" name="answertype100002" value="1">
	  <div role="checkbox" aria-label='A 选项甲' qid="100002" qtype="1"></div>
	  <div role="checkbox" aria-label='B 选项乙' qid="100002" qtype="1"></div>
	</div>`
	qs := parseHwQuestions(page)
	if len(qs) != 2 {
		t.Fatalf("题目数 = %d, want 2", len(qs))
	}
	q := qs[0]
	if q.id != "100001" || q.code != "0" {
		t.Fatalf("第一题 id = %q", q.id)
	}
	if q.title != "测试题干" {
		t.Fatalf("题干解析错误：%q", q.title)
	}
	if len(q.opts) != 4 {
		t.Fatalf("选项数 = %d, want 4: %v", len(q.opts), q.opts)
	}
	got := normalizeHwAnswer(q, "选项一")
	if got != "A" {
		t.Fatalf("选项文本归一 = %q, want A（opts=%v）", got, q.opts)
	}
	got = normalizeHwAnswer(q, "B")
	if got != "B" {
		t.Fatalf("选项字母归一 = %q, want B", got)
	}
	if q2 := qs[1]; q2.id != "100002" || q2.code != "1" || q2.title != "测试多选题" || len(q2.opts) != 2 {
		t.Fatalf("第二题解析错误：%+v", q2)
	}
}
