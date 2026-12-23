// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

// examSso 作业域 CAS SSO：passport/cas/login?service= → 302 ticket → 跟随种 SESSION。
func (s *Zhs) examSso() error {
	if s.ssoDone {
		return nil
	}
	s.reloadCookies()
	serviceURL := zhsHOMEWORK + "/studentExam/gateway/t/v1/student/getStudentHomework"
	r, err := s.http.GetNoRedirect(zhsPASSPORT + "/cas/login?service=" + serviceURL)
	if err != nil {
		return err
	}
	loc := s.http.Location(r)
	if r.Status == 302 && strings.Contains(loc, "ticket=") {
		// 必须手动跟随 ticket 的 302 链并每步吸收 Set-Cookie：
		// 普通 Get 由 http.Client 自动跟随，中间 302 上的 Set-Cookie 不会出现在最终响应里，
		// studentexam 域 SESSION 种不上，getStudentHomework 就返回 401 Forbidden（扫不到作业）。
		if _, err := s.http.GetFollowCookies(loc, 10); err != nil {
			return err
		}
		s.ssoDone = true
		s.debug("ok", "作业域 CAS 认证通过")
		return nil
	}
	return fmt.Errorf("智慧树/知到登录态已过期，作业无法访问——请到「平台登录」页对该账号重新扫码登录后再做作业")
}

// VerifyLogin 登录态探测 → VALID/EXPIRED/NONE。
// 先探课程域（视频/知到，jt-cas cookie）：能读到课程即 VALID——这与课程界面判定一致；
// 课程域失败再回退作业域 CASTGC 换票。两者任一有效即算登录态有效，避免
// "课程界面能读课、登录态界面却显示失效"的矛盾。
func (s *Zhs) VerifyLogin() string {
	s.reloadCookies()
	if len(s.http.Cookies()) == 0 {
		return "NONE"
	}
	// 1) 课程域探测：复用课程列表接口（pageSize=1，轻量）。code==200 即有效。
	courseOK := false
	if body, err := s.encryptedForm(`{"status":0,"pageNo":1,"pageSize":1}`, s.homeCipher); err == nil {
		if r, err := s.http.PostForm(zhsBASE+"/gateway/t/v1/student/course/share/queryShareCourseInfo", body, zhsHeaders); err == nil {
			courseOK = core.JNum(core.JObj(core.Parse(r.Body)), "code", -1) == 200
		}
	}
	if courseOK {
		s.debug("dim", fmt.Sprintf("verifyLogin courseOK=true cookies=%d", len(s.http.Cookies())))
		return "VALID"
	}
	// 2) 作业域回退：CASTGC 换票。
	serviceURL := zhsHOMEWORK + "/studentExam/gateway/t/v1/student/getStudentHomework"
	examOK := false
	if r, err := s.http.GetNoRedirect(zhsPASSPORT + "/cas/login?service=" + serviceURL); err == nil {
		examOK = r.Status == 302 && strings.Contains(s.http.Location(r), "ticket=")
	}
	s.debug("dim", fmt.Sprintf("verifyLogin courseOK=false examOk=%v cookies=%d", examOK, len(s.http.Cookies())))
	if examOK {
		return "VALID"
	}
	if len(s.http.Cookies()) > 0 {
		return "EXPIRED"
	}
	return "NONE"
}

// homeworkQuery exam_key 加密查询（无 dateFormate），检查 status=="200"。
func (s *Zhs) homeworkQuery(recruitID, courseID string, flag int) []map[string]interface{} {
	payload := fmt.Sprintf(`{"recruitId": "%s", "courseId": %s, "flag": %d, "pageSize": 50, "pageNum": 0}`,
		recruitID, numOrZero(courseID), flag)
	body, err := s.encryptedQuery(payload, s.examCipher)
	if err != nil {
		return nil
	}
	r, err := s.http.PostForm(zhsHOMEWORK+"/studentExam/gateway/t/v1/student/getStudentHomework", body, zhsHeaders)
	if err != nil {
		s.debug("warn", "作业查询失败："+err.Error())
		return nil
	}
	o := core.JObj(core.Parse(r.Body))
	if status := core.JStr(o, "status"); status != "200" {
		s.debug("warn", "作业查询 status="+status+" "+core.JStr(o, "message"))
		return nil
	}
	out := []map[string]interface{}{}
	for _, item := range core.JArr(core.JObj(o["rt"])["studentHomeworkList"]) {
		out = append(out, core.JObj(item))
	}
	return out
}

