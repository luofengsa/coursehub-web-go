// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"

	"coursehub/internal/core"
)

// 由 chaoxing_brush.go 物理拆分而来（同包，行为不变）：学习通章节检测(workid)答题链。

func parseCxQuestions(page string) (url.Values, []cxQuestion, bool) {
	form := url.Values{}
	for _, tag := range reNamedInput.FindAllString(page, -1) {
		n := attrOf(tag, "name")
		if n == "" || strings.Contains(n, "answer") {
			continue
		}
		form.Set(n, attrOf(tag, "value"))
	}
	noNeed := strings.Contains(page, "教师未创建完成") || strings.Contains(page, "已批阅")
	decoder := NewFontDecoder(page)
	questions := []cxQuestion{}
	starts := reQBlockStart.FindAllStringSubmatchIndex(page, -1)
	for i, loc := range starts {
		qid := page[loc[2]:loc[3]]
		end := len(page)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		seg := page[loc[1]:end]
		code := ""
		if m := reQTiMu.FindStringSubmatch(seg); len(m) >= 2 {
			code = m[1]
		}
		title := ""
		if m := reQTitleBlock.FindStringSubmatch(seg); len(m) > 1 {
			title = cleanText(m[1])
		}
		if decoder.Available() {
			title = decoder.Decode(title)
		}
		opts := []string{}
		if ul := reQUl.FindString(seg); ul != "" {
			// 优先 aria-label（含完整选项文本），无则取 li 文本（对齐 XXT _extract_choices）。
			labeled := reQLi.FindAllStringSubmatch(ul, -1)
			if len(labeled) > 0 {
				for _, om := range labeled {
					o := strings.TrimSpace(om[1])
					if decoder.Available() {
						o = decoder.Decode(o)
					}
					o = strings.TrimSuffix(o, "选择")
					if o != "" {
						opts = append(opts, o)
					}
				}
			} else {
				for _, om := range reQLiText.FindAllStringSubmatch(ul, -1) {
					o := cleanText(om[1])
					if decoder.Available() {
						o = decoder.Decode(o)
					}
					o = strings.TrimSuffix(strings.TrimSpace(o), "选择")
					if o != "" {
						opts = append(opts, o)
					}
				}
			}
		}
		sort.Strings(opts) // 对齐 XXT：选项排序
		questions = append(questions, cxQuestion{ID: qid, Code: code, Title: title, Opts: opts})
	}
	return form, questions, noNeed
}

// PreparedCxWork 已抓题并算好答案的章节检测，等待按课程顺序提交。
type PreparedCxWork struct {
	name       string
	client     *Chaoxing // 抓题/作答时的客户端，提交沿用同一会话
	status     string    // ready / skipped
	skipMsg    string
	postURL    string
	form       url.Values
	questions  []cxQuestion
	normalized []string
	src        []string
}

func (p *PreparedCxWork) Skipped() bool { return p != nil && p.status == "skipped" }

// IncompleteSkip 区分“平台未创建/无题目”的跳过：这种跳过不能算任务完成，平台任务点仍会挂起。
func (p *PreparedCxWork) IncompleteSkip() bool {
	return p != nil && p.status == "skipped" && strings.Contains(p.skipMsg, "教师未创建")
}
func (p *PreparedCxWork) SkipMessage() string {
	if p == nil {
		return ""
	}
	return p.skipMsg
}
func (p *PreparedCxWork) QuestionCount() int {
	if p == nil {
		return 0
	}
	return len(p.questions)
}
func (p *PreparedCxWork) PreviewPayload() map[string]interface{} {
	if p == nil || len(p.questions) == 0 {
		return nil
	}
	pq := make([]map[string]interface{}, len(p.questions))
	filled := 0
	for i, q := range p.questions {
		status := "已答"
		if strings.TrimSpace(p.normalized[i]) == "" {
			status = "无答案"
		} else {
			filled++
		}
		src := ""
		if i < len(p.src) {
			src = p.src[i]
		}
		pq[i] = core.M("idx", i+1, "title", q.Title, "answer", p.normalized[i], "src", src, "status", status)
	}
	phase := "已答完，等待提交"
	if filled < len(p.questions) {
		phase = fmt.Sprintf("已答 %d/%d，其余无答案，等待提交", filled, len(p.questions))
	}
	return core.M("title", p.name, "total", len(p.questions), "done", filled, "questions", pq, "phase", phase)
}

