// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

// 学习通（chaoxing）协议 Go 移植：课程列表、章节进度、刷课、作业扫描、账密/二维码登录。
// 对应 Java: ChaoxingService.java + core/CxLogin.java。

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

const (
	passHost       = "https://passport2.chaoxing.com"
	aesKey         = "u2oh6Vu^HWe4_AES"
	listURL        = "https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata"
	listReferer    = "https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans"
	interactionURL = "https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction"
	studentURL     = "https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse"
	cardsURL       = "https://mooc1.chaoxing.com/mooc-ans/knowledge/cards"
	listBody       = "courseType=1&courseFolderId=0&query=&superstarClass=0"
)

// Chaoxing 学习通服务。
type Chaoxing struct {
	slug           string
	stateDir       string // 若由 web 适配层传绝对路径，直接写到该目录
	http           *core.Http
	ai             *AiAnswerClient                                      // AI 答题（可选）
	manual         *core.ManualBank                                     // 手动题库（可选）
	preview        func(map[string]interface{})                         // 答题预览回调（可选）
	captcha        *CxCaptcha                                           // 验证码通关（可选）
	videoSink      func(name string, pct float64, played, duration int) // 视频进度回调（可选）
	stop           func() bool                                          // 任务取消探测（可选，web 层绑定 task.Cancelled）
	event          EventSink                                            // 结构化任务事件（→ 任务动态）
	stealth        *core.Stealth                                        // 防风控：休息/夜间暂停/限速
	mistakes       *core.MistakeStore                                   // 错题本
	jobs           int                                                  // 单账号章节内任务点并发（plats.chaoxing_jobs）
	jobsFn         func() int                                           // 动态读取线程数（设置页修改后运行中项目立即生效）
	accountLimiter *cxAccountLimiter                                    // 跨课程任务共享的单账号任务点动态限流器（生产按 stateDir 共享）
	speedFn        func() float64                                       // 动态读取视频倍速
	videoLimiter   cxRateLimiter                                        // 单账号视频上报限速（账号间隔离）
	jobLimiter     cxRateLimiter                                        // 单账号任务点限速（账号间隔离）
	signCoursesFn  func(bool) ([]core.CourseRow, error)                 // 测试注入课程列表（生产走 Courses）
}

// SetStop 注入取消探测回调：返回 true 时刷课循环尽快退出，避免长视频无法取消。
func (s *Chaoxing) SetStop(stop func() bool) { s.stop = stop }

// SetJobs 设置单账号章节内任务点并发数（来自设置页“线程数”）。
func (s *Chaoxing) SetJobs(n int) {
	if n < 1 {
		n = 1
	}
	s.jobs = n
}

func (s *Chaoxing) SetJobsProvider(fn func() int)      { s.jobsFn = fn }
func (s *Chaoxing) SetSpeedProvider(fn func() float64) { s.speedFn = fn }

func (s *Chaoxing) currentSpeed() float64 {
	if s.speedFn != nil {
		if v := s.speedFn(); v > 0 {
			return v
		}
	}
	return 1.0
}

func (s *Chaoxing) chapterJobs() int {
	if s.jobsFn != nil {
		if n := s.jobsFn(); n >= 1 {
			return n
		}
	}
	if s.jobs < 1 {
		return 5 // 未注入设置时的旧行为兜底
	}
	return s.jobs
}

// Jobs 对外暴露单账号任务点线程数，供作业多线程准备复用同一配置。
func (s *Chaoxing) Jobs() int { return s.chapterJobs() }

// cxAccountLimiter 可按当前配置动态调整上限的账号级任务点限流器。
// 正在运行的任务每次 acquire 都读取最新 chapterJobs：设置页调大/调小立即生效。
type cxAccountLimiter struct {
	mu     sync.Mutex
	active int
	limit  func() int
}

