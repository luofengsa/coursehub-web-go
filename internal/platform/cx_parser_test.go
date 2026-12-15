// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import "testing"

// TestParseCxQuestions 验证章节检测答题页解析（对齐 xuexitongplus/decode.decode_questions_info）：
// 题干/题型/选项/表单字段，选项排序，字体解码开关。
func TestParseCxQuestions(t *testing.T) {
	html := `<form action="addStudentWorkNewWeb?x=1" method="post">
	  <input type="hidden" name="workRelationId" value="12345">
	  <input type="hidden" name="answerwqbid" value="">
	  <div class="singleQuesId" id="question100" data="100">
	    <div class="TiMu" data="0"></div>
	    <div class="Zy_TItle"><div class="font-cxsecret">1. 下列说法正确的是</div></div>
	    <ul><li aria-label="B 选项二">B</li><li aria-label="A 选项一">A</li></ul>
	    <input type="hidden" name="answer100" value="">
	    <input type="hidden" name="answertype100" value="0">
	  </div>
	</form>`
	form, qs, noNeed := parseCxQuestions(html)
	if noNeed {
		t.Fatal("不应判为无需作答")
	}
	if form.Get("workRelationId") != "12345" {
		t.Fatalf("表单字段解析错误：%v", form)
	}
	if form.Get("answer100") != "" {
		t.Fatal("答案字段应被排除")
	}
	if len(qs) != 1 {
		t.Fatalf("题目数=%d want 1", len(qs))
	}
	q := qs[0]
	if q.ID != "100" || q.Code != "0" {
		t.Fatalf("题号/题型错误：%s/%s", q.ID, q.Code)
	}
	if q.Title != "1. 下列说法正确的是" {
		t.Fatalf("题干=%q", q.Title)
	}
	if len(q.Opts) != 2 || q.Opts[0] != "A 选项一" {
		t.Fatalf("选项未排序：%v", q.Opts)
	}
}

// TestParseCxQuestionsNoNeed 验证已批阅/教师未创建页被识别为无需作答。
func TestParseCxQuestionsNoNeed(t *testing.T) {
	_, _, noNeed := parseCxQuestions("<div>已批阅</div>")
	if !noNeed {
		t.Fatal("已批阅页应判为无需作答")
	}
	_, _, noNeed = parseCxQuestions("<div>教师未创建完成该测验</div>")
	if !noNeed {
		t.Fatal("教师未创建页应判为无需作答")
	}
}