// prepareCxWorkByJob 章节检测取题与查答案（可并发调用），不提交平台。
func (s *Chaoxing) prepareCxWorkByJob(job cxJob, course courseInfo, ji cxJobInfo, preview func(map[string]interface{})) (*PreparedCxWork, error) {
	// 权威参考始终以 jobid 去 work- 前缀作为 workId；workid 仅兜底（两者可能不同）。
	wid := strings.TrimPrefix(job.JobID, "work-")
	if wid == "" {
		wid = strings.TrimPrefix(job.WorkID, "work-")
	}
	if wid == "" {
		return nil, fmt.Errorf("章节检测缺少 workId")
	}
	knowID := ji.KnowID
	if knowID == "" {
		knowID = job.KnowIDref
	}
	ktoken := ji.KToken
	if ktoken == "" {
		ktoken = job.JToken
	}
	u := "https://mooc1.chaoxing.com/mooc-ans/api/work?api=1&workId=" + url.QueryEscape(wid) +
		"&jobid=" + url.QueryEscape(job.JobID) + "&originJobId=" + url.QueryEscape(job.JobID) +
		"&needRedirect=true&skipHeader=true&knowledgeid=" + url.QueryEscape(knowID) +
		"&ktoken=" + url.QueryEscape(ktoken) + "&cpi=" + url.QueryEscape(course.CPI) +
		"&ut=s&clazzId=" + url.QueryEscape(course.ClazzID) +
		"&type=&enc=" + url.QueryEscape(job.WorkEnc) + "&mooc2=1&courseid=" + url.QueryEscape(course.CourseID)
	r, err := s.http.Get(u, map[string]string{"Referer": "https://mooc1.chaoxing.com/"})
	if os.Getenv("CX_WORK_DEBUG") == "1" {
		log.Printf("[chaoxing] api/work debug status=%d len=%d err=%v url=%s", r.Status, len(r.Body), err, u)
	}
	if err != nil || !r.OK() {
		log.Printf("[chaoxing] 章节检测取题失败（api/work HTTP %d）：%s", r.Status, job.Name)
		return nil, fmt.Errorf("章节检测取题失败 HTTP %d", r.Status)
	}
	page := r.Body
	// 服务端拒绝/无题：403 无权限页 / [3004] 门禁 / 教师未创建 → 明确失败，不假装完成。
	if r.Status == 403 || strings.Contains(page, "没有权限") || strings.Contains(page, "[3004]") ||
		strings.Contains(page, "温馨提示") {
		log.Printf("[chaoxing] 章节检测取题被服务端拒绝（403/门禁），当前账号环境无法作答：%s", job.Name)
		return nil, fmt.Errorf("章节检测取题被服务端拒绝（403/门禁）")
	}
	// 先区分具体跳过原因：页面标题栏明确显示“教师未创建完成该测验”时平台没有题目可答，
	// 任务点会一直挂起，不能当成已完成，也不能报告 100%。
	if strings.Contains(page, "教师未创建完成") {
		return &PreparedCxWork{name: job.Name, status: "skipped", skipMsg: "教师未创建完成该测验，平台暂无可答题目"}, nil
	}
	form, questions, noNeed := parseCxQuestions(page)
	if noNeed {
		return &PreparedCxWork{name: job.Name, status: "skipped", skipMsg: "章节检测已批阅，无需作答"}, nil
	}
	if os.Getenv("CX_WORK_DEBUG") == "1" {
		log.Printf("[chaoxing] api/work debug questions=%d hasSingleQuesId=%v hasTiMu=%v hasForm=%v",
			len(questions), strings.Contains(page, "singleQuesId"), strings.Contains(page, "TiMu"), strings.Contains(page, "<form"))
	}
	if len(questions) == 0 {
		return &PreparedCxWork{name: job.Name, status: "skipped", skipMsg: "章节检测无题目，无需作答"}, nil
	}
	// 取题完成即先推一次初始进度：明确"取题中→共 N 题"，覆盖上一题残留的预览，
	// 避免界面一直显示旧的"已填答案/第 0/1 题"。
	if preview != nil {
		initQ := []map[string]interface{}{}
		for i, q := range questions {
			initQ = append(initQ, core.M("idx", i+1, "title", q.Title, "answer", "", "status", "取题中"))
		}
		preview(core.M("title", job.Name, "total", len(questions), "done", 0, "questions", initQ, "phase", "取题中"))
	}
	// 查答案：题库 → 手动 → AI。
	raw := make([]string, len(questions))
	src := make([]string, len(questions)) // 题库 / 手动题库 / AI / 无答案
	for i, q := range questions {
		if qt := chapterWorkQtype(q.Code); qt >= 0 {
			raw[i] = BankQuery(q.Title, qt, "")
			if raw[i] != "" {
				src[i] = "题库"
			}
		}
		if raw[i] == "" && s.manual != nil {
			raw[i] = s.manual.Get(q.Title)
			if raw[i] != "" {
				src[i] = "手动题库"
			}
		}
	}
	if s.ai != nil && s.ai.Available() {
		miss, idx := []AiQuestion{}, []int{}
		for i, a := range raw {
			if a == "" {
				miss = append(miss, AiQuestion{Type: questions[i].Code, Title: questions[i].Title, Options: questions[i].Opts})
				idx = append(idx, i)
			}
		}
		if len(miss) > 0 {
			got := s.ai.Answer(miss)
			for k, i := range idx {
				if k < len(got) {
					raw[i] = got[k]
					if strings.TrimSpace(raw[i]) != "" {
						src[i] = "AI"
					}
				}
			}
			// AI 题库旧记录可能存过未归一的选项文本/英文串；若无法归一为该题合法答案，
			// 删除坏缓存并实时重问一次，避免错误答案一直命中原题导致章节检测永远失败。
			for _, i := range idx {
				q := questions[i]
				if strings.TrimSpace(raw[i]) == "" {
					continue
				}
				if !cxAnswerNeedsFresh(q, normalizeCxWorkAnswer(q, raw[i])) {
					continue
				}
				if s.ai.Bank() != nil {
					s.ai.Bank().Delete(aiBankKey(q.Title, q.Opts))
				}
				fresh := s.ai.AnswerFresh([]AiQuestion{{Type: q.Code, Title: q.Title, Options: q.Opts}})
				if len(fresh) > 0 && strings.TrimSpace(fresh[0]) != "" {
					raw[i] = fresh[0]
					src[i] = "AI"
				}
			}
		}
	}
	normalized := make([]string, len(questions))
	for i := range questions {
		norm := normalizeCxWorkAnswer(questions[i], raw[i])
		if norm != "" && cxAnswerNeedsFresh(questions[i], norm) {
			norm = "" // 明确无法归一的答案不展示为已答、不写入题库；提交时由兜底规则处理
		}
		normalized[i] = norm
	}
	if preview != nil {
		pq := []map[string]interface{}{}
		filled := 0
		for i, q := range questions {
			status := "已答"
			if strings.TrimSpace(normalized[i]) == "" {
				status = "无答案"
			} else {
				filled++
			}
			pq = append(pq, core.M("idx", i+1, "title", q.Title, "answer", normalized[i], "status", status))
		}
		phase := "已填答案"
		if filled < len(questions) {
			phase = fmt.Sprintf("已填 %d/%d，其余无答案", filled, len(questions))
		}
		preview(core.M("title", job.Name, "total", len(questions), "done", filled, "questions", pq, "phase", phase))
	}
	ids := []string{}
	// 刷课章节检测里 AI 现场生成的答案，归一后写回 AI 题库，后续作业/章节检测直接命中，
	// 不再重复消耗 AI 请求。空答案及兜底猜选不写入，避免污染题库。
	persistChapterWorkAnswers(s.ai, questions, normalized, src)
	for i, q := range questions {
		ans := chapterWorkFallback(q.Code, normalized[i])
		form.Set("answer"+q.ID, ans)
		form.Set("answertype"+q.ID, q.Code)
		ids = append(ids, q.ID)
	}
	form.Set("answerwqbid", strings.Join(ids, ",")+",")
	form.Set("pyFlag", "") // 提交
	// 提交端点从 form action 取（实测章节检测也走 addStudentWorkNewWeb，带 token）。
	// 老 Java 参考用 addStudentWorkNew 已过期，照页面 action 才不会 code-2。
	action := ""
	if m := reFormAction.FindStringSubmatch(page); len(m) >= 2 {
		action = m[1]
	} else if m := regexp.MustCompile(`(?s)<form\b[^>]*\baction="([^"]*)"`).FindStringSubmatch(page); len(m) >= 2 {
		action = m[1]
	}
	if action == "" {
		action = "addStudentWorkNewWeb"
	}
	if strings.HasPrefix(action, "/") {
		action = "https://mooc1.chaoxing.com" + action
	} else if !strings.HasPrefix(action, "http") {
		// 相对 action（如 addStudentWorkNewWeb?...）基于 api/work 所在目录 /mooc-ans/work/
		action = "https://mooc1.chaoxing.com/mooc-ans/work/" + strings.TrimPrefix(action, "./")
	}
	sep := "?"
	if strings.Contains(action, "?") {
		sep = "&"
	}
	postURL := action + sep + "ua=pc&formType=post&saveStatus=1&version=1"
	return &PreparedCxWork{name: job.Name, client: s, status: "ready", postURL: postURL, form: form,
		questions: questions, normalized: normalized, src: src}, nil
}