func (l *cxAccountLimiter) acquire(stop func() bool) bool {
	for {
		if stop != nil && stop() {
			return false
		}
		n := l.limit()
		if n < 1 {
			n = 1
		}
		l.mu.Lock()
		if l.active < n {
			l.active++
			l.mu.Unlock()
			return true
		}
		l.mu.Unlock()
		time.Sleep(40 * time.Millisecond)
	}
}
func (l *cxAccountLimiter) release() {
	l.mu.Lock()
	if l.active > 0 {
		l.active--
	}
	l.mu.Unlock()
}

// 单账号跨课程任务共享的任务点并发限流器：同账号多门课同时刷时，
// 总任务点并发不超过当前设置线程数，且修改设置后无需重启/重启任务。
var cxAccountJobSems sync.Map // stateDir -> *cxAccountLimiter

func (s *Chaoxing) accountJobLimiter() *cxAccountLimiter {
	if strings.TrimSpace(s.stateDir) == "" {
		if s.accountLimiter == nil {
			s.accountLimiter = &cxAccountLimiter{limit: s.chapterJobs}
		}
		return s.accountLimiter
	}
	key := filepath.Clean(s.stateDir)
	if v, ok := cxAccountJobSems.Load(key); ok {
		return v.(*cxAccountLimiter)
	}
	lim := &cxAccountLimiter{limit: s.chapterJobs}
	actual, _ := cxAccountJobSems.LoadOrStore(key, lim)
	return actual.(*cxAccountLimiter)
}

// cancelled 统一探测取消信号。
func (s *Chaoxing) cancelled() bool { return s.stop != nil && s.stop() }

// NewChaoxing 创建服务并加载档案 cookie。
// slug 兼容：调用方可能传档案 slug 或 state 目录绝对路径。
func NewChaoxing(slug string) *Chaoxing {
	dir := ""
	if filepath.IsAbs(slug) && (filepath.Base(slug) == "state" || strings.HasSuffix(slug, string(filepath.Separator)+"state")) {
		dir = slug
		slug = filepath.Base(filepath.Dir(slug))
	}
	s := &Chaoxing{
		slug: slug, stateDir: dir, http: core.NewHttp(),
		videoLimiter: newCxRateLimiter(2000), jobLimiter: newCxRateLimiter(200),
	}
	for k, v := range cxBrowserHeaders {
		s.http.SetDefaultHeader(k, v)
	}
	s.reloadCookies()
	return s
}

// Http 暴露底层客户端（供验证码模块复用 cookie jar）。
func (s *Chaoxing) Http() *core.Http { return s.http }

// Configure 注入答题增强能力（AI/手动题库/预览回调），由 web 层调用。
func (s *Chaoxing) Configure(ai *AiAnswerClient, manual *core.ManualBank, preview func(map[string]interface{}), captcha *CxCaptcha, videoSink func(string, float64, int, int)) {
	s.ai, s.manual, s.preview, s.captcha, s.videoSink = ai, manual, preview, captcha, videoSink
}

// ---------- 内部数据结构 ----------

type courseInfo struct {
	CourseID string
	ClazzID  string
	CPI      string
	Title    string
}

type cxPoint struct {
	ID       string
	Title    string
	Finished bool
}

type cxJob struct {
	Type      string
	JobID     string
	Name      string
	ObjectID  string
	OtherInfo string
	JToken    string
	MID       string
	AID       string
	PlayTime  int64
	RT        string // property.rt
	AttDur    string // attDuration
	AttDurEnc string // attDurationEnc
	FaceEnc   string // videoFaceCaptureEnc
	WorkID    string // workid（章节检测）
	WorkEnc   string // card 顶层 enc（章节检测 api/work 取题用，Java workInfo.enc）
	CardID    string
	Property  map[string]interface{} // 卡片 property（直播 streamName/vdoid/liveId 用）
	KnowIDref string                 // property.knowledgeid（document/read 用）
	// 风控新增字段（协议 §3.4）：分段/考点剪辑视频的起止时间，决定 clipTime 与 enc 签名。
	StartTime             string    // property.startTime
	EndTime               string    // property.endTime
	RandomCaptureTime     string    // status/property.randomCaptureTime
	RandomCaptureTimeList string    // status/property.randomFaceCaptureTimeList
	FirstPlayFace         string    // firstPlayFace
	IsShowFaceCollect     string    // isShowFaceCollection
	SilentFaceCollect     string    // silentFaceCollect
	SupportHeartbeat      string    // supportHeartbeat
	EnableFastForward     string    // enableFastForward
	EnableSwitchWindow    string    // enableSwitchWindow
	VideoEnc              string    // videoEnc（getvideohotdata 用）
	CardNum               string    // cards 卡片序号 num（_confirm_end 只读复查用）
	KnowledgeID           string    // 章节 knowledgeid（_confirm_end 只读复查用）
	CardInfo              cxJobInfo // 该任务点所在 cards 页的 defaults（多任务点分页时每页 token 不同）
}

