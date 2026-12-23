// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"coursehub/internal/core"
)

// hwQ 一道作业题。
// id=题目 id，code=题型码（0单选/1多选/2填空/3判断/4简答…），title=题干，opts=选项文本。
type hwQ struct {
	id, code, title string
	opts            []string
}

var (
	// Go regexp 无 lookahead：先定位所有 questionLi 起点，再按相邻起点切块（见 parseHwQuestions）。
	reQuestionStart = regexp.MustCompile(`(?s)<div\b[^>]*class="[^"]*questionLi[^"]*"[^>]*\bid="question(\d+)"[^>]*>`)
	reAnswerType    = regexp.MustCompile(`(?s)name="answertype(\d+)"[^>]*value="([^"]*)"`)
	reStem          = regexp.MustCompile(`(?s)<h3\b[^>]*class="[^"]*(?:mark_name|Zy_TItle)[^"]*"[^>]*>(.*?)</h3>`)
	reOptionLabel   = regexp.MustCompile(`(?s)<div\b[^>]*role="(?:radio|checkbox)"[^>]*aria-label='([^']*)'[^>]*qid="\d+"[^>]*>`)
	reFormAction    = regexp.MustCompile(`(?s)<form\b[^>]*id="submitForm"[^>]*action="([^"]*)"`)
	reNamedInput    = regexp.MustCompile(`(?s)<input\b[^>]*>`)
)

// attrOf 从标签里取属性值（兼容属性顺序）。
func attrOf(tag, name string) string {
	// 用通用属性正则（reHwAttrName/Value 仅示例，这里按 name 动态构造避免跨文件重名）。
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `="([^"]*)"`)
	if m := re.FindStringSubmatch(tag); len(m) >= 2 {
		return m[1]
	}
	return ""
}

// parseHwQuestions 从作业作答页 HTML 解析全部题目。
// 真实结构（实测 2026-12-11，26 题单选）：
//
//	<div class="questionLi ..." id="question<qid>" typeName="单选题" ...>
//	  <h3 class="mark_name ...">1.<span>(单选题,5分)</span>题干文字</h3>
//	  <input name="answertype<qid>" value="0">
//	  <input name="answer<qid>" value="">
//	  <div role="radio" aria-label='A 选项内容' qid="<qid>" qtype="0">…</div>
func parseHwQuestions(page string) []hwQ {
	out := []hwQ{}
	// 课程作业题面/选项可能用 cxSecret 加密字体渲染，需先建解码器（对齐 XueXiTong-Plus/homework.py）。
	decoder := NewFontDecoder(page)
	decode := func(s string) string {
		if decoder.Available() {
			return decoder.Decode(s)
		}
		return s
	}
	starts := reQuestionStart.FindAllStringSubmatchIndex(page, -1)
	for i, loc := range starts {
		qid := page[loc[2]:loc[3]]
		end := len(page)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		body := page[loc[1]:end]
		code := ""
		if m := reAnswerType.FindStringSubmatch(body); len(m) >= 2 && m[1] == qid {
			code = m[2]
		}
		// 题干：去序号与「(题型,分数)」span，保留正文。
		title := ""
		if m := reStem.FindStringSubmatch(body); len(m) > 1 {
			t := reTag.ReplaceAllString(m[1], "")
			t = html.UnescapeString(t)
			// 形如 "1.(单选题,5分)题干文字"，去掉开头的序号与括号说明。
			t = reLeadMeta.ReplaceAllString(t, "")
			title = strings.TrimSpace(decode(t))
		}
		if title == "" {
			title = "题目" + qid
		}
		// 选项：aria-label='A 感知智能选择' → "A 感知智能选择"
		opts := []string{}
		for _, om := range reOptionLabel.FindAllStringSubmatch(body, -1) {
			o := cleanQuestionText(decode(om[1]))
			if o != "" {
				opts = append(opts, o)
			}
		}
		out = append(out, hwQ{qid, code, title, opts})
	}
	return out
}

var reLeadMeta = regexp.MustCompile(`(?s)^\s*\d+[\.、]\s*(?:[（(][^)）]*[)）])?\s*`)