// SubmitCxWork 提交已准备好的章节检测（按课程顺序逐份调用）。
func (s *Chaoxing) SubmitCxWork(prep *PreparedCxWork) (string, error) {
	if prep == nil {
		return "failed", fmt.Errorf("章节检测准备结果为空")
	}
	if prep.status == "skipped" {
		return "skipped", nil
	}
	client := s
	if prep.client != nil {
		client = prep.client
	}
	resp, err := client.http.PostForm(prep.postURL, prep.form.Encode(),
		map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "https://mooc1.chaoxing.com", "Referer": "https://mooc1.chaoxing.com/"})
	if os.Getenv("CX_WORK_DEBUG") == "1" {
		log.Printf("[chaoxing] work submit debug status=%d body=%s url=%s", resp.Status, shortStr(resp.Body, 200), prep.postURL)
		log.Printf("[chaoxing] work submit form=%s", shortStr(prep.form.Encode(), 800))
	}
	if err != nil || !resp.OK() {
		return "failed", fmt.Errorf("章节检测提交失败 HTTP %d", resp.Status)
	}
	ok := core.JBool(core.JObj(core.Parse(resp.Body))["status"]) ||
		strings.Contains(resp.Body, `"status":true`) || strings.Contains(resp.Body, `"status":1`)
	if !ok {
		return "failed", fmt.Errorf("章节检测提交未被接受：%s", shortStr(resp.Body, 100))
	}
	return "submitted", nil
}

