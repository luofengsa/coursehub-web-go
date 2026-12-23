// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"testing"

	"coursehub/internal/core"
)

func TestPersistChapterWorkAnswersNormalizesAndStoresOnlyAI(t *testing.T) {
	bank := core.NewAiBank(t.TempDir())
	ai := &AiAnswerClient{bank: bank}
	questions := []cxQuestion{
		{ID: "q1", Code: "0", Title: "单选题：我国的首都是哪里？", Opts: []string{"A. 北京", "B. 上海"}},
		{ID: "q2", Code: "3", Title: "判断题：地球围绕太阳公转。", Opts: []string{"正确", "错误"}},
		{ID: "q3", Code: "1", Title: "多选题：以下哪些属于水果？", Opts: []string{"A. 苹果", "B. 香蕉", "C. 石头"}},
		{ID: "q4", Code: "0", Title: "题库已有题：不应被覆盖", Opts: []string{"A. 原答案", "B. 干扰"}},
		{ID: "q5", Code: "4", Title: "简答题：AI 未给出答案", Opts: nil},
	}
	raw := []string{"A", "正确", "C,A,C", "B", ""}
	normalized := make([]string, len(questions))
	src := make([]string, len(questions))
	for i, q := range questions {
		normalized[i] = normalizeWorkAnswer(q.Code, raw[i])
		src[i] = "AI"
	}
	src[3] = "题库" // 非 AI 来源不写入 AI 题库
	persistChapterWorkAnswers(ai, questions, normalized, src)

	if got := bank.Get(questions[0].Title); got != "A" {
		t.Fatalf("single choice stored=%q want A", got)
	}
	if got := bank.Get(questions[1].Title); got != "true" {
		t.Fatalf("judge answer stored=%q want true", got)
	}
	if got := bank.Get(questions[2].Title); got != "AC" {
		t.Fatalf("multi choice stored=%q want AC", got)
	}
	if got := bank.Get(questions[3].Title); got != "" {
		t.Fatalf("non-AI answer should not be stored, got=%q", got)
	}
	if got := bank.Get(questions[4].Title); got != "" {
		t.Fatalf("empty AI answer should not be stored, got=%q", got)
	}
}

func TestPreparedCxWorkPreviewAndSkipped(t *testing.T) {
	skip := &PreparedCxWork{name: "章节检测", status: "skipped", skipMsg: "无需作答"}
	if !skip.Skipped() || skip.QuestionCount() != 0 || skip.PreviewPayload() != nil || skip.SkipMessage() != "无需作答" {
		t.Fatalf("skipped prepared work mismatch")
	}
	if skip.IncompleteSkip() {
		t.Fatal("普通已批阅跳过不应算未完成")
	}
	uncreated := &PreparedCxWork{name: "模拟测试", status: "skipped", skipMsg: "教师未创建完成该测验，平台暂无可答题目"}
	if !uncreated.Skipped() || !uncreated.IncompleteSkip() {
		t.Fatal("教师未创建完成必须标记为未完成跳过，不能虚报成功")
	}
	prep := &PreparedCxWork{
		name:       "章节检测",
		status:     "ready",
		questions:  []cxQuestion{{ID: "1", Code: "0", Title: "单选题"}},
		normalized: []string{"A"},
		src:        []string{"AI"},
	}
	if prep.Skipped() || prep.QuestionCount() != 1 {
		t.Fatalf("ready prepared work count=%d", prep.QuestionCount())
	}
	pay := prep.PreviewPayload()
	if pay["total"] != 1 || pay["done"] != 1 || pay["phase"] != "已答完，等待提交" {
		t.Fatalf("preview=%v", pay)
	}
}

func TestNormalizeCxWorkAnswerMapsOptionTextAndRepairsInvalidLetters(t *testing.T) {
	single := cxQuestion{Code: "0", Opts: []string{"A 毛泽东思想", "B 总体国家安全观", "C 中国特色社会主义理论", "D 科学发展观"}}
	for _, tc := range []struct{ raw, want string }{
		{"总体国家安全观", "B"},
		{"B 总体国家安全观", "B"},
		{"B", "B"},
	} {
		if got := normalizeCxWorkAnswer(single, tc.raw); got != tc.want {
			t.Errorf("single raw=%q got=%q want=%q", tc.raw, got, tc.want)
		}
	}
	dhcp := cxQuestion{Code: "0", Opts: []string{"A DHCP", "B DNS", "C HTTP", "D FTP"}}
	if got := normalizeCxWorkAnswer(dhcp, "DHCP"); got != "A" {
		t.Fatalf("DHCP option text mapped=%q want A", got)
	}
	// 旧逻辑把英文 DHCP 提取成 CDHP；非法字母串应被判为需重新请求 AI，不能直接提交或入题库。
	if got := normalizeCxWorkAnswer(dhcp, "CDHP"); got != "CDHP" || !cxAnswerNeedsFresh(dhcp, got) {
		t.Fatalf("invalid letters got=%q fresh=%v", got, cxAnswerNeedsFresh(dhcp, got))
	}
	multi := cxQuestion{Code: "1", Opts: []string{"A 苹果", "B 香蕉", "C 石头", "D 西瓜"}}
	for _, raw := range []string{"苹果，香蕉", "A 苹果、B 香蕉", "A,B", "AB"} {
		if got := normalizeCxWorkAnswer(multi, raw); got != "AB" {
			t.Errorf("multi raw=%q got=%q want AB", raw, got)
		}
	}
	judge := cxQuestion{Code: "3", Opts: []string{"对", "错"}}
	if got := normalizeCxWorkAnswer(judge, "正确"); got != "true" {
		t.Fatalf("judge true got=%q", got)
	}
	if got := normalizeCxWorkAnswer(judge, "错"); got != "false" {
		t.Fatalf("judge false got=%q", got)
	}
	if got := normalizeCxWorkAnswer(judge, "B"); got != "false" || cxAnswerNeedsFresh(judge, got) {
		t.Fatalf("judge option B got=%q fresh=%v", got, cxAnswerNeedsFresh(judge, got))
	}
}