// ScanHomework 扫描作业：CAS SSO → 每门知到课扫 flag=1/2。
func (s *Zhs) ScanHomework() []core.HomeworkItem {
	out := []core.HomeworkItem{}
	if err := s.examSso(); err != nil {
		s.debug("err", "智慧树/知到作业扫描失败："+err.Error())
		return out
	}
	courses, err := s.listZhidao()
	if err != nil {
		s.debug("err", "智慧树/知到作业扫描失败："+err.Error())
		return out
	}
	for ci, c := range courses {
		recruitID, courseID := c.Extra["recruitId"], c.Extra["courseId"]
		if recruitID == "" || courseID == "" {
			continue
		}
		items := append(s.homeworkQuery(recruitID, courseID, 1), s.homeworkQuery(recruitID, courseID, 2)...)
		for _, h := range items {
			name := core.JStr(h, "examName")
			if name == "" {
				name = core.JStr(h, "name")
			}
			state := core.JNum(h, "state", 1)
			label := "state=" + strconvItoa(state)
			switch state {
			case 1:
				label = "未提交"
			case 4:
				label = "已提交"
			case 5:
				label = "已重置"
			}
			score, total := core.JStr(h, "score"), core.JStr(h, "totalScore")
			if score == "" {
				score = "—"
			}
			if total == "" {
				total = "?"
			}
			id := core.JStr(h, "id")
			if id == "" {
				id = core.JStr(h, "examId")
			}
			examID := core.JStr(h, "examId")
			if examID == "" {
				examID = id
			}
			rID := recruitID
			if rID == "" || rID == "0" {
				rID = strconvItoa(core.JNum(h, "recruitId", 0))
			}
			extra := map[string]string{"examId": examID, "stuExamId": id, "recruitId": rID,
				"courseId": courseID, "totalScore": total}
			out = append(out, core.HomeworkItem{
				Platform: "zhs", Course: c.Name, Name: name + " " + score + "/" + total,
				State: label, CourseIndex: ci + 1, Key: "zhs:" + courseID + ":" + id, Category: "teacher", Extra: extra,
			})
		}
	}
	return out
}

func strconvItoa(n int) string { return fmt.Sprintf("%d", n) }

// examPost 通用作业请求：exam_key 加密 form，校验 status=="200"，失败重试 1 次。
func (s *Zhs) examPost(path, payload string) (map[string]interface{}, error) {
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		body, err := s.encryptedQuery(payload, s.examCipher)
		if err != nil {
			return nil, err
		}
		r, err := s.http.PostForm(zhsHOMEWORK+path, body, zhsHeaders)
		if err == nil {
			o := core.JObj(core.Parse(r.Body))
			status := core.JStr(o, "status")
			if status == "200" {
				return core.JObj(o["rt"]), nil
			}
			// 服务端用 msg（不是 message）返回业务原因；status 非 200 时务必展示真实 msg，
			// 否则像"弹出滑块验证"会被误显示成 status=-1 传入参数异常。
			msg := core.JStr(o, "msg")
			if msg == "" {
				msg = core.JStr(o, "message")
			}
			if strings.Contains(msg, "滑块") || strings.Contains(msg, "验证") {
				err = fmt.Errorf("触发智慧树/知到滑块验证（%s）——请在智慧树/知到网页端登录并完成滑块验证后再做作业", msg)
			} else {
				err = fmt.Errorf("作业接口 status=%s %s", status, msg)
			}
		}
		last = err
		if attempt == 0 {
			time.Sleep(1500 * time.Millisecond)
		}
	}
	return nil, last
}

// BankQuery enncy API + 本地缓存（question-bank.json）。查过不重复扣次数。
// stateDir 留空则用当前目录 shared/。
func BankQuery(title string, qtype int, token string) string {
	return bankQuery(title, qtype, token, "", "")
}

// bankQueryFunc 可被测试替换，避免真实网络请求。
var bankQueryFunc = queryBankAPI

// bankStore 进程级题库缓存：按 stateDir 分组，避免每次查询全量读写文件。
// inflight 按 key 去重并发查询，同一题目只扣一次额度。
var bankStore = struct {
	sync.Mutex
	banks    map[string]*questionBank
	inflight map[string]chan string
}{banks: map[string]*questionBank{}, inflight: map[string]chan string{}}