// submitCxWorkByBank 兼容旧调用：准备并提交一道章节检测。
func (s *Chaoxing) submitCxWorkByBank(job cxJob, course courseInfo, ji cxJobInfo) bool {
	prep, err := s.prepareCxWorkByJob(job, course, ji, s.preview)
	if err != nil {
		return false
	}
	if prep.Skipped() {
		return !prep.IncompleteSkip()
	}
	res, err := s.SubmitCxWork(prep)
	return err == nil && res == "submitted"
}

// PrepareCxWork 从作业项 Extra 构造章节检测并抓题算答案（供多线程作业队列并发准备）。
func (s *Chaoxing) PrepareCxWork(hw core.HomeworkItem, preview func(map[string]interface{})) (*PreparedCxWork, error) {
	e := hw.Extra
	job := cxJob{Type: "workid", JobID: e["jobid"], WorkID: e["workId"], WorkEnc: e["enc"], Name: hw.Name}
	course := courseInfo{CourseID: e["courseId"], ClazzID: e["clazzId"], CPI: e["cpi"]}
	ji := cxJobInfo{KnowID: e["knowledgeid"], KToken: e["ktoken"]}
	return s.prepareCxWorkByJob(job, course, ji, preview)
}

// persistChapterWorkAnswers 把章节检测中来源为 AI 且归一后非空的答案写入 AI 题库。
func persistChapterWorkAnswers(ai *AiAnswerClient, questions []cxQuestion, normalized, src []string) {
	if ai == nil || ai.Bank() == nil {
		return
	}
	bank := ai.Bank()
	for i, q := range questions {
		if i >= len(normalized) || i >= len(src) || src[i] != "AI" || strings.TrimSpace(normalized[i]) == "" {
			continue
		}
		bank.Put(aiBankKey(q.Title, q.Opts), normalized[i])
	}
}

