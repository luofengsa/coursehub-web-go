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