// StudyResult 对齐 chaoxing 的结果枚举。
type StudyResult int

const (
	resSuccess StudyResult = iota
	resError
	resForbidden
)

// ---------- chaoxing 常量（对齐 gc 模块） ----------

var (
	cxVideoHeaders = map[string]string{
		"Referer": "https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=2025-0725-1842",
	}
	cxAudioHeaders = map[string]string{
		"Referer": "https://mooc1.chaoxing.com/ananas/modules/audio/index_new.html?v=2025-0725-1842",
	}
	// THRESHOLD：对齐 gc.THRESHOLD=1（config.py）。
	cxThreshold = time.Second
	// 浏览器指纹头：学习通官方 gc.HEADERS 用 Chrome/118 + sec-ch-*，风控会校验客户端指纹。
	// 对齐 passport2-static/js/fanya/login.js 的 Header 集合（见协议总档 §5）。
	cxBrowserHeaders = map[string]string{
		"sec-ch-ua":          `"Chromium";v="118", "Google Chrome";v="118", "Not=A?Brand";v="99"`,
		"sec-ch-ua-mobile":   "?0",
		"sec-ch-ua-platform": `"Windows"`,
		"Sec-Fetch-Dest":     "document",
		"Sec-Fetch-Mode":     "navigate",
		"Sec-Fetch-Site":     "none",
	}
)

// ---------- 正则（包级复用） ----------