// bankQuery 是 BankQuery 的可指定缓存目录版本（供 DoHomework 用档案 state 目录）。
// stateDir 为本档案 state 绝对路径，root 为数据根，用于共享题库缓存路径。
func bankQuery(title string, qtype int, token, stateDir, root string) string {
	if strings.TrimSpace(title) == "" {
		return ""
	}
	key := fmt.Sprintf("%d|%s", qtype, title)

	cacheKey := stateDir + "\x00" + root
	bankStore.Lock()
	bank := bankStore.banks[cacheKey]
	if bank == nil {
		bank = &questionBank{stateDir: stateDir, root: root, cache: map[string]string{}}
		bank.load()
		bankStore.banks[cacheKey] = bank
	} else {
		bank.refresh() // 题库文件被前端编辑/导入后，失效旧内存缓存
	}
	if v, ok := bank.cache[key]; ok {
		bankStore.Unlock()
		return v
	}
	// 兼容 XueXiTong-Plus/chaoxing 的纯题干缓存（key 无题型前缀）。
	if v, ok := bank.cache[title]; ok {
		bankStore.Unlock()
		return v
	}
	// 双向兼容题型前缀：题干带【单选题】而缓存不带（或反之）。
	plain := bankNormTitle(title)
	if plain != title {
		if v, ok := bank.cache[plain]; ok {
			bankStore.Unlock()
			return v
		}
	}
	for prefix := range bankTypePrefixes {
		if v, ok := bank.cache[prefix+plain]; ok {
			bankStore.Unlock()
			return v
		}
	}
	// per-key singleflight：同一题目并发查询只发一次付费请求。
	flightKey := cacheKey + "\x00" + key
	if ch, ok := bankStore.inflight[flightKey]; ok {
		bankStore.Unlock()
		return <-ch
	}
	ch := make(chan string, 1)
	bankStore.inflight[flightKey] = ch
	bankStore.Unlock()

	ans := bankQueryFunc(title, qtype, token)

	bankStore.Lock()
	// 只有查到答案才缓存并持久化；空结果（网络失败/接口异常）不落盘，
	// 避免一次抖动让题目永久失去答案。用快照写盘，避免持锁做磁盘 I/O。
	if ans != "" {
		bank.cache[key] = ans
		snapshot := make(map[string]string, len(bank.cache))
		for k, v := range bank.cache {
			snapshot[k] = v
		}
		delete(bankStore.inflight, flightKey)
		ch <- ans
		close(ch)
		bankStore.Unlock()
		bank.save(snapshot) // 不在全局锁内做磁盘 I/O
	} else {
		// 瞬时失败也放行等待者重试；不写缓存、不落盘。
		delete(bankStore.inflight, flightKey)
		ch <- ans
		close(ch)
		bankStore.Unlock()
	}
	return ans
}

type questionBank struct {
	cache    map[string]string
	stateDir string
	root     string
	stamp    string // 所有题库文件的修改时间签名，用于检测外部编辑后失效内存缓存
}

// stale 检测题库文件是否被外部（前端编辑/导入）修改，变了就重新加载。
func (b *questionBank) stale() bool {
	var sb strings.Builder
	for _, path := range b.paths() {
		if st, err := os.Stat(path); err == nil {
			fmt.Fprintf(&sb, "%s:%d:%d;", path, st.ModTime().UnixNano(), st.Size())
		} else {
			sb.WriteString(path + ":missing;")
		}
	}
	return sb.String() != b.stamp
}

// refresh 若文件变化则重新加载。
func (b *questionBank) refresh() {
	if b.stale() {
		b.load()
	}
}

var bankTypes = map[int]string{1: "single", 2: "multiple", 3: "completion", 14: "judgement"}

// bankTypePrefixes：题干常见题型前缀（chaoxing cache.json 的 key 带此前缀）。
var bankTypePrefixes = map[string]bool{
	"【单选题】": true, "【多选题】": true, "【判断题】": true, "【填空题】": true,
	"【简答题】": true, "【问答题】": true, "【不定项选择题】": true,
}

// bankNormTitle 去题型前缀 + 去序号/分数后缀（对齐 XueXiTong-Plus/answer.py:337-341）。
func bankNormTitle(s string) string {
	s = strings.TrimSpace(s)
	for prefix := range bankTypePrefixes {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
			break
		}
	}
	// 只去题号（"1. " / "1、"），不去掉题干本身开头的年份数字（如 "1937年..."）。
	s = regexp.MustCompile(`^\d+\s*[\.、]\s*`).ReplaceAllString(s, "")
	s = regexp.MustCompile(`（\d+(\.\d+)?分）$`).ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func (b *questionBank) paths() []string {
	paths := []string{}
	if b.stateDir != "" {
		paths = append(paths, filepath.Join(b.stateDir, "question-bank.json"))
	}
	// 共享缓存：环境变量 CH_SHARED_CACHE > 数据根/shared/
	if env := os.Getenv("CH_SHARED_CACHE"); env != "" {
		paths = append(paths, filepath.Join(env, "question-bank.json"))
	} else if b.root != "" {
		paths = append(paths, filepath.Join(b.root, "shared", "question-bank.json"))
	}
	return paths
}