// PreparedCourseHomework 已抓题并算出答案的课程作业，等待按课程顺序提交。
type PreparedCourseHomework struct {
	hw      core.HomeworkItem
	client  *Chaoxing // 抓题时的客户端（保留本次应答可能写入的会话 Cookie，提交沿用同一会话）
	status  string    // ready / skipped
	skipMsg string
	hwURL   string
	postURL string
	form    url.Values
	qs      []hwQ
	raw     []string
	src     []string
}

func (p *PreparedCourseHomework) Skipped() bool { return p != nil && p.status == "skipped" }
func (p *PreparedCourseHomework) SkipMessage() string {
	if p == nil {
		return ""
	}
	return p.skipMsg
}
func (p *PreparedCourseHomework) QuestionCount() int {
	if p == nil {
		return 0
	}
	return len(p.qs)
}
func (p *PreparedCourseHomework) PreviewPayload() map[string]interface{} {
	if p == nil || len(p.qs) == 0 {
		return nil
	}
	pq := make([]map[string]interface{}, len(p.qs))
	for i, q := range p.qs {
		pq[i] = core.M("idx", i+1, "title", q.title, "answer", p.raw[i], "src", p.src[i], "status", "已答")
	}
	return core.M("title", p.hw.Name, "total", len(p.qs), "done", len(p.qs), "phase", "已答完，等待提交", "questions", pq)
}