var (
	reDivAny     = regexp.MustCompile(`(?i)<div\b[^>]*class\s*=\s*["'][^"']*["'][^>]*>`)
	reInputTag   = regexp.MustCompile(`(?i)<input\b[^>]*>`)
	reAnchor     = regexp.MustCompile(`(?i)<a\b[^>]*href\s*=\s*["']([^"']*)["'][^>]*>`)
	reCourseName = regexp.MustCompile(`(?is)<span\b[^>]*class\s*=\s*["'][^"']*course-name[^"']*["'][^>]*>(.*?)</span>`)
	reNameTag    = regexp.MustCompile(`(?is)<span\b[^>]*class\s*=\s*["'][^"']*course-name[^"']*["'][^>]*>`)
	reTag        = regexp.MustCompile(`<[^>]+>`)
	reCPI        = regexp.MustCompile(`cpi=([^&]*)`)
	reCurID      = regexp.MustCompile(`(?i)\bid\s*=\s*["']cur(\d{1,20})["']`)
	reLiBlock    = regexp.MustCompile(`(?is)<li\b[^>]*>.*?</li>`)
	reFileList   = regexp.MustCompile(`(?is)<ul\b[^>]*class\s*=\s*["'][^"']*file-list[^"']*["'][^>]*>.*?</ul>`)
	reLiFileID   = regexp.MustCompile(`(?i)<li\b[^>]*\bfileid\s*=\s*["']([^"']*)["'][^>]*>`)
	reClickTitle = regexp.MustCompile(`(?is)<a\b[^>]*class\s*=\s*["'][^"']*clicktitle[^"']*["'][^>]*>(.*?)</a>`)
	// reMAArgAssign 锚定 "mArg = {" 赋值语句：cards 页内 mArg 出现 4 次，首个是 mArg = "";（干扰）。
	// 不能用非贪婪 \{.*?\} —— mArg JSON 内含 "};" 时会提前闭合（协议总档 §8.2⑤ / §任务点渲染 §5.2）。
	reMAArgAssign = regexp.MustCompile(`mArg\s*=\s*\{`)
	// reRT 对齐前端 otherInfo：rt_d→0.9，其余（-rt_1 / -rt_0.5 等小数）取字面值（协议 §8.2④）。
	reRT        = regexp.MustCompile(`-rt_([0-9.]+|d)`)
	reNodeID    = regexp.MustCompile(`nodeId_(.*?)-`)
	reAttrClass = regexp.MustCompile(`(?i)\bclass\s*=\s*["']([^"']*)["']`)
	reAttrValue = regexp.MustCompile(`(?i)\bvalue\s*=\s*["']([^"']*)["']`)
	reAttrType  = regexp.MustCompile(`(?i)\btype\s*=\s*["']([^"']*)["']`)
	reAttrID    = regexp.MustCompile(`(?i)\bid\s*=\s*["']([^"']*)["']`)
	reAttrTitle = regexp.MustCompile(`(?i)\btitle\s*=\s*["']([^"']*)["']`)
	// 章节检测 api/work 答题页 DOM（与课程作业 DOM 结构不同）。
	reQBlockStart = regexp.MustCompile(`(?s)<div\b[^>]*class="[^"]*singleQuesId[^"]*"[^>]*\bdata="(\d+)"[^>]*>`)
	reQTiMu       = regexp.MustCompile(`(?s)class="[^"]*TiMu[^"]*"[^>]*\bdata="([^"]*)"`)
	// 题干在内层 div.font-cxsecret（含加密字体），用整段去标签后取；Zy_TItle 外层兜底。
	reQTitleBlock = regexp.MustCompile(`(?s)<div\b[^>]*class="[^"]*font-cxsecret[^"]*"[^>]*>(.*?)</div>`)
	reQTitle      = regexp.MustCompile(`(?s)class="[^"]*Zy_TItle[^"]*"[^>]*>(.*?)</`)
	reQUl         = regexp.MustCompile(`(?s)<ul\b[^>]*>.*?</ul>`)
	reQLi         = regexp.MustCompile(`(?s)<li\b[^>]*aria-label=["']([^"']*)["'][^>]*>(.*?)</li>`)
	reQLiText     = regexp.MustCompile(`(?s)<li\b[^>]*>(.*?)</li>`)
)