func (b *questionBank) load() {
	b.cache = map[string]string{}
	var sb strings.Builder
	for _, path := range b.paths() {
		if st, err := os.Stat(path); err == nil {
			fmt.Fprintf(&sb, "%s:%d:%d;", path, st.ModTime().UnixNano(), st.Size())
		} else {
			sb.WriteString(path + ":missing;")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for k, v := range core.JObj(core.Parse(string(raw))) {
			if _, ok := b.cache[k]; !ok {
				b.cache[k] = fmt.Sprint(v)
			}
		}
	}
	b.stamp = sb.String()
}

func (b *questionBank) save(cache map[string]string) {
	body := core.Dump(cache)
	for _, path := range b.paths() {
		_ = os.MkdirAll(filepath.Dir(path), 0755)
		_ = os.WriteFile(path, []byte(body), 0644)
	}
	// 不在此处调用 b.load()：save 在 bankStore 锁外执行，load 会无锁覆盖 b.cache，
	// 与并发查询的写入产生 map 竞态、丢失其他 goroutine 刚缓存的答案。
	// stamp 由 refresh() 在下次查询时按文件 mtime 自动刷新，无需在此回灌。
}

func queryBankAPI(title string, qtype int, token string) string {
	t := title
	if len(t) > 400 {
		t = t[:400]
	}
	u := fmt.Sprintf("https://tk.enncy.cn/query?title=%s&token=%s&type=%s",
		url.QueryEscape(t), url.QueryEscape(token), bankTypes[qtype])
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	o := core.JObj(core.Parse(string(raw)))
	if core.JNum(o, "code", 0) != 1 {
		return ""
	}
	d := core.JObj(o["data"])
	ans := core.JStr(d, "answer")
	if ans == "" {
		ans = core.JStr(d, "ai")
	}
	return ans
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)
var fullTagRe = regexp.MustCompile(`[＜<]\s*/?\s*[a-zA-Z][^＞>]*[＞>]`)
var splitRe = regexp.MustCompile(`[#\n\r;；,，、|]+`)
var normRe = regexp.MustCompile(`[\s。.，,；;：:]+`)

// cleanQuestionText 彻底清理题目/选项文本中的 HTML 标签残留。
// 处理三类：真实标签 <p>、全角标签 ＜p＞、HTML 实体 &lt;p&gt;（unescape 后再去标签）；
// 反复处理以覆盖嵌套编码（&amp;lt;），最后归一空白与 NBSP。
func cleanQuestionText(s string) string {
	if s == "" {
		return ""
	}
	for i := 0; i < 4; i++ {
		prev := s
		s = html.UnescapeString(s)               // &lt;/p&gt; → </p>
		s = htmlTagRe.ReplaceAllString(s, "")    // 去半角标签
		s = fullTagRe.ReplaceAllString(s, "")    // 去全角标签 ＜/p＞
		s = strings.ReplaceAll(s, "\u00a0", " ") // NBSP → 普通空格
		if s == prev {
			break
		}
	}
	return strings.TrimSpace(s)
}

func bankNorm(s string) string {
	return strings.ToLower(normRe.ReplaceAllString(cleanQuestionText(s), ""))
}

// RedoHomework 重置已提交作业状态（saveCourseTran），允许重新答题。
// 协议：POST /studentExam/gateway/t/v1/student/saveCourseTran {recruitId,examId,description,courseId}
func (s *Zhs) RedoHomework(hw core.HomeworkItem) error {
	payload := fmt.Sprintf(`{"recruitId":"%s","examId":"%s","description":"","courseId":%s}`,
		hw.Extra["recruitId"], hw.Extra["examId"], numOrZero(hw.Extra["courseId"]))
	if _, err := s.examPost("/studentExam/gateway/t/v1/student/saveCourseTran", payload); err != nil {
		return err
	}
	s.emit("homework", "info", hw.Name+" 已重置，可重新作答")
	return nil
}

// checkMistakes 提交后回读每题对错，把做错的题写入错题本。
// 协议：lookHomework 拿数字题ID → getStuAnswerInfo 拿每题 isCurrent(1对/0错/空未答)。
func (s *Zhs) checkMistakes(hw core.HomeworkItem, questions []map[string]interface{}) {
	if s.mistakes == nil || len(questions) == 0 {
		return
	}
	rid, examID, sid := hw.Extra["recruitId"], hw.Extra["examId"], hw.Extra["stuExamId"]
	cid := numOrZero(hw.Extra["courseId"])
	// lookHomework 拿题目数字ID
	lookPayload := fmt.Sprintf(`{"recruitId":"%s","studentExamId":"%s","examId":"%s","schoolId":"625","courseId":%s}`,
		rid, sid, examID, cid)
	lookRt, err := s.examPost("/studentExam/gateway/t/v1/student/lookHomework", lookPayload)
	if err != nil {
		s.debug("warn", hw.Name+" 错题回读(lookHomework)失败："+err.Error())
		return
	}
	// 从 lookHomework 提取 questionDtos 的数字 id 和题干
	type qInfo struct {
		id, title string
		qtype     int
		opts      []string
		optIDs    []string
	}
	qinfos := []qInfo{}
	for _, part := range core.JArr(core.JObj(lookRt["examBase"])["workExamParts"]) {
		for _, q := range core.JArr(core.JObj(part)["questionDtos"]) {
			qm := core.JObj(q)
			qid := core.JStr(qm, "id")
			if qid == "" {
				qid = core.JStr(qm, "questionId")
			}
			opts, optIDs := []string{}, []string{}
			for _, o := range core.JArr(qm["questionOptions"]) {
				oo := core.JObj(o)
				opts = append(opts, cleanQuestionText(core.JStr(oo, "content")))
				optIDs = append(optIDs, core.JStr(oo, "id"))
			}
			qinfos = append(qinfos, qInfo{qid, cleanQuestionText(core.JStr(qm, "name")), core.JNum(core.JObj(qm["questionType"]), "id", 0), opts, optIDs})
		}
	}
	ids := make([]string, 0, len(qinfos))
	for _, q := range qinfos {
		if q.id != "" {
			ids = append(ids, q.id)
		}
	}
	if len(ids) == 0 {
		return
	}
	// getStuAnswerInfo 拿每题对错
	ansPayload := fmt.Sprintf(`{"recruitId":"%s","stuExamId":"%s","examId":"%s","schoolId":"625","courseId":%s,"questionIds":"%s"}`,
		rid, sid, examID, cid, strings.Join(ids, ","))
	ansRt, err := s.examPost("/studentExam/gateway/t/v1/answer/getStuAnswerInfo", ansPayload)
	if err != nil {
		s.debug("warn", hw.Name+" 错题回读(getStuAnswerInfo)失败："+err.Error())
		return
	}
	wrong, correct := 0, 0
	for _, q := range qinfos {
		info := core.JObj(ansRt[q.id])
		isCur := core.JStr(info, "isCurrent")
		submitted := core.JStr(info, "answer") // 实际提交的选项ID（服务端回读）
		bankKey := aiBankKey(q.title, q.opts)
		if isCur == "0" { // 答错：记错题本，并删除 AI 题库里可能存在的错误推测答案
			s.mistakes.MarkWrong(core.HomeworkMistake{
				Key: hw.Key, QuestionID: q.id, Title: q.title, MyAnswer: submitted,
				Options: q.opts, QType: q.qtype,
			})
			if s.ai != nil && s.ai.Bank() != nil {
				s.ai.Bank().Delete(bankKey)
			}
			wrong++
		} else if isCur == "1" && submitted != "" && s.ai != nil && s.ai.Bank() != nil {
			// 答对：用服务端确认的最终答案覆盖 AI 题库（只存最终提交的答案，不存推测值）。
			// 存可读选项文本（不是数字ID），下次命中后统一走 BankToAnswer 映射。
			s.ai.Bank().Put(bankKey, answerIDsToText(submitted, q.optIDs, q.opts))
			correct++
		}
	}
	if wrong > 0 {
		s.emit("homework", "warn", fmt.Sprintf("%s 错题标记：%d 题做错，已记入错题本并从题库移除错误答案", hw.Name, wrong))
	}
	if correct > 0 {
		s.emit("homework", "info", fmt.Sprintf("%s 已用服务端确认答案校正题库 %d 题", hw.Name, correct))
	}
}

// answerIDsToText 把归一后的选项ID答案映射回可读的选项文本（逗号分隔）。
// 用于 AI 题库存可读答案，避免显示成一串数字ID（看起来像乱码）。
func answerIDsToText(ans string, optIDs, optTexts []string) string {
	if strings.TrimSpace(ans) == "" || len(optIDs) == 0 {
		return ans
	}
	texts := []string{}
	for _, part := range splitRe.Split(ans, -1) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		for i, id := range optIDs {
			if strings.EqualFold(p, id) && i < len(optTexts) {
				t := strings.TrimSpace(optTexts[i])
				if t != "" {
					texts = append(texts, t)
				}
				break
			}
		}
	}
	if len(texts) == 0 {
		return ans // 映射不到就保留原值
	}
	return strings.Join(texts, ",")
}