// PrepareCourseHomework 抓取一份课程作业页面并查答案（可并发调用），不提交平台。
// hw.Extra["url"] = /mooc-ans/mooc2/work/task?...；preview 可为 nil（后台抓题时不覆盖任务预览）。
// 完整链路（协议 35/42 号，真实回执验证）：
//  1. GET 答题页 → 解析题目 DOM + 16 隐藏域 + #submitForm action
//  2. 题库/手动/AI 查答案，选择题归一为选项字母
//  3. 保存完整表单，由 SubmitCourseHomework 按顺序提交
func (s *Chaoxing) PrepareCourseHomework(hw core.HomeworkItem, preview func(map[string]interface{})) (*PreparedCourseHomework, error) {
	hwURL := hw.Extra["url"]
	if hwURL == "" {
		return nil, fmt.Errorf("作业缺少 URL")
	}
	r, err := s.http.Get(hwURL, nil)
	if err != nil || !r.OK() {
		return nil, fmt.Errorf("打开作业失败 HTTP %d", r.Status)
	}
	html := r.Body
	if strings.Contains(html, "已批阅") && !strings.Contains(html, "answertype") {
		return &PreparedCourseHomework{hw: hw, status: "skipped", skipMsg: "作业已批阅，跳过"}, nil
	}
	qs := parseHwQuestions(html)
	if len(qs) == 0 {
		return &PreparedCourseHomework{hw: hw, status: "skipped", skipMsg: "无题目（可能已提交/截止）"}, nil
	}
	s.emit("homework", "info", fmt.Sprintf("开始做作业：%s（共 %d 题）", hw.Name, len(qs)))
	// 抓题完成立即推送预览：多线程做题时首页/总览可马上看到题目与答题中状态，
	// 不再等 AI 全部答完或顺序提交阶段才出现。
	if preview != nil {
		initQ := make([]map[string]interface{}, len(qs))
		for i, q := range qs {
			initQ[i] = core.M("idx", i+1, "title", q.title, "answer", "", "src", "", "status", "待答")
		}
		preview(core.M("title", hw.Name, "total", len(qs), "done", 0, "phase", "题目已抓取，答题中", "questions", initQ))
	}

	// 查答案：题库 → 手动 → AI。选择题答案归一为选项字母。
	qt := func(code string) int {
		switch code {
		case "0":
			return 1 // 单选
		case "1":
			return 2 // 多选
		case "2", "9", "10":
			return 3 // 填空
		case "3":
			return 14 // 判断
		default:
			return 1
		}
	}
	raw := make([]string, len(qs))
	src := make([]string, len(qs)) // 每题答案来源：题库/手动/AI/无
	for i, q := range qs {
		raw[i] = BankQuery(q.title, qt(q.code), "")
		if raw[i] != "" {
			src[i] = "题库"
		}
		if raw[i] == "" && s.manual != nil {
			raw[i] = s.manual.Get(q.title)
			if raw[i] != "" {
				src[i] = "手动题库"
			}
		}
	}
	if s.ai != nil && s.ai.Available() {
		miss, idx := []AiQuestion{}, []int{}
		for i, a := range raw {
			if a == "" {
				miss = append(miss, AiQuestion{Type: qs[i].code, Title: qs[i].title, Options: qs[i].opts})
				idx = append(idx, i)
			}
		}
		if len(miss) > 0 {
			s.emit("homework", "info", fmt.Sprintf("%s：题库/手动未命中 %d 题，AI 搜题中…", hw.Name, len(miss)))
			got := s.ai.Answer(miss)
			for k, i := range idx {
				if k < len(got) {
					raw[i] = got[k]
					if raw[i] != "" {
						src[i] = "AI"
					}
				}
			}
		}
	}
	for i := range qs {
		raw[i] = normalizeHwAnswer(qs[i], raw[i])
		// AI 答出的题，把「题目+选项 → 最终答案」写入 AI 题库（下次直接命中）。
		if src[i] == "AI" && raw[i] != "" && s.ai != nil && s.ai.Bank() != nil {
			s.ai.Bank().Put(aiBankKey(qs[i].title, qs[i].opts), raw[i])
		}
		if src[i] == "" {
			src[i] = "无答案"
		}
		// 逐题详情：题号/题型/答案来源/答案（题干截断）。
		title := qs[i].title
		if len(title) > 40 {
			title = title[:40]
		}
		lv := "info"
		if src[i] == "无答案" {
			lv = "warn"
		}
		s.emit("homework", lv, fmt.Sprintf("%s 第%d/%d题[%s] 来源=%s 答案=%s（%s）", hw.Name, i+1, len(qs), qs[i].code, src[i], raw[i], title))
		// 逐题进度：查完一题立即更新 workPreview（前端实时显示第几题/来源/答案）。
		if preview != nil {
			pq := make([]map[string]interface{}, len(qs))
			for j, q := range qs {
				st := "待答"
				if j <= i {
					st = "已答"
					if src[j] == "无答案" {
						st = "无答案"
					}
				}
				pq[j] = core.M("idx", j+1, "title", q.title, "answer", raw[j], "src", src[j], "status", st)
			}
			preview(core.M("title", hw.Name, "total", len(qs), "done", i+1, "phase", "查答案中", "questions", pq))
		}
	}
	if preview != nil {
		pq := make([]map[string]interface{}, len(qs))
		for i, q := range qs {
			st := "已答"
			if src[i] == "无答案" {
				st = "无答案"
			}
			pq[i] = core.M("idx", i+1, "title", q.title, "answer", raw[i], "src", src[i], "status", st)
		}
		preview(core.M("title", hw.Name, "total", len(qs), "done", len(qs), "phase", "已答完，等待提交", "questions", pq))
	}

	// 组装 body：#submitForm 全部具名 hidden（含 enc_work/totalQuestionNum 等）+ 逐题答案。
	form := url.Values{}
	for _, tag := range reNamedInput.FindAllString(html, -1) {
		n, v := attrOf(tag, "name"), attrOf(tag, "value")
		if n == "" || strings.HasPrefix(n, "answer") {
			continue // 答案单独写
		}
		form.Set(n, v)
	}
	ids := []string{}
	for i, q := range qs {
		form.Set("answer"+q.id, raw[i])
		form.Set("answertype"+q.id, q.code)
		ids = append(ids, q.id)
	}
	form.Set("answerwqbid", strings.Join(ids, ",")+",")

	// form action（已含 token/totalQuestionNum/_classId/courseid），补提交固定 query。
	action := ""
	if m := reFormAction.FindStringSubmatch(html); len(m) >= 2 {
		action = m[1]
	}
	if action == "" {
		action = "/mooc-ans/work/addStudentWorkNewWeb?_classId=" + url.QueryEscape(hw.Extra["clazzId"]) +
			"&courseid=" + url.QueryEscape(hw.Extra["courseId"]) + "&token=" + url.QueryEscape(hw.Extra["enc"])
	}
	if strings.HasPrefix(action, "/") {
		action = "https://mooc1.chaoxing.com" + action
	}
	sep := "?"
	if strings.Contains(action, "?") {
		sep = "&"
	}
	postURL := action + sep + "ua=pc&formType=post&saveStatus=1&version=1"
	return &PreparedCourseHomework{hw: hw, client: s, status: "ready", hwURL: hwURL, postURL: postURL, form: form, qs: qs, raw: raw, src: src}, nil
}