var reCxExplicitWorkLetters = regexp.MustCompile(`(?i)^[a-d](?:[\s,，、;；]*[a-d])*$`)

// normalizeCxWorkAnswer 章节检测答案归一：选择题必须映射为选项字母。
// AI 常返回选项文本、英文术语或带解释的整句，不能像旧逻辑那样直接抽取所有 A-Z 字母
// （例如 DHCP/BIOS 会被抽成 CDHP/BIOS 导致服务端拒收）。优先识别纯字母答案，
// 其次按题目选项文本反查字母；判断题支持 对/错、true/false、选项字母。
func normalizeCxWorkAnswer(q cxQuestion, ans string) string {
	a := strings.TrimSpace(ans)
	if a == "" {
		return ""
	}
	switch q.Code {
	case "0", "1":
		if reCxExplicitWorkLetters.MatchString(a) {
			return normalizeWorkAnswer(q.Code, a)
		}
		if q.Code == "1" {
			parts := strings.FieldsFunc(a, func(r rune) bool {
				switch r {
				case ',', '，', '\n', '\r', '、', '；', ';':
					return true
				}
				return false
			})
			if len(parts) > 1 {
				letters := ""
				for _, part := range parts {
					part = strings.TrimSpace(part)
					if part == "" {
						continue
					}
					if l := optionLetter(q.Opts, part); l != "" {
						letters += l
					}
				}
				if letters != "" {
					return normalizeLetters(letters)
				}
			}
		}
		if l := optionLetter(q.Opts, a); l != "" {
			if q.Code == "0" {
				return l
			}
			return normalizeLetters(l)
		}
		return normalizeWorkAnswer(q.Code, a)
	case "3":
		if n := normalizeWorkAnswer("3", a); n != "" {
			return n
		}
		up := strings.ToUpper(a)
		if len(up) == 1 && up[0] >= 'A' && up[0] <= 'D' {
			idx := int(up[0] - 'A')
			if idx < len(q.Opts) {
				return normalizeWorkAnswer("3", q.Opts[idx])
			}
		}
		if l := optionLetter(q.Opts, a); l != "" {
			idx := int(l[0] - 'A')
			if idx >= 0 && idx < len(q.Opts) {
				return normalizeWorkAnswer("3", q.Opts[idx])
			}
		}
		return ""
	default:
		return normalizeWorkAnswer(q.Code, a)
	}
}

func cxChoiceAllowed(opts []string) map[rune]bool {
	allowed := map[rune]bool{}
	if len(opts) == 0 {
		for c := 'A'; c <= 'D'; c++ {
			allowed[c] = true
		}
		return allowed
	}
	for i, o := range opts {
		o = strings.TrimSpace(o)
		r := []rune(o)
		if len(r) > 0 && r[0] >= 'A' && r[0] <= 'Z' && (len(r) == 1 || r[1] == ' ' || r[1] == '.' || r[1] == '、' || r[1] == '．') {
			allowed[r[0]] = true
		} else if i < 26 {
			allowed[rune('A'+i)] = true
		}
	}
	return allowed
}

func cxNormalizedChoiceValid(code, norm string, opts []string) bool {
	norm = strings.ToUpper(strings.TrimSpace(norm))
	if norm == "" {
		return false
	}
	allowed := cxChoiceAllowed(opts)
	if code == "0" && len([]rune(norm)) != 1 {
		return false
	}
	for _, c := range norm {
		if c < 'A' || c > 'Z' || !allowed[c] {
			return false
		}
	}
	return true
}