// homeworkAnswerJSON 把答案序列化为合法 JSON 字符串字面量。
// 多选答案是逗号分隔的选项ID列表（如 "100001,100002"），必须整体加引号；
// 旧代码只给填空加引号，多选直接拼出 "answer":100001,100002 导致服务端 parse number key error。
func homeworkAnswerJSON(ans string) string {
	b, _ := json.Marshal(ans)
	return string(b)
}

// BankToAnswer 把题库原始答案映射到选项 ID：填空返回原文，其余返回逗号分隔 ID。
func BankToAnswer(raw string, qtype int, optIDs, optTexts []string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if qtype == 3 {
		return strings.TrimSpace(raw)
	}
	selected := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		if !seen[v] {
			seen[v] = true
			selected = append(selected, v)
		}
	}
	for _, part := range splitRe.Split(raw, -1) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		matched := false
		for _, id := range optIDs {
			if strings.EqualFold(p, id) {
				add(id)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if len(p) == 1 && p[0] >= 'A' && p[0] <= 'Z' {
			idx := int(p[0] - 'A')
			if idx < len(optIDs) {
				add(optIDs[idx])
				continue
			}
		}
		np := bankNorm(p)
		for i, t := range optTexts {
			nt := bankNorm(t)
			if nt != "" && (nt == np || strings.Contains(nt, np) || strings.Contains(np, nt)) {
				add(optIDs[i])
				break
			}
		}
	}
	sort.Strings(selected)
	return strings.Join(selected, ",")
}