// SubmitCourseHomework 提交已准备好的课程作业（主流程按课程顺序逐份调用，便于控制节奏）。
func (s *Chaoxing) SubmitCourseHomework(prep *PreparedCourseHomework, submit bool, cb func(string, float64, string)) (string, error) {
	if prep == nil {
		return "failed", fmt.Errorf("作业准备结果为空")
	}
	hw := prep.hw
	client := s
	if prep.client != nil {
		client = prep.client
	}
	if prep.status == "skipped" {
		if prep.skipMsg != "" && cb != nil {
			cb(hw.Name, 100, prep.skipMsg)
		}
		return "skipped", nil
	}
	// 提交前风控校验：status==3 才可直接提交；2 需验证码（程序侧停手）。
	if submit {
		courseID, classID, cpi := hw.Extra["courseId"], hw.Extra["clazzId"], hw.Extra["cpi"]
		vr, ve := client.http.Get("https://mooc1.chaoxing.com/mooc-ans/work/validate?courseId="+url.QueryEscape(courseID)+
			"&classId="+url.QueryEscape(classID)+"&cpi="+url.QueryEscape(cpi), nil)
		if ve != nil || !vr.OK() {
			return "failed", fmt.Errorf("提交前校验失败 HTTP %d", vr.Status)
		}
		status := core.JNum(core.JObj(core.Parse(vr.Body)), "status", -1)
		if status == 2 {
			return "failed", fmt.Errorf("需要验证码，请在浏览器完成验证后重试")
		}
		if status != 3 {
			return "failed", fmt.Errorf("提交前校验未通过：status=%d", status)
		}
	}
	form := url.Values{}
	for k, vals := range prep.form {
		form[k] = append([]string(nil), vals...)
	}
	if submit {
		form.Set("pyFlag", "")
	} else {
		form.Set("pyFlag", "1")
	}
	resp, err := client.http.PostForm(prep.postURL, form.Encode(), map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Origin":           "https://mooc1.chaoxing.com",
		"Referer":          prep.hwURL,
	})
	if err != nil || !resp.OK() {
		client.emit("homework", "err", fmt.Sprintf("%s 提交失败：HTTP %d", hw.Name, resp.Status))
		return "failed", fmt.Errorf("提交失败 HTTP %d", resp.Status)
	}
	ok := core.JBool(core.JObj(core.Parse(resp.Body))["status"])
	if ok && submit {
		client.emit("homework", "ok", fmt.Sprintf("%s 已提交成功", hw.Name))
	} else if ok {
		client.emit("homework", "ok", fmt.Sprintf("%s 已暂存", hw.Name))
	} else {
		client.emit("homework", "err", fmt.Sprintf("%s 提交未被接受：%s", hw.Name, shortStr(resp.Body, 100)))
	}
	if cb != nil {
		cb(hw.Name, 100, fmt.Sprintf("作业%s", statusWord2(ok && submit)))
	}
	if ok && submit {
		return "submitted", nil
	}
	if ok {
		return "saved", nil
	}
	return "failed", fmt.Errorf("提交未被接受：%s", shortStr(resp.Body, 100))
}

// DoCourseHomework 兼容旧调用：准备并提交一份课程作业。
func (s *Chaoxing) DoCourseHomework(hw core.HomeworkItem, submit bool, cb func(string, float64, string)) (string, error) {
	prep, err := s.PrepareCourseHomework(hw, s.preview)
	if err != nil {
		return "failed", err
	}
	return s.SubmitCourseHomework(prep, submit, cb)
}