// attr 从 HTML 标签里取属性值（兼容属性顺序）。
func attr(tag, name string) string {
	var re *regexp.Regexp
	switch strings.ToLower(name) {
	case "class":
		re = reAttrClass
	case "value":
		re = reAttrValue
	case "type":
		re = reAttrType
	case "id":
		re = reAttrID
	case "title":
		re = reAttrTitle
	case "href":
		re = reAnchor
	default:
		re = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\s*=\s*["']([^"']*)["']`)
	}
	if m := re.FindStringSubmatch(tag); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func cleanText(s string) string {
	return strings.TrimSpace(html.UnescapeString(reTag.ReplaceAllString(s, "")))
}

func cxPctDenom(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------- Cookie 持久化 ----------

func qrPath(slug, stateDir string) string {
	if stateDir != "" {
		return filepath.Join(stateDir, "qrcode_cx.png")
	}
	if !core.ValidSlug(slug) {
		return ""
	}
	return filepath.Join("profiles", slug, "state", "qrcode_cx.png")
}

// stateCookiePath 优先用构造时传入的 state 目录，否则按 profiles/<slug>/state 约定。
func stateCookiePath(slug, stateDir string) string {
	if stateDir != "" {
		return filepath.Join(stateDir, "chaoxing_cookies.txt")
	}
	if !core.ValidSlug(slug) {
		return ""
	}
	return filepath.Join("profiles", slug, "state", "chaoxing_cookies.txt")
}

// reloadCookies 读取 profiles/<slug>/state/chaoxing_cookies.txt（k=v;k=v）。
func (s *Chaoxing) reloadCookies() {
	b, err := os.ReadFile(stateCookiePath(s.slug, s.stateDir))
	if err != nil {
		return
	}
	for _, part := range strings.Split(strings.TrimSpace(string(b)), ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			s.http.SetCookie(strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1]))
		}
	}
}

// saveCookiesFor 写出 cookie 到指定 state 目录。
func saveCookiesFor(slug, stateDir string, h *core.Http) error {
	path := stateCookiePath(slug, stateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	c := h.Cookies()
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+c[k])
	}
	return os.WriteFile(path, []byte(strings.Join(parts, ";")), 0644)
}

// reCxMessageName 匹配 accountManage 页的昵称隐藏域（协议上游 get_name()）。
var reCxMessageName = regexp.MustCompile(`id="messageName"\s+value="([^"]*)"|value="([^"]*)"\s+id="messageName"`)

// fetchAndSaveCxNickname 登录后抓取学习通昵称并落盘，供账号卡片显示。
// 协议：GET passport2.chaoxing.com/mooc/accountManage，取 id="messageName" 的 value。
// 抓不到不视为登录失败，仅不显示昵称。
func fetchAndSaveCxNickname(slug, stateDir string, h *core.Http) {
	r, err := h.Get(passHost+"/mooc/accountManage", nil)
	if err != nil || !r.OK() {
		return
	}
	m := reCxMessageName.FindStringSubmatch(r.Body)
	if m == nil {
		return
	}
	nick := strings.TrimSpace(m[1])
	if nick == "" {
		nick = strings.TrimSpace(m[2])
	}
	if nick == "" || slug == "" || slug == "." || slug == ".." {
		return
	}
	if stateDir == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(stateDir, "chaoxing_nickname.txt"), []byte(nick), 0644)
}

// ---------- HTML 解析 ----------

// decodeCourseList 解析 courselistdata 返回的 div.course 列表。
func decodeCourseList(page string) []courseInfo {
	out := []courseInfo{}
	starts := []int{}
	for _, loc := range reDivAny.FindAllStringIndex(page, -1) {
		for _, tok := range strings.Fields(attr(page[loc[0]:loc[1]], "class")) {
			if strings.EqualFold(tok, "course") {
				starts = append(starts, loc[0])
				break
			}
		}
	}
	for i, st := range starts {
		en := len(page)
		if i+1 < len(starts) {
			en = starts[i+1]
		}
		seg := page[st:en]
		if strings.Contains(seg, "not-open-tip") {
			continue
		}
		var clazzID, courseID string
		for _, tag := range reInputTag.FindAllString(seg, -1) {
			cls := strings.ToLower(attr(tag, "class") + " " + attr(tag, "id"))
			if strings.Contains(cls, "clazzid") && clazzID == "" {
				clazzID = attr(tag, "value")
			} else if strings.Contains(cls, "courseid") && courseID == "" {
				courseID = attr(tag, "value")
			}
		}
		href, cpi := "", ""
		if m := reAnchor.FindStringSubmatch(seg); len(m) >= 2 {
			href = m[1]
		}
		if m := reCPI.FindStringSubmatch(href); len(m) >= 2 {
			cpi = m[1]
		}
		title := ""
		if tag := reNameTag.FindString(seg); tag != "" {
			title = attr(tag, "title")
		}
		if title == "" {
			if m := reCourseName.FindStringSubmatch(seg); len(m) >= 2 {
				title = cleanText(m[1])
			}
		}
		if clazzID != "" && courseID != "" {
			out = append(out, courseInfo{courseID, clazzID, cpi, title})
		}
	}
	return out
}

// decodeFolders 解析 interaction 页里的课程文件夹 id。
func decodeFolders(page string) []string {
	out := []string{}
	for _, ul := range reFileList.FindAllString(page, -1) {
		for _, m := range reLiFileID.FindAllStringSubmatch(ul, -1) {
			if m[1] != "" {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// balanceJSONObject 从 s 中的 '{'（起始下标 start）做花括号配平，跳过字符串字面量与转义，
// 返回完整 JSON 切片（含花括号）。协议 §8.2⑤：mArg JSON 内含 "};" 时非贪婪正则会提前截断。
func balanceJSONObject(s string, start int) string {
	if start < 0 || start >= len(s) || s[start] != '{' {
		return ""
	}
	depth, inStr, esc := 0, false, false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// extractMArg 提取 knowledge/cards 页面里的 mArg JSON。
// cards 页 mArg 出现多次（首个是 mArg = "";），必须锚定 "mArg = {" 再配平；
// 且不做全局删空格 —— 否则破坏 attachments.name 与 otherInfo 原样串（协议 §8.2⑤）。
func extractMArg(page string) map[string]interface{} {
	loc := reMAArgAssign.FindStringIndex(page)
	if loc == nil {
		return map[string]interface{}{}
	}
	open := strings.IndexByte(page[loc[0]:loc[1]], '{')
	if open < 0 {
		return map[string]interface{}{}
	}
	seg := balanceJSONObject(page, loc[0]+open)
	if seg == "" {
		return map[string]interface{}{}
	}
	return core.JObj(core.Parse(seg))
}

// checkboxValue 取章节 li 里 checkbox 的 value（knowledgeid）。
func checkboxValue(li string) string {
	for _, tag := range reInputTag.FindAllString(li, -1) {
		if strings.EqualFold(attr(tag, "type"), "checkbox") {
			if v := attr(tag, "value"); v != "" {
				return v
			}
		}
	}
	return ""
}

// pointTitle 取章节标题。
func pointTitle(li, fallback string) string {
	if m := reClickTitle.FindStringSubmatch(li); len(m) >= 2 {
		if t := cleanText(m[1]); t != "" {
			return t
		}
	}
	return fallback
}

// videosAllPassed cards 里 video/document/live 是否全部完成（workid 不计）。
func videosAllPassed(cardsHTML string) bool {
	vt, vp := 0, 0
	for _, o := range core.JArr(extractMArg(cardsHTML)["attachments"]) {
		card := core.JObj(o)
		switch strings.ToLower(core.JStr(card, "type")) {
		case "video", "document", "live":
			vt++
			if core.JBool(card["isPassed"]) {
				vp++
			}
		}
	}
	return vt > 0 && vp >= vt
}

// pendingWorkInfo 章节检测任务点的答题参数（供作业队列调用）。
type pendingWorkInfo struct {
	Title, WorkID, JobID, Enc, KToken string
}

// pendingWorks 从 cards mArg 中列出未完成的 workid 作业标题（兼容旧调用）。
func pendingWorks(cardsHTML string) []string {
	items := pendingWorkItems(cardsHTML)
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

// pendingWorkItems 列出未完成 workid 任务点及其答题参数。
func pendingWorkItems(cardsHTML string) []pendingWorkInfo {
	out := []pendingWorkInfo{}
	mArg := extractMArg(cardsHTML)
	ktoken := ""
	if def := core.JObj(mArg["defaults"]); len(def) > 0 {
		ktoken = core.JStr(def, "ktoken")
	}
	for _, o := range core.JArr(mArg["attachments"]) {
		card := core.JObj(o)
		if strings.ToLower(core.JStr(card, "type")) != "workid" || core.JBool(card["isPassed"]) {
			continue
		}
		prop := core.JObj(card["property"])
		title := core.JStr(prop, "title")
		if title == "" {
			title = core.JStr(prop, "name")
		}
		if title == "" {
			title = "测验"
		}
		wid := core.JStr(prop, "workid")
		if wid != "" {
			n := 8
			if len(wid) < n {
				n = len(wid)
			}
			title += " [" + wid[:n] + "]"
		}
		out = append(out, pendingWorkInfo{Title: title, WorkID: wid,
			JobID: core.JStr(card, "jobid"), Enc: core.JStr(card, "enc"), KToken: ktoken})
	}
	return out
}

func isLoginPage(page string) bool {
	lower := strings.ToLower(page)
	return strings.Contains(page, "passport2.chaoxing.com") || strings.Contains(lower, "login")
}

// ---------- 课程列表 / 进度 ----------

func studentCourseURL(courseID, clazzID, cpi string) string {
	return studentURL + "?courseid=" + courseID + "&clazzid=" + clazzID + "&cpi=" + cpi + "&ut=s"
}

func cardsPageURL(clazzID, courseID, knowID, cpi, num string) string {
	return cardsURL + "?clazzid=" + clazzID + "&courseid=" + courseID + "&knowledgeid=" + knowID +
		"&ut=s&cpi=" + cpi + "&v=2025-0424-1038-3&mooc2=1&num=" + num
}

// findInfo 优先用 CourseRow.Extra 里的 clazzId/cpi，缺失时回源列表查询。
func (s *Chaoxing) findInfo(key string, extra map[string]string) *courseInfo {
	if extra != nil {
		if cl := extra["clazzId"]; cl != "" {
			return &courseInfo{CourseID: key, ClazzID: cl, CPI: extra["cpi"]}
		}
	}
	r, err := s.http.PostForm(listURL, listBody, map[string]string{"Referer": listReferer})
	if err != nil {
		return nil
	}
	for _, c := range decodeCourseList(r.Body) {
		if c.CourseID == key {
			cp := c
			return &cp
		}
	}
	return nil
}

// VerifyLogin 登录态探测：courselistdata 一次，返回 VALID/EXPIRED/NONE。
func (s *Chaoxing) VerifyLogin() string {
	s.reloadCookies()
	if s.http.Cookie("_uid") == "" && s.http.Cookie("UID") == "" {
		return "NONE"
	}
	r, err := s.http.PostForm(listURL, listBody, map[string]string{"Referer": listReferer})
	if err == nil && r.OK() && !isLoginPage(r.Body) {
		return "VALID"
	}
	return "EXPIRED"
}

// Courses 列课程；deep=true 时额外统计章节视频进度。
func (s *Chaoxing) Courses(deep bool) ([]core.CourseRow, error) {
	s.reloadCookies()
	if s.http.Cookie("_uid") == "" && s.http.Cookie("UID") == "" {
		return nil, fmt.Errorf("学习通还没登录（缺少 _uid）")
	}
	r, err := s.http.PostForm(listURL, listBody, map[string]string{"Referer": listReferer})
	if err != nil {
		return nil, err
	}
	if !r.OK() || isLoginPage(r.Body) {
		return nil, fmt.Errorf("学习通 cookie 已失效（返回登录页）")
	}
	infos := decodeCourseList(r.Body)

	// 文件夹里的课程（不带 Referer）
	if inter, err := s.http.Get(interactionURL, nil); err == nil {
		for _, fid := range decodeFolders(inter.Body) {
			fb := "courseType=1&courseFolderId=" + fid + "&query=&superstarClass=0"
			if fr, err := s.http.PostForm(listURL, fb, nil); err == nil {
				infos = append(infos, decodeCourseList(fr.Body)...)
			}
		}
	}

	rows := make([]core.CourseRow, 0, len(infos))
	for _, c := range infos {
		total, done, status := 0, 0, "待统计"
		if deep {
			t, d, e := s.decodeVideoProgress(c.CourseID, c.ClazzID, c.CPI)
			if e != nil {
				status = "统计失败：" + e.Error()
			} else {
				total, done = t, d
				if total > 0 && done >= total {
					status = "视频已完成"
				} else if total > 0 {
					status = fmt.Sprintf("待刷视频 %d", total-done)
				} else {
					status = "无视频任务"
				}
			}
		}
		rows = append(rows, core.CourseRow{
			Platform: "chaoxing", Key: c.CourseID, Name: c.Title,
			Total: total, Done: done, Status: status,
			Extra: map[string]string{"clazzId": c.ClazzID, "cpi": c.CPI},
		})
	}
	return rows, nil
}

// chapterFinished 判定单个章节 li 是否为官方「已完成」态。
// 真实账号实测（2026-12-11）：章节 li 的 bntHoverTips 文案只有两种业务值——
//
//	<span class="bntHoverTips">已完成<i>      → 完成
//	<span class="bntHoverTips">N个待完成任务点<i> → 未完成
//
// 用 ">已完成<" 精确匹配，避免命中 <style> 里的 .bntHoverTips CSS 注释。
// 统计（decodeVideoProgress）与刷课（cxPoints）统一用此口径，消除两套判定的割裂。
func chapterFinished(li string) bool {
	own := chapterOwnSection(li)
	return strings.Contains(own, "bntHoverTips") && strings.Contains(own, ">已完成<")
}

var reCxZeroPoints = regexp.MustCompile(`class="catalog_points[^"]*"[^>]*>\s*0\s*<`)
var reChapterItemStart = regexp.MustCompile(`(?i)<div\b[^>]*class=["'][^"']*chapter_item[^"']*["'][^>]*>`)

// chapterOwnSection 去掉父章节 li 中嵌套的子章节列表，只保留节点自身状态。
// 学习通的树形章节目录用嵌套 <li> 表达父子关系，原 reLiBlock 会把父节点和第一个子节点
// 拼成一块：父节点空任务点会误读到子节点的 knowledgeJobCount / 已完成标记，子节点又被漏计。
func chapterOwnSection(li string) string {
	low := strings.ToLower(li)
	if i := strings.Index(low, "<ul"); i >= 0 {
		li, low = li[:i], low[:i]
	}
	if i := strings.Index(low, "<li"); i >= 0 {
		if j := strings.Index(low[i+3:], "<li"); j >= 0 {
			li = li[:i+3+j]
		}
	}
	return li
}

// chapterItems 按 chapter_item 起始节点切出每个章节自身片段（父/子节点都各自保留）。
func chapterItems(page string) []string {
	locs := reChapterItemStart.FindAllStringIndex(page, -1)
	out := make([]string, 0, len(locs))
	for i, loc := range locs {
		end := len(page)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		seg := chapterOwnSection(page[loc[0]:end])
		if reCurID.MatchString(seg) {
			out = append(out, seg)
		}
	}
	return out
}

// chapterHasNoTasks 识别教师未放入任何任务点的空章节（catalog_points_yi=0）。
// 新版章节若带 bntHoverTips/旧版进度标记/knowledgeJobCount 则不在此判定范围，
// 避免把有真实任务点但暂未完成的章节误判为可跳过。
func chapterHasNoTasks(li string) bool {
	own := chapterOwnSection(li)
	if strings.Contains(own, "bntHoverTips") || strings.Contains(own, "catalog_state") || strings.Contains(own, "knowledgeJobCount") {
		return false
	}
	return reCxZeroPoints.MatchString(own)
}

// decodeVideoProgress 统计章节完成进度。
// 口径与 cxPoints 对齐：以官方 li 的 bntHoverTips 文案为准（章节全部任务点完成才算完成）。
// 兼容旧版 li：无 bntHoverTips 时回退 catalog_state/icon_yiwanc 与 cards mArg 的 videosAllPassed。
func (s *Chaoxing) decodeVideoProgress(courseID, clazzID, cpi string) (int, int, error) {
	r, err := s.http.Get(studentCourseURL(courseID, clazzID, cpi), nil)
	if err != nil {
		return 0, 0, err
	}
	total, done := 0, 0
	for _, li := range chapterItems(r.Body) {
		total++
		// 新口径：bntHoverTips 文案精确判定（含"已完成"即完成，含"N个待完成任务点"即未完成）。
		if strings.Contains(li, "bntHoverTips") {
			if chapterFinished(li) {
				done++
			}
			continue
		}
		// 旧版 li 兼容：catalog_state + icon_yiwanc。
		if strings.Contains(li, "catalog_state") && strings.Contains(li, "icon_yiwanc") {
			done++
			continue
		}
		// 0 个任务点的空章节无可刷任务点，官方不显示已完成；按无需刷课处理，
		// 避免课程永远卡在 N/(N+空章节数)。
		if chapterHasNoTasks(li) {
			done++
			continue
		}
		if !strings.Contains(li, "knowledgeJobCount") {
			continue
		}
		knowID := checkboxValue(li)
		if knowID == "" {
			continue
		}
		cr, err := s.http.Get(cardsPageURL(clazzID, courseID, knowID, cpi, "0"), nil)
		if err == nil && videosAllPassed(cr.Body) {
			done++
		}
	}
	return total, done, nil
}