// stopOrDefault 把可选的取消钩子规整为恒 false 的空操作，兼容不传钩子的其他调用方。
func stopOrDefault(stop []func() bool) func() bool {
	if len(stop) > 0 && stop[0] != nil {
		return stop[0]
	}
	return func() bool { return false }
}

// DoHomework 作业提交：examSso → doHomework → 题库查答案 → saveStudentAnswer → submit。
func (s *Zhs) DoHomework(keys []string, cb func(string, float64, string), stop ...func() bool) error {
	cancelled := stopOrDefault(stop)
	if cancelled() {
		return nil
	}
	failures := []error{}
	if err := s.examSso(); err != nil {
		for _, k := range keys {
			cb(k, 100, "作业域认证失败："+err.Error())
			failures = append(failures, fmt.Errorf("%s 作业域认证：%w", k, err))
		}
		return errors.Join(failures...)
	}
	all := s.ScanHomework()
	wanted := map[string]bool{}
	for _, k := range keys {
		wanted[k] = true
	}
	idx, total := 0, len(keys)
	for _, hw := range all {
		if cancelled() {
			break
		}
		if !wanted[hw.Key] {
			continue
		}
		idx++
		if err := s.doOneHomework(hw, cb, idx, maxInt(1, total), cancelled); err != nil {
			failures = append(failures, fmt.Errorf("%s：%w", hw.Name, err))
		}
	}
	if !cancelled() {
		for _, k := range keys {
			found := false
			for _, hw := range all {
				if hw.Key == k {
					found = true
					break
				}
			}
			if !found {
				cb(k, 100, "未找到作业")
				failures = append(failures, fmt.Errorf("%s 未找到作业", k))
			}
		}
	}
	return errors.Join(failures...)
}

// DoHomeworkItems 直接用传入的完整作业项提交（含 examId/stuExamId 等 extra）。
// 与 DoHomework 的区别：不调用 ScanHomework 重查，避免多余请求刷新 studentexam 会话导致 doHomework 参数异常。
func (s *Zhs) DoHomeworkItems(items []core.HomeworkItem, cb func(string, float64, string), stop ...func() bool) error {
	cancelled := stopOrDefault(stop)
	failures := []error{}
	if len(items) == 0 {
		return nil
	}
	if s.stealth != nil {
		s.stealth.PauseIfNight(s.stealthLog)
	}
	if err := s.examSso(); err != nil {
		for _, hw := range items {
			cb(hw.Key, 100, "作业域认证失败："+err.Error())
			failures = append(failures, fmt.Errorf("%s 作业域认证：%w", hw.Key, err))
		}
		return errors.Join(failures...)
	}
	total := len(items)
	for i, hw := range items {
		if cancelled() {
			break
		}
		if !strings.HasPrefix(hw.Key, "zhs:") {
			continue
		}
		// 防风控：每份作业之间自适应小延迟 + 每 N 份休息一次。
		if i > 0 && s.stealth != nil {
			s.stealth.AdaptiveSleep()
			s.stealth.RestAfterUnit(s.stealthLog)
		}
		if err := s.doOneHomework(hw, cb, i+1, total, cancelled); err != nil {
			failures = append(failures, fmt.Errorf("%s：%w", hw.Name, err))
		}
	}
	return errors.Join(failures...)
}