// optionLetter 把选项文本反查为字母（选项形如 "A 感知智能选择"）。
func optionLetter(opts []string, text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	for _, o := range opts {
		label := strings.TrimSpace(o)
		letter := ""
		if len(label) > 0 && label[0] >= 'A' && label[0] <= 'Z' {
			letter = string(label[0])
			label = strings.TrimSpace(label[1:])
		}
		if label != "" && (strings.EqualFold(text, label) || strings.Contains(label, text) || strings.Contains(text, label)) {
			if letter != "" {
				return letter
			}
			// 无字母前缀时按序号 A/B/C…
			for i, x := range opts {
				if x == o && i < 26 {
					return string(rune('A' + i))
				}
			}
		}
	}
	return ""
}

// normalizeLetters 选择题字母列表：大写、排序、去重（multiple 必须有序无重复）。
func normalizeLetters(s string) string {
	seen := map[rune]bool{}
	out := []rune{}
	for _, c := range strings.ToUpper(s) {
		if c >= 'A' && c <= 'Z' && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return string(out)
}

// normalizeHwAnswer 把题库/AI 返回的答案归一为该题型的服务端取值。
// 选择题（0/1）服务端要选项字母（实测 A/B/C/D），填空/判断/简答保留文本。
func normalizeHwAnswer(q hwQ, ans string) string {
	a := strings.TrimSpace(ans)
	if a == "" {
		if q.code == "3" {
			return "true" // 判断题兜底
		}
		if len(q.opts) > 0 {
			return "A" // 兜底选第一项
		}
		return ""
	}
	if q.code == "3" {
		// 判断题：服务端选项 data=true/false，题库/AI 常返回"正确/错误"。
		return normalizeWorkAnswer("3", a)
	}
	if q.code == "0" || q.code == "1" {
		// 已是大写/小写字母（可能多选 "A,B"）直接返回；多选需排序去重（XXT 明确要求否则提交失败）。
		if reAnswerLetters.MatchString(a) {
			return normalizeLetters(a)
		}
		// 多选题：AI 可能返回多个选项文本（逗号/换行/空格分隔），逐个反查字母。
		if q.code == "1" {
			parts := strings.FieldsFunc(a, func(r rune) bool {
				return r == ',' || r == '，' || r == '\n' || r == '、' || r == ' ' || r == ';'
			})
			if len(parts) > 1 {
				letters := []string{}
				for _, part := range parts {
					if l := optionLetter(q.opts, strings.TrimSpace(part)); l != "" {
						letters = append(letters, l)
					}
				}
				if len(letters) > 0 {
					return normalizeLetters(strings.Join(letters, ","))
				}
			}
		}
		// 单选/兜底：按选项文本反查字母。
		if l := optionLetter(q.opts, a); l != "" {
			return l
		}
	}
	return a
}

var reAnswerLetters = regexp.MustCompile(`(?i)^[a-z](?:\s*,\s*[a-z])*$`)

func statusWord2(ok bool) string {
	if ok {
		return "提交成功"
	}
	return "保存成功"
}
func shortStr(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func optIDs(opts []string) []string {
	out := make([]string, len(opts))
	for i := range opts {
		out[i] = fmt.Sprint(i + 1)
	}
	return out
}
func randomHwAnswer(q hwQ) string {
	if len(q.opts) == 0 {
		return ""
	}
	return "A"
}
func (s *Chaoxing) answerMatches(q hwQ, ans string) bool {
	a := strings.ToLower(strings.TrimSpace(ans))
	if a == "" {
		return false
	}
	for _, o := range q.opts {
		lo := strings.ToLower(strings.TrimSpace(o))
		if a == lo || strings.Contains(a, lo) || strings.Contains(lo, a) {
			return true
		}
	}
	for _, id := range optIDs(q.opts) {
		if a == strings.ToLower(id) {
			return true
		}
	}
	return false
}