func cxAnswerNeedsFresh(q cxQuestion, norm string) bool {
	switch q.Code {
	case "0", "1":
		return !cxNormalizedChoiceValid(q.Code, norm, q.Opts)
	case "3":
		return norm != "true" && norm != "false"
	}
	return false
}

// chapterWorkQtype 章节检测题型码 → 题库题型码。-1 表示题库无对应类型（简答题），不查题库只走 AI。
func chapterWorkQtype(code string) int {
	switch code {
	case "0":
		return 1
	case "1":
		return 2
	case "2":
		return 3
	case "3":
		return 14
	case "4":
		return -1
	default:
		return 1
	}
}

// chapterWorkFallback 答案兜底：判断题用 true，选择题用 A，填空/简答无答案时留空，
// 不能把简答题硬填成"A"——服务端不接受，会让任务一直卡在提交阶段。
func chapterWorkFallback(code, ans string) string {
	if ans != "" {
		return ans
	}
	switch code {
	case "3":
		return "true"
	case "0", "1":
		return "A"
	default:
		return ""
	}
}

// normalizeWorkAnswer 把题库/AI 返回的答案归一为章节检测服务端接受的取值。
// 判断题(3)服务端 data=true/false；选择题(0/1)要选项字母；其它保留文本。
func normalizeWorkAnswer(code, ans string) string {
	a := strings.TrimSpace(ans)
	if a == "" {
		return ""
	}
	if code == "3" {
		low := strings.ToLower(strings.TrimSpace(a))
		// 词表对齐 XueXiTong-Plus/answer.py:561-586（含 √/×、t/f、1/0、yes/no）。
		// 先判否定（"错误/不正确"比"正确"更具体，避免"正确答案是错误"被前缀误判）。
		falseWords := []string{"false", "错", "错误", "不正确", "不对", "否", "no", "n", "f", "0", "×"}
		trueWords := []string{"true", "对", "正确", "是", "yes", "y", "t", "1", "√"}
		for _, w := range falseWords {
			if low == w || strings.Contains(low, w) {
				return "false"
			}
		}
		for _, w := range trueWords {
			if low == w || strings.Contains(low, w) {
				return "true"
			}
		}
		return "" // 判断题无法识别 → 交给兜底
	}
	if code == "0" || code == "1" {
		// 提取字母答案并排序去重（多选必须有序无重复，XXT 明确要求）。
		letters := []rune{}
		for _, c := range strings.ToUpper(a) {
			if c >= 'A' && c <= 'Z' {
				letters = append(letters, c)
			}
		}
		if len(letters) > 0 {
			return normalizeLetters(string(letters))
		}
	}
	return a
}

// AnswerChapterWork 从作业队列答一道章节检测（cx: key）。
// hw.Extra 由 ScanHomework 填充 courseId/clazzId/cpi/knowledgeid/workId/jobid/enc。
func (s *Chaoxing) AnswerChapterWork(hw core.HomeworkItem, cb func(string, float64, string)) (string, error) {
	e := hw.Extra
	job := cxJob{Type: "workid", JobID: e["jobid"], WorkID: e["workId"], WorkEnc: e["enc"], Name: hw.Name}
	course := courseInfo{CourseID: e["courseId"], ClazzID: e["clazzId"], CPI: e["cpi"]}
	ji := cxJobInfo{KnowID: e["knowledgeid"], KToken: e["ktoken"]}
	if cb != nil {
		cb(hw.Name, 10, "章节检测取题中")
	}
	if !s.submitCxWorkByBank(job, course, ji) {
		return "failed", fmt.Errorf("章节检测提交失败（取题被拒或答案未被接受）")
	}
	if cb != nil {
		cb(hw.Name, 100, "章节检测提交成功")
	}
	return "submitted", nil
}

// studyEmptypage 对齐 chaoxing study_emptypage：
// GET studentstudyAjax?courseId&clazzid&chapterId&cpi&verificationcode=&mooc2=1&microTopicId=0&editorPreview=0