// doOneHomework 做一份作业。
func (s *Zhs) doOneHomework(hw core.HomeworkItem, cb func(string, float64, string), idx, total int, stop ...func() bool) error {
	cancelled := stopOrDefault(stop)
	sid, examID := hw.Extra["stuExamId"], hw.Extra["examId"]
	recruitID, courseID := hw.Extra["recruitId"], hw.Extra["courseId"]
	if sid == "" || examID == "" || recruitID == "" {
		cb(hw.Name, 100, "缺少作业ID，跳过")
		return errors.New("缺少作业ID")
	}
	doPayload := fmt.Sprintf(`{"recruitId": "%s", "examId": "%s", "studentExamId": "%s", "schoolId": "625", "courseId": %s}`,
		recruitID, examID, sid, numOrZero(courseID))
	rt, err := s.examPost("/studentExam/gateway/t/v1/student/doHomework", doPayload)
	if err != nil {
		cb(hw.Name, 100, "失败："+err.Error())
		return err
	}
	base := core.JObj(rt["examBase"])
	questions := []map[string]interface{}{}
	for _, part := range core.JArr(base["workExamParts"]) {
		for _, q := range core.JArr(core.JObj(part)["questionDtos"]) {
			questions = append(questions, core.JObj(q))
		}
	}
	if len(questions) == 0 {
		cb(hw.Name, 100, "试卷没有题目")
		s.emit("homework", "warn", hw.Name+" 无题目，跳过")
		return errors.New("试卷没有题目")
	}
	s.emit("homework", "info", fmt.Sprintf("开始做智慧树/知到作业：%s（共 %d 题）", hw.Name, len(questions)))
	type answer struct {
		eid, ans string
		qtype    int
	}
	// 先收集题目 + 题库答案，题库未命中的统一走 AI 兜底（与学习通答题链一致：题库→AI）。
	type hwQuestion struct {
		eid, title       string
		qtype            int
		optIDs, optTexts []string
		raw              string
		src              string // 答案来源：题库/手动题库/AI/空
	}
	parsed := make([]hwQuestion, 0, len(questions))
	for _, q := range questions {
		if cancelled() {
			return nil
		}
		eid := core.JStr(q, "eid")
		qtype := core.JNum(core.JObj(q["questionType"]), "id", core.JNum(q, "questionType", 1))
		title := cleanQuestionText(core.JStr(q, "name"))
		optIDs, optTexts := []string{}, []string{}
		for _, o := range core.JArr(q["questionOptions"]) {
			opt := core.JObj(o)
			optIDs = append(optIDs, core.JStr(opt, "id"))
			optTexts = append(optTexts, cleanQuestionText(core.JStr(opt, "content")))
		}
		raw := bankQuery(title, qtype, s.token, s.stateDir, s.root)
		src := ""
		if strings.TrimSpace(raw) != "" {
			src = "题库"
		}
		// 题库未命中先查手动题库，再走 AI（优先级：题库→手动→AI题库→AI实时）。
		if strings.TrimSpace(raw) == "" && s.manual != nil {
			raw = s.manual.Get(title)
			if strings.TrimSpace(raw) != "" {
				src = "手动题库"
			}
		}
		parsed = append(parsed, hwQuestion{eid, title, qtype, optIDs, optTexts, raw, src})
	}
	// AI 兜底：题库未命中的题批量提问，回填 raw 后统一走 BankToAnswer。
	if s.ai != nil && s.ai.Available() {
		// 注入该作业的历史错题作为反馈，避免 AI 再次选同样的错误答案。
		if s.mistakes != nil {
			if fb := s.mistakes.FeedbackFor(hw.Key); fb != "" {
				s.ai.SetFeedback(fb)
				s.emit("homework", "info", hw.Name+" 使用历史错题反馈辅助 AI 作答")
			}
		}
		miss, midx := []AiQuestion{}, []int{}
		for i, p := range parsed {
			// 题库/手动命中但 BankToAnswer 映射不出选项ID的题也要走 AI：
			// 题库答案可能是选项文本/字母，格式不匹配时 raw 非空却仍无答案。
			if strings.TrimSpace(p.raw) != "" && BankToAnswer(p.raw, p.qtype, p.optIDs, p.optTexts) != "" {
				continue
			}
			// 题型映射：3=填空，2=多选，其余单选；判断题按选项内容由 AI 判断。
			code := "0"
			if p.qtype == 3 {
				code = "2"
			} else if p.qtype == 2 {
				code = "1"
			}
			miss = append(miss, AiQuestion{Type: code, Title: p.title, Options: p.optTexts})
			midx = append(midx, i)
		}
		if len(miss) > 0 {
			cb(hw.Name, float64(idx)*100/float64(total), fmt.Sprintf("题库未命中 %d 题，AI 查询中…", len(miss)))
			s.emit("homework", "info", fmt.Sprintf("%s：题库/手动未命中 %d 题，AI 搜题中…", hw.Name, len(miss)))
			got := s.ai.Answer(miss)
			s.ai.SetFeedback("") // 清空反馈，避免污染其它作业
			for j, a := range got {
				if j < len(midx) && strings.TrimSpace(a) != "" {
					parsed[midx[j]].raw = a
					parsed[midx[j]].src = "AI"
				}
			}
		}
	}
	answers := []answer{}
	missing := 0
	for qi, p := range parsed {
		ans := BankToAnswer(p.raw, p.qtype, p.optIDs, p.optTexts)
		// AI 答出的题，把「题目 → 可读选项文本答案」写入 AI 题库，下次直接命中。
		if p.src == "AI" && ans != "" && s.ai != nil && s.ai.Bank() != nil {
			s.ai.Bank().Put(aiBankKey(p.title, p.optTexts), answerIDsToText(ans, p.optIDs, p.optTexts))
		}
		if ans == "" {
			missing++
			short := p.title
			if len(short) > 20 {
				short = short[:20]
			}
			cb(hw.Name, float64(idx)*100/float64(total), "题目无答案："+short)
		}
		src := p.src
		if src == "" {
			src = "无答案"
		}
		tt := p.title
		if len(tt) > 40 {
			tt = tt[:40]
		}
		lv := "info"
		if ans == "" {
			lv = "warn"
		}
		s.emit("homework", lv, fmt.Sprintf("%s 第%d/%d题 来源=%s 答案=%s（%s）", hw.Name, qi+1, len(parsed), src, ans, tt))
		// 逐题进度：查完一题立即更新 workPreview（前端实时显示第几题/来源/答案）。
		if s.preview != nil {
			pq := make([]map[string]interface{}, len(parsed))
			for j, pp := range parsed {
				st := "待答"
				if j <= qi {
					st = "已答"
					if pp.raw == "" {
						st = "无答案"
					}
				}
				pq[j] = core.M("idx", j+1, "title", pp.title, "answer", BankToAnswer(pp.raw, pp.qtype, pp.optIDs, pp.optTexts), "src", pp.src, "status", st)
			}
			s.preview(core.M("title", hw.Name, "total", len(parsed), "done", qi+1, "phase", "查答案中", "questions", pq))
		}
		answers = append(answers, answer{p.eid, ans, p.qtype})
	}
	if missing > 0 { // require_all 默认 true
		s.debug("warn", fmt.Sprintf("%s：%d/%d 题无答案，整份跳过", hw.Name, missing, len(questions)))
		s.emit("homework", "warn", fmt.Sprintf("%s：%d/%d 题无答案，整份跳过", hw.Name, missing, len(questions)))
		cb(hw.Name, 100, fmt.Sprintf("跳过：%d 题无答案", missing))
		return fmt.Errorf("%d 题无答案", missing)
	}
	saved := 0
	for _, a := range answers {
		if cancelled() {
			return nil
		}
		if a.ans == "" {
			continue
		}
		ansVal := homeworkAnswerJSON(a.ans)
		answerItem := fmt.Sprintf(`{"examId":"%s","recruitId":"%s","stuExamId":"%s","eid":"%s","schoolId":"625","deviceId":"","examType":"","fromType":3,"answer":%s,"dataIds":"","questionType":%d}`,
			examID, recruitID, sid, a.eid, ansVal, a.qtype)
		savePayload := fmt.Sprintf(`{"stuExamAnswer":[%s], "recruitId": "%s"}`, answerItem, recruitID)
		if _, err := s.examPost("/studentExam/gateway/t/v1/answer/saveStudentAnswer", savePayload); err != nil {
			cb(hw.Name, 100, "失败："+err.Error())
			s.emit("homework", "err", hw.Name+" 保存第 "+fmt.Sprint(saved+1)+" 题答案失败："+err.Error())
			return err
		}
		saved++
		time.Sleep(1200 * time.Millisecond)
	}
	submitPayload := fmt.Sprintf(`{"recruitId": "%s", "examId": "%s", "stuExamId": "%s", "achieveCount": "%d"}`,
		recruitID, examID, sid, saved)
	subRt, err := s.examPost("/studentExam/gateway/t/v1/answer/submit", submitPayload)
	if err != nil {
		cb(hw.Name, 100, "失败："+err.Error())
		s.emit("homework", "err", hw.Name+" 提交失败："+err.Error())
		return err
	}
	score := core.JStr(subRt, "score")
	s.emit("homework", "ok", fmt.Sprintf("%s 已提交 %d/%d 题，得分 %s", hw.Name, saved, len(questions), score))
	// 回读每题对错并标记错题（失败不影响提交成功）。
	s.checkMistakes(hw, questions)
	cb(hw.Name, 100, fmt.Sprintf("已提交 %d/%d 题，得分 %s", saved, len(questions), score))
	s.debug("ok", fmt.Sprintf("%s 提交成功，得分 %s", hw.Name, score))
	return nil
}
