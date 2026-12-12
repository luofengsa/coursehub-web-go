package platform

// 学习通（chaoxing）协议 Go 移植：课程列表、章节进度、刷课、作业扫描、账密/二维码登录。
// 对应 Java: ChaoxingService.java + core/CxLogin.java。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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
	slug      string
	stateDir  string // 若由 web 适配层传绝对路径，直接写到该目录
	http      *core.Http
	ai        *AiAnswerClient                                      // AI 答题（可选）
	manual    *core.ManualBank                                     // 手动题库（可选）
	preview   func(map[string]interface{})                         // 答题预览回调（可选）
	captcha   *CxCaptcha                                           // 验证码通关（可选）
	videoSink func(name string, pct float64, played, duration int) // 视频进度回调（可选）
	stop      func() bool                                          // 任务取消探测（可选，web 层绑定 task.Cancelled）
}

// SetStop 注入取消探测回调：返回 true 时刷课循环尽快退出，避免长视频无法取消。
func (s *Chaoxing) SetStop(stop func() bool) { s.stop = stop }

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
	s := &Chaoxing{slug: slug, stateDir: dir, http: core.NewHttp()}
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
	StartTime             string // property.startTime
	EndTime               string // property.endTime
	RandomCaptureTime     string // status/property.randomCaptureTime
	RandomCaptureTimeList string // status/property.randomFaceCaptureTimeList
	FirstPlayFace         string // firstPlayFace
	IsShowFaceCollect     string // isShowFaceCollection
	SilentFaceCollect     string // silentFaceCollect
	SupportHeartbeat      string // supportHeartbeat
	EnableFastForward     string // enableFastForward
	EnableSwitchWindow    string // enableSwitchWindow
	VideoEnc              string // videoEnc（getvideohotdata 用）
	CardNum               string // cards 卡片序号 num（_confirm_end 只读复查用）
	KnowledgeID           string // 章节 knowledgeid（_confirm_end 只读复查用）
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
	if !core.ValidSlug(slug) {
		slug = "default"
	}
	if stateDir != "" {
		return filepath.Join(stateDir, "qrcode_cx.png")
	}
	return filepath.Join("profiles", slug, "state", "qrcode_cx.png")
}

// stateCookiePath 优先用构造时传入的 state 目录，否则按 profiles/<slug>/state 约定。
func stateCookiePath(slug, stateDir string) string {
	if stateDir != "" {
		return filepath.Join(stateDir, "chaoxing_cookies.txt")
	}
	if !core.ValidSlug(slug) {
		slug = "default"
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
	return strings.Contains(li, "bntHoverTips") && strings.Contains(li, ">已完成<")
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
	for _, li := range reLiBlock.FindAllString(r.Body, -1) {
		if !reCurID.MatchString(li) {
			continue
		}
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

// ---------- 刷课 ----------

func (s *Chaoxing) cxPoints(courseID, clazzID, cpi string) ([]cxPoint, error) {
	r, err := s.http.Get(studentCourseURL(courseID, clazzID, cpi), nil)
	if err != nil {
		return nil, err
	}
	out := []cxPoint{}
	for _, li := range reLiBlock.FindAllString(r.Body, -1) {
		m := reCurID.FindStringSubmatch(li)
		if len(m) < 2 {
			continue
		}
		id := m[1]
		finished := chapterFinished(li)
		out = append(out, cxPoint{ID: id, Title: pointTitle(li, id), Finished: finished})
	}
	return out, nil
}

// jobInfo 对齐 chaoxing _extract_job_info：从 cards_data.defaults 提取。
type cxJobInfo struct {
	KToken   string
	MtEnc    string
	ReportTI int64 // reportTimeInterval
	DefEnc   string
	CardID   string
	CPI      string
	QnEnc    string
	KnowID   string
	NotOpen  bool
	Archived bool // defaults.isFiled==1 || state==1：前端不发上报，后端同理（协议 §8.3）
}

// extractJobInfo 从 mArg defaults 拿 ktoken/mtEnc/defenc/qnenc 等（章节检测提交用）。
func extractJobInfo(cardsData map[string]interface{}) cxJobInfo {
	ji := cxJobInfo{ReportTI: 60}
	def := core.JObj(cardsData["defaults"])
	if len(def) == 0 {
		return ji
	}
	ji.KToken = core.JStr(def, "ktoken")
	ji.MtEnc = core.JStr(def, "mtEnc")
	if v := core.JNum(def, "reportTimeInterval", 60); v > 0 {
		ji.ReportTI = int64(v)
	}
	ji.DefEnc = core.JStr(def, "defenc")
	ji.CardID = core.JStr(def, "cardid")
	ji.CPI = core.JStr(def, "cpi")
	ji.QnEnc = core.JStr(def, "qnenc")
	ji.KnowID = core.JStr(def, "knowledgeid")
	return ji
}

// jstrAny 从 card/property 两级取字符串字段（对齐 chaoxing 的 card.get / property.get 双查）。
func jstrAny(card, prop map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v := core.JStr(card, k); v != "" {
			return v
		}
	}
	if len(prop) > 0 {
		for _, k := range keys {
			if v := core.JStr(prop, k); v != "" {
				return v
			}
		}
	}
	return ""
}

// processReadTask 对齐 _process_read_task：job 为 None 时的阅读任务。
func processReadTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	knowID := jstrAny(card, prop, "knowledgeid")
	jtok := jstrAny(card, prop, "jtoken")
	if jobID == "" || jtok == "" {
		return nil
	}
	return &cxJob{Type: "read", JobID: jobID, JToken: jtok, OtherInfo: knowID,
		Name: jstrAny(card, prop, "name", "title")}
}

// processWorkTask 对齐 _process_work_task：章节检测。
func processWorkTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	workID := jstrAny(card, prop, "workid")
	if jobID == "" && workID == "" {
		return nil
	}
	return &cxJob{Type: "workid", JobID: jobID, WorkID: workID,
		ObjectID: jstrAny(card, prop, "objectId", "objectid"),
		JToken:   jstrAny(card, prop, "jtoken"),
		WorkEnc:  core.JStr(card, "enc"), // 章节检测 api/work 取题需要 card 顶层 enc
		Name:     jstrAny(card, prop, "title", "name")}
}

// processDocumentTask 对齐 _process_document_task。
func processDocumentTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	if jobID == "" {
		return nil
	}
	return &cxJob{Type: "document", JobID: jobID,
		ObjectID:  jstrAny(card, prop, "objectId", "objectid"),
		OtherInfo: core.JStr(card, "otherInfo"),
		JToken:    jstrAny(card, prop, "jtoken"),
		Name:      jstrAny(card, prop, "name", "title"),
		KnowIDref: jstrAny(card, prop, "knowledgeid")}
}

// processLiveTask 直播任务点（saveTimePc 观看时长上报）。
func processLiveTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	if jobID == "" {
		jobID = core.JStr(prop, "_jobid")
	}
	if jobID == "" {
		return nil // 无 jobid 就不下发无效请求（processJob 会用空 id 拼 URL）
	}
	return &cxJob{Type: "live", JobID: jobID,
		Name: jstrAny(card, prop, "title", "name"), Property: prop,
		ObjectID: jstrAny(card, prop, "objectId", "objectid")}
}

// processVideoTask 对齐 _process_video_task。
func processVideoTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	objID := jstrAny(card, prop, "objectId", "objectid")
	if jobID == "" || objID == "" {
		return nil
	}
	play, _ := strconv.ParseInt(core.JStr(card, "playTime"), 10, 64)
	return &cxJob{Type: "video", JobID: jobID, ObjectID: objID,
		Name:                  jstrAny(card, prop, "name"),
		OtherInfo:             core.JStr(card, "otherInfo"),
		MID:                   core.JStr(card, "mid"),
		AID:                   core.JStr(card, "aid"),
		PlayTime:              play,
		RT:                    jstrAny(card, prop, "rt"),
		AttDur:                jstrAny(card, prop, "attDuration"),
		AttDurEnc:             jstrAny(card, prop, "attDurationEnc"),
		FaceEnc:               jstrAny(card, prop, "videoFaceCaptureEnc"),
		StartTime:             jstrAny(card, prop, "startTime"),
		EndTime:               jstrAny(card, prop, "endTime"),
		RandomCaptureTime:     jstrAny(card, prop, "randomCaptureTime"),
		RandomCaptureTimeList: jstrAny(card, prop, "randomFaceCaptureTimeList"),
		FirstPlayFace:         jstrAny(card, prop, "firstPlayFace"),
		IsShowFaceCollect:     jstrAny(card, prop, "isShowFaceCollection"),
		SilentFaceCollect:     jstrAny(card, prop, "silentFaceCollect"),
		SupportHeartbeat:      jstrAny(card, prop, "supportHeartbeat"),
		EnableFastForward:     jstrAny(card, prop, "enableFastForward"),
		EnableSwitchWindow:    jstrAny(card, prop, "enableSwitchWindow"),
		VideoEnc:              jstrAny(card, prop, "videoEnc")}
}

// processAttachmentCards 对齐 _process_attachment_cards：按 type 分派、otherInfo 按 & split。
// 修复（真实刷课实测）：原逻辑「job==null 无条件走 read」会把 document(pptx/pdf) 任务点
// 误判为 read → 走 /job/readv2 返回 illegal params。实测 attachment type=document 且 job=null
// 但有顶层 jobid+jtoken，前端 isJob()==true，应走 /job/document。故改为按 type 优先分派，
// 仅当 type 缺失且顶层 jobid 为空时才回退 read（协议「文档任务点协议」§2.2/§5.4）。
func processAttachmentCards(cards []interface{}) []cxJob {
	out := []cxJob{}
	for _, o := range cards {
		card := core.JObj(o)
		if core.JBool(card["isPassed"]) {
			continue
		}
		// otherInfo 取 & 前第一段（chaoxing: Fixing other info... split('&')[0]）
		if oi := core.JStr(card, "otherInfo"); strings.Contains(oi, "&") {
			card["otherInfo"] = strings.SplitN(oi, "&", 2)[0]
		}
		typ := strings.ToLower(core.JStr(card, "type"))
		var job *cxJob
		switch typ {
		case "video":
			job = processVideoTask(card)
		case "live":
			job = processLiveTask(card)
		case "document":
			job = processDocumentTask(card)
		case "workid":
			job = processWorkTask(card)
		case "read":
			job = processReadTask(card)
		default:
			// type 缺失/null：仅当无顶层 jobid 时按 read 兜底（对齐 chaoxing 的 job==None→read）。
			if strings.TrimSpace(core.JStr(card, "jobid")) == "" {
				job = processReadTask(card)
			}
		}
		if job != nil {
			out = append(out, *job)
		}
	}
	return out
}

// decodeCourseCard 对齐 decode_course_card：返回任务列表 + job_info（含 notOpen）。
func (s *Chaoxing) decodeCourseCard(page string) ([]cxJob, cxJobInfo) {
	if strings.Contains(page, "章节未开放") {
		return []cxJob{}, cxJobInfo{NotOpen: true}
	}
	// 不再 ReplaceAll(page," ","")：会破坏 attachments.name 与 otherInfo 原样串（协议 §8.2⑤）。
	// 用锚定 "mArg = {" + 花括号配平，避免 JSON 内含 "};" 时非贪婪正则提前截断。
	loc := reMAArgAssign.FindStringIndex(page)
	if loc == nil {
		return []cxJob{}, cxJobInfo{}
	}
	open := strings.IndexByte(page[loc[0]:loc[1]], '{')
	if open < 0 {
		return []cxJob{}, cxJobInfo{}
	}
	seg := balanceJSONObject(page, loc[0]+open)
	if seg == "" {
		return []cxJob{}, cxJobInfo{}
	}
	cardsData := core.JObj(core.Parse(seg))
	if len(cardsData) == 0 {
		return []cxJob{}, cxJobInfo{}
	}
	info := extractJobInfo(cardsData)
	// defaults 归档/结课短路：前端 isFiled==1 || state==1 直接 return 不发上报（协议 §8.3）。
	if def := core.JObj(cardsData["defaults"]); len(def) > 0 {
		if int(core.JNum(def, "isFiled", 0)) == 1 || int(core.JNum(def, "state", 0)) == 1 {
			info.Archived = true
		}
	}
	jobs := processAttachmentCards(core.JArr(cardsData["attachments"]))
	return jobs, info
}

// getJobs 展开章节 cards（num=0..6）里的未完成任务点；同时回收 job_info（以最后一次为准）。
func (s *Chaoxing) getJobs(courseID, clazzID, cpi, pointID string) ([]cxJob, cxJobInfo) {
	out := []cxJob{}
	var info cxJobInfo
	for _, num := range []string{"0", "1", "2", "3", "4", "5", "6"} {
		r, err := s.http.Get(cardsPageURL(clazzID, courseID, pointID, cpi, num), nil)
		if err != nil {
			continue
		}
		jobs, ji := s.decodeCourseCard(r.Body)
		if ji.NotOpen {
			info.NotOpen = true
		}
		if ji.Archived {
			info.Archived = true // 聚合：任一卡片的 defaults 归档即短路整章上报
		}
		if ji.KToken != "" || ji.QnEnc != "" {
			prevArchived := info.Archived
			info = ji
			info.NotOpen = false
			info.Archived = info.Archived || prevArchived
		}
		for j := range jobs {
			if jobs[j].CardNum == "" {
				jobs[j].CardNum = num
			}
			if jobs[j].KnowledgeID == "" {
				jobs[j].KnowledgeID = pointID
			}
		}
		out = append(out, jobs...)
	}
	return out, info
}

// confirmEnd 到结尾后确认完成（对齐 XueXiTong-Plus/_confirm_end）：
// 3/6/12s 各只读查一次卡片，再补报一次结尾，等 5s 再查一次。
// 绝不连续多次上报 isdrag=4 —— 那是触发验证码的主因。
func (s *Chaoxing) confirmEnd(job cxJob, course courseInfo, dtoken string, duration int64,
	mediaType string, h map[string]string) bool {
	for _, wait := range []int{3, 6, 12} {
		if s.cancelled() {
			return false
		}
		time.Sleep(time.Duration(wait) * time.Second)
		if s.cardPassed(course, job) {
			return true
		}
	}
	// 最后补报一次结尾（>=21s 后），而非反复上报。
	passed, _ := s.videoProgressLog(job, course, dtoken, duration, duration, mediaType, h, 4)
	if !passed {
		time.Sleep(5 * time.Second)
		return s.cardPassed(course, job)
	}
	return true
}

// cardPassed 只读查任务点卡片是否显示已完成（对齐 XueXiTong-Plus/_card_state）。
// 结尾确认时优先用它，避免重复上报 isdrag=4 触发验证码。
func (s *Chaoxing) cardPassed(course courseInfo, job cxJob) bool {
	if job.CardNum == "" || job.KnowledgeID == "" {
		return false
	}
	r, err := s.http.Get(cardsPageURL(course.ClazzID, course.CourseID, job.KnowledgeID, course.CPI, job.CardNum), nil)
	if err != nil || !r.OK() {
		return false
	}
	mArg := extractMArg(r.Body)
	for _, o := range core.JArr(mArg["attachments"]) {
		m := core.JObj(o)
		if core.JStr(m, "jobid") == job.JobID || core.JStr(m, "objectid") == job.ObjectID {
			return core.JBool(m["isPassed"])
		}
	}
	return false
}

// cxClipTime 对齐官方 MoocPlayer：clipTime = (startTime||'0') + '_' + (endTime||duration)。
// 分段/考点剪辑视频配置了 startTime/endTime 时不能再写死 0_duration，否则 enc 签名不一致（协议总档 §3.2）。
func cxClipTime(job cxJob, durationSec int64) string {
	start := job.StartTime
	if start == "" {
		start = "0"
	}
	end := job.EndTime
	if end == "" {
		end = strconv.FormatInt(durationSec, 10)
	}
	return start + "_" + end
}

// cxEnc 学习通视频签名（get_enc）。最后一签是 clipTime（默认 0_duration），随 startTime/endTime 变化。
func cxEnc(clazzID, userid, jobID, objectID string, playingSec, durationSec int64, clipTime string) string {
	if clipTime == "" {
		clipTime = "0_" + strconv.FormatInt(durationSec, 10)
	}
	raw := fmt.Sprintf("[%s][%s][%s][%s][%d][d_yHJ!$pdA~5][%d][%s]",
		clazzID, userid, jobID, objectID, playingSec*1000, durationSec*1000, clipTime)
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// getUID 对齐 chaoxing get_uid：_uid → UID，都没有则空。
func (s *Chaoxing) getUID() string {
	if v := s.http.Cookie("_uid"); v != "" {
		return v
	}
	return s.http.Cookie("UID")
}

// getFID 对齐 chaoxing get_fid：cookie fid，缺省 1024。
func (s *Chaoxing) getFID() string {
	if v := s.http.Cookie("fid"); v != "" {
		return v
	}
	return "1024"
}

// cxRateLimiter 对齐 XXT/chaoxing RateLimiter：base=max(last_call+interval-now,0)+random(min,max)，保证最小间隔。
type cxRateLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	lastCall time.Time
}

func newCxRateLimiter(intervalMS int) cxRateLimiter {
	return cxRateLimiter{interval: time.Duration(intervalMS) * time.Millisecond}
}

func (r *cxRateLimiter) limit(minMS, maxMS int) {
	r.mu.Lock()
	now := time.Now()
	base := r.lastCall.Add(r.interval).Sub(now)
	if base < 0 {
		base = 0
	}
	d := base
	if maxMS > minMS {
		d += time.Duration(minMS+rand.Intn(maxMS-minMS+1)) * time.Millisecond
	} else if minMS > 0 {
		d += time.Duration(minMS) * time.Millisecond
	}
	r.lastCall = now.Add(d)
	r.mu.Unlock()
	if d > 0 {
		time.Sleep(d)
	}
}

var cxVideoLimiter = newCxRateLimiter(2000) // video_log_limiter=RateLimiter(2)
var cxJobLimiter = newCxRateLimiter(200)    // rate_limiter=RateLimiter(0.5)，其他接口较松

// videoProgressLog 对齐 chaoxing video_progress_log：
// GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}
// params: clazzId, playingTime, duration, clipTime=0_{duration}, objectId, otherInfo,
//
//	courseId, jobid, userid, isdrag(首次探测=4/循环=3), view=pc, enc, dtype={Video|Audio}, rt, _t
//
// 附加：videoFaceCaptureEnc/attDuration/attDurationEnc + 本轮复核的风控字段（有值才带）。
func (s *Chaoxing) videoProgressLog(job cxJob, course courseInfo, dtoken string,
	duration, playingTime int64, mediaType string, headers map[string]string, isdrag int) (bool, int) {
	cxVideoLimiter.limit(0, 2000)
	// clipTime 对齐官方 MoocPlayer(startTime/endTime)，enc 用同一 clipTime 动态签。
	clipTime := cxClipTime(job, duration)
	enc := cxEnc(course.ClazzID, s.getUID(), job.JobID, job.ObjectID, playingTime, duration, clipTime)
	q := url.Values{}
	q.Set("clazzId", course.ClazzID)
	q.Set("playingTime", strconv.FormatInt(playingTime, 10))
	q.Set("duration", strconv.FormatInt(duration, 10))
	q.Set("clipTime", clipTime)
	q.Set("objectId", job.ObjectID)
	q.Set("otherInfo", job.OtherInfo)
	q.Set("courseId", course.CourseID)
	q.Set("jobid", job.JobID)
	q.Set("userid", s.getUID())
	q.Set("isdrag", strconv.Itoa(isdrag))
	q.Set("view", "pc")
	q.Set("enc", enc)
	q.Set("dtype", mediaType)
	if job.FaceEnc != "" {
		q.Set("videoFaceCaptureEnc", job.FaceEnc)
	}
	if job.AttDur != "" {
		q.Set("attDuration", job.AttDur)
	}
	if job.AttDurEnc != "" {
		q.Set("attDurationEnc", job.AttDurEnc)
	}
	// 风控新增字段：人脸抓拍/静默抓拍/心跳（协议总档 §3.4，有值才带，避免引入无谓参数）。
	for k, v := range map[string]string{
		"randomCaptureTime":         job.RandomCaptureTime,
		"randomFaceCaptureTimeList": job.RandomCaptureTimeList,
		"firstPlayFace":             job.FirstPlayFace,
		"isShowFaceCollection":      job.IsShowFaceCollect,
		"silentFaceCollect":         job.SilentFaceCollect,
		"supportHeartbeat":          job.SupportHeartbeat,
		"enableFastForward":         job.EnableFastForward,
		"enableSwitchWindow":        job.EnableSwitchWindow,
	} {
		if v != "" {
			q.Set(k, v)
		}
	}

	doReq := func(rtVal string) (core.Resp, error) {
		qq := cloneValues(q)
		qq.Set("rt", rtVal)
		qq.Set("_t", strconv.FormatInt(time.Now().UnixMilli(), 10))
		u := "https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/" + course.CPI + "/" + dtoken + "?" + qq.Encode()
		resp, err := s.http.Get(u, headers)
		if err == nil && (resp.Status == 403 || strings.Contains(resp.Body, "验证码") || strings.Contains(resp.Body, "validate")) {
			// 验证码自动通关（对齐 chaoxing perform_request 的 CxCaptcha）
			if s.captcha != nil && s.captcha.Available() {
				for ci := 0; ci < 3; ci++ {
					if s.captcha.TryPass() {
						break
					}
				}
			}
			// 对齐 chaoxing perform_request：检测验证码后带原参数重试一次。
			cxVideoLimiter.limit(500, 2000)
			qq.Set("_t", strconv.FormatInt(time.Now().UnixMilli(), 10))
			u = "https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/" + course.CPI + "/" + dtoken + "?" + qq.Encode()
			resp2, err2 := s.http.Get(u, headers)
			if err2 == nil {
				resp = resp2
			} else {
				err = err2
			}
		}
		return resp, err
	}

	var resp core.Resp
	var err error
	// rt 取值顺序：job.RT（页面下发 mArg.rt 优先）→ otherInfo 抠 -rt_X → 缺省轮询 [0.9, 1]。
	// 协议 §8.2④ / §7 差异修正：-rt_d→0.9，其余（-rt_1/-rt_0.5 等）取字面值，不再写死为 "1"。
	rtVal := strings.TrimSpace(job.RT)
	if rtVal == "" {
		if m := reRT.FindStringSubmatch(job.OtherInfo); len(m) >= 2 {
			if m[1] == "d" {
				rtVal = "0.9"
			} else {
				rtVal = m[1]
			}
		}
	}
	if rtVal != "" {
		resp, err = doReq(rtVal)
	} else {
		lastStatus := 0
		for _, tryRT := range []string{"0.9", "1"} {
			resp, err = doReq(tryRT)
			if err != nil {
				continue
			}
			lastStatus = resp.Status
			if resp.Status == 200 {
				passed := core.JBool(core.JObj(core.Parse(resp.Body))["isPassed"])
				if passed {
					return true, 200
				}
				// 200 但未通过：该 rt 不匹配，继续尝试下一个候选（原实现在此提前 return 漏掉 "1"）。
				continue
			}
			if resp.Status != 403 {
				break
			}
		}
		return false, lastStatus
	}
	if err != nil {
		return false, 0
	}
	if resp.Status == 200 {
		return core.JBool(core.JObj(core.Parse(resp.Body))["isPassed"]), 200
	}
	return false, resp.Status
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vals := range v {
		for _, x := range vals {
			out.Add(k, x)
		}
	}
	return out
}

// refreshAfterForbidden 对齐 _recover_after_forbidden：更新 cookie 后重新拉 status 拿新 dtoken。
// 源码：SessionManager.update_cookies() → _refresh_video_status()；失败时 relogin_if_needed() 后再拉一次。
func (s *Chaoxing) refreshAfterForbidden(job cxJob, headers map[string]string, mediaType string) (string, int64, int64, bool) {
	s.reloadCookies() // 对齐 SessionManager.update_cookies()
	fetch := func() (string, int64, int64, bool) {
		u := "https://mooc1.chaoxing.com/ananas/status/" + job.ObjectID + "?k=" + s.getFID() + "&flag=normal&ro=0"
		r, err := s.http.Get(u, headers)
		if err != nil || r.Status != 200 {
			return "", 0, 0, false
		}
		o := core.JObj(core.Parse(r.Body))
		if core.JStr(o, "status") != "success" {
			return "", 0, 0, false
		}
		dur := int64(core.JNum(o, "duration", 0))
		pt := int64(core.JNum(o, "playTime", -1)) // status 返回 playTime 时用它
		return core.JStr(o, "dtoken"), dur, pt, true
	}
	if d, dur, pt, ok := fetch(); ok {
		return d, dur, pt, true
	}
	// 源码 relogin_if_needed：cookie 失效则重登录（Go 端无法自动重登，仅重载后重试一次）。
	s.reloadCookies()
	if d, dur, pt, ok := fetch(); ok {
		return d, dur, pt, true
	}
	// 协议 §1.8 / KB：ananas/status 宽松仍返回数据，但 multimedia/log 稳定 403 = 登录态过期。
	// 强校验字段 vc3/uf/p_auth_token 缺任一，明确提示重新登录，而不是让用户困惑进度不动。
	missing := []string{}
	for _, k := range []string{"vc3", "uf", "p_auth_token"} {
		if s.http.Cookie(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		log.Printf("[chaoxing] 学习通登录态已失效（缺少强校验 cookie: %s），请用账号密码重新登录", strings.Join(missing, ","))
	}
	return "", 0, 0, false
}

// studyVideo 对齐 chaoxing study_video：先瞬时探测，再次数递增模拟观看，403 刷新重试，Video 失败回退 Audio。
func (s *Chaoxing) studyVideo(job cxJob, course courseInfo, speed float64, mediaType string) StudyResult {
	h := cxVideoHeaders
	if mediaType == "Audio" {
		h = cxAudioHeaders
	}
	u := "https://mooc1.chaoxing.com/ananas/status/" + job.ObjectID + "?k=" + s.getFID() + "&flag=normal&ro=0"
	st, err := s.http.Get(u, h)
	if err != nil {
		return resError
	}
	so := core.JObj(core.Parse(st.Body))
	if core.JStr(so, "status") != "success" {
		return resError
	}
	dtoken := core.JStr(so, "dtoken")
	duration := int64(core.JNum(so, "duration", 0))
	playTime := job.PlayTime / 1000
	if dtoken == "" || duration <= 0 {
		return resError
	}
	if speed <= 0 {
		speed = 1
	}
	var lastLogTime int64                 // 源码 last_log_time = 0
	waitTime := int64(30 + rand.Intn(61)) // random.uniform(30, 90)
	lastIter := time.Now()
	forbiddenRetry := 0
	const maxForbiddenRetry = 2

	// XXT _study_video 1282-1316：开头按平台记录的 play_time 上报（isdrag=3），不伪造瞬间完成。
	passed, state := s.videoProgressLog(job, course, dtoken, duration, playTime, mediaType, h, 3)
	if passed {
		return resSuccess
	}
	if state != 200 && state != 403 {
		return resError
	}
	// 平台记录已到结尾但未确认：先只读查卡片，不行再报一次 isdrag=4（XXT 1294-1302）。
	if playTime >= duration-5 {
		passed = s.cardPassed(course, job)
		if !passed {
			passed, _ = s.videoProgressLog(job, course, dtoken, duration, duration, mediaType, h, 4)
		}
		if passed {
			return resSuccess
		}
		// 已到结尾仍不确认：反复报"看完了"不会被接受，从头重看并补报 0 进度（XXT 1303-1313）。
		playTime = 0
		passed, _ = s.videoProgressLog(job, course, dtoken, duration, 0, mediaType, h, 3)
		lastIter = time.Now()
		if passed {
			return resSuccess
		}
	}
	lastLogTime = playTime

	for !passed {
		if s.cancelled() {
			return resForbidden // 任务已取消，尽快退出长视频循环
		}
		if playTime-lastLogTime >= waitTime || playTime == duration {
			atEnd := playTime >= duration
			drag := 0 // XXT 1332：播放中 isdrag=0
			if atEnd {
				drag = 4
			}
			passed, state = s.videoProgressLog(job, course, dtoken, duration, playTime, mediaType, h, drag)
			if state == 403 {
				if forbiddenRetry >= maxForbiddenRetry {
					return resForbidden
				}
				forbiddenRetry++
				time.Sleep(time.Duration(2+rand.Intn(3)) * time.Second) // random.uniform(2, 4)
				// 源码 939：_recover_after_forbidden → 刷新元数据，失败即 ERROR。
				nd, ndur, npt, ok := s.refreshAfterForbidden(job, h, mediaType)
				if !ok || nd == "" || ndur <= 0 {
					return resError
				}
				dtoken, duration = nd, ndur
				if npt > 0 {
					playTime = npt
				}
				continue
			}
			if !passed && state != 200 {
				return resError
			}
			if !passed && atEnd {
				// 参考语义：到结尾未确认=待确认（SUCCESS，补漏时再看），不判失败、不连续上报 isdrag=4。
				if s.confirmEnd(job, course, dtoken, duration, mediaType, h) {
					passed = true
					break
				}
				return resSuccess // 任务待确认：整章继续，末尾补漏会再看
			}
			waitTime = int64(30 + rand.Intn(61))
			lastLogTime = playTime
		}
		if passed {
			break
		}
		// 源码 966-968：dt 为浮点，play_time 可累加小数，min(duration, play_time+dt)。
		now := time.Now()
		dt := now.Sub(lastIter).Seconds() * speed
		lastIter = now
		playTime += int64(dt)
		if playTime > duration {
			playTime = duration
		}
		if s.videoSink != nil && duration > 0 {
			pct := float64(playTime) * 100 / float64(duration)
			if pct > 100 {
				pct = 100
			}
			s.videoSink(job.Name, pct, int(playTime), int(duration))
		}
		time.Sleep(cxThreshold)
	}
	if s.videoSink != nil {
		s.videoSink(job.Name, 100, int(duration), int(duration))
	}
	return resSuccess
}

// processJob 对齐 chaoxing process_job：video→Audio 回退，document/workid/read 分派。
func (s *Chaoxing) processJob(job cxJob, course courseInfo, ji cxJobInfo, pointID string, speed float64) StudyResult {
	switch job.Type {
	case "live":
		prop := job.Property
		uid := s.http.Cookie("_uid")
		if uid == "" {
			uid = s.http.Cookie("UID")
		}
		li := LiveInfo{Name: job.Name,
			StreamName: core.JStr(prop, "streamName"), Vdoid: core.JStr(prop, "vdoid"),
			LiveID: core.JStr(prop, "liveId"), JobID: job.JobID,
			KnowledgeID: ji.KnowID}
		ok := NewLiveService(s.http, func(level, msg string) {}).Watch(li, course, uid, nil)
		if ok {
			return resSuccess
		}
		return resError
	case "video":
		r := s.studyVideo(job, course, speed, "Video")
		if r == resError || r == resForbidden {
			// 对齐 chaoxing：当前任务非视频任务，尝试音频解码
			r = s.studyVideo(job, course, speed, "Audio")
		}
		return r
	case "document":
		return s.studyDocument(job, course, ji, pointID)
	case "workid":
		return s.studyWork(job, course, ji)
	case "read":
		return s.studyRead(job, course, ji, pointID)
	default:
		return resError
	}
}

// cxBizRejected 保守判定业务失败回执：只识别明确失败信号，避免误杀未知的成功格式。
// 对齐盘点报告 §3 缺口 1：不能把 HTTP 200 直接当业务成功。
func cxBizRejected(body string) bool {
	if isLoginPage(body) {
		return true
	}
	low := strings.ToLower(body)
	for _, kw := range []string{
		"验证码", "validate", "\"status\":false", "\"success\":false",
		"\"result\":false", "保存失败", "提交失败", "任务点未完成",
	} {
		if strings.Contains(low, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// cxJobComplete 文档/阅读任务点的通用完成上报（GET，无签名）。
// 协议「文档任务点协议」：端点是 /mooc-ans/job/{document|readv2}，必带
// jobid(顶层) + jtoken(顶层) + knowledgeid + courseid + clazzid 五项且互相绑定；
// checkMicroTopic=true / microTopicId / courseEngineInfo=false 为前端固定附带；
// 判成功只看 JSON 的 status 布尔，不按字节数或 msg 文案（未完成态文案未知）。
func (s *Chaoxing) cxJobComplete(kind string, job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	// 顶层 jobid 为空 = 前端不上报（协议：isJob() 恒 false），跳过属正常，返回成功。
	if strings.TrimSpace(job.JobID) == "" {
		return resSuccess
	}
	// jobid 有但 jtoken 缺 = 数据异常，上报必然 illegal params，明确报错而非静默当完成。
	if strings.TrimSpace(job.JToken) == "" {
		return resError
	}
	know := ji.KnowID // 优先用 defaults.knowledgeid，协议 §8.3 比从 otherInfo 抠更稳
	if know == "" {
		know = pointID
		if kind == "document" {
			if m := reNodeID.FindStringSubmatch(job.OtherInfo); len(m) >= 2 {
				know = m[1]
			}
			if job.KnowIDref != "" {
				know = job.KnowIDref
			}
		} else if job.OtherInfo != "" {
			know = job.OtherInfo
		}
	}
	q := url.Values{}
	q.Set("jobid", job.JobID)
	q.Set("knowledgeid", know)
	q.Set("jtoken", job.JToken)
	q.Set("courseid", course.CourseID)
	q.Set("clazzid", course.ClazzID)
	q.Set("checkMicroTopic", "true")
	q.Set("microTopicId", "")
	q.Set("courseEngineInfo", "false")
	u := "https://mooc1.chaoxing.com/mooc-ans/job/" + kind + "?" + q.Encode()
	// 协议：Referer 可省，但携带同章 studentstudy 更稳妥；document 用 pdf 模块来源。
	referer := "https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=" + url.QueryEscape(know) +
		"&courseId=" + url.QueryEscape(course.CourseID) + "&clazzid=" + url.QueryEscape(course.ClazzID) +
		"&cpi=" + url.QueryEscape(course.CPI) + "&mooc2=1"
	if kind == "document" {
		referer = "https://mooc1.chaoxing.com/ananas/modules/pdf/index.html?v=2025-0424-1038"
	}
	r, err := s.http.Get(u, map[string]string{"Referer": referer})
	if err != nil || r.Status != 200 || cxBizRejected(r.Body) {
		return resError
	}
	// 只看 status 布尔（已完成/刚完成都为 true；illegal params 为 false）。
	o := core.JObj(core.Parse(r.Body))
	if core.JBool(o["status"]) || core.JStr(o, "status") == "true" {
		return resSuccess
	}
	return resError
}

// studyDocument 对齐 chaoxing study_document：/mooc-ans/job/document。
func (s *Chaoxing) studyDocument(job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	return s.cxJobComplete("document", job, course, ji, pointID)
}

// studyRead 对齐 chaoxing study_read：/mooc-ans/job/readv2（read 类型与 document 同构）。
func (s *Chaoxing) studyRead(job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	return s.cxJobComplete("readv2", job, course, ji, pointID)
}

// studyWork 对齐 chaoxing study_work：章节检测任务（workid）。
// 走完整答题链（api/work 取题 + addStudentWorkNew 提交）；失败即报错，不用空页面假装完成。
func (s *Chaoxing) studyWork(job cxJob, course courseInfo, ji cxJobInfo) StudyResult {
	if job.WorkID == "" && job.JobID == "" {
		return resSuccess // 无 workid 不是检测任务
	}
	if s.submitCxWorkByBank(job, course, ji) {
		return resSuccess
	}
	// 不再用 studentstudyAjax 空页面假装成功：实测它并不让章节检测变完成，
	// 只是掩盖真实失败（提交失败/取题被封）。明确返回错误让上层重试/报告。
	return resError
}

// cxQuestion 章节检测题目（对齐 xuexitongplus/decode.decode_questions_info）。
type cxQuestion struct {
	ID, Code, Title string
	Opts            []string
}

// parseCxQuestions 解析 api/work 答题页：返回表单字段、题目列表、是否无需作答。
// 对齐 xuexitongplus/decode.py:513-612（div.singleQuesId + TiMu[data] + Zy_TItle + ul li + 字体解码）。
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

// submitCxWorkByBank 学习通章节检测完整答题链（对齐 Java WorkAnswerService.answer / 协议 KB·新 8）。
// 取题：GET /mooc-ans/api/work（api=1, workId 去 work- 前缀, jobid, ktoken, cpi, enc…）
// → HTML DOM（div.singleQuesId + 字体反混淆）→ 题库/手动/AI 查答案
// → POST /mooc-ans/work/addStudentWorkNew（原样表单字段 + answer<id> + pyFlag）。
// 端点被封（403/无权限）时明确报错，不回退"假装完成"，避免误导。
func (s *Chaoxing) submitCxWorkByBank(job cxJob, course courseInfo, ji cxJobInfo) bool {
	// 权威参考始终以 jobid 去 work- 前缀作为 workId；workid 仅兜底（两者可能不同）。
	wid := strings.TrimPrefix(job.JobID, "work-")
	if wid == "" {
		wid = strings.TrimPrefix(job.WorkID, "work-")
	}
	if wid == "" {
		return false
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
		return false
	}
	page := r.Body
	// 服务端拒绝/无题：403 无权限页 / [3004] 门禁 / 教师未创建 → 明确失败，不假装完成。
	if r.Status == 403 || strings.Contains(page, "没有权限") || strings.Contains(page, "[3004]") ||
		strings.Contains(page, "温馨提示") {
		log.Printf("[chaoxing] 章节检测取题被服务端拒绝（403/门禁），当前账号环境无法作答：%s", job.Name)
		return false
	}
	form, questions, noNeed := parseCxQuestions(page)
	if noNeed {
		return true // 教师未创建/已批阅 = 服务端说无需作答
	}
	if os.Getenv("CX_WORK_DEBUG") == "1" {
		log.Printf("[chaoxing] api/work debug questions=%d hasSingleQuesId=%v hasTiMu=%v hasForm=%v",
			len(questions), strings.Contains(page, "singleQuesId"), strings.Contains(page, "TiMu"), strings.Contains(page, "<form"))
	}
	if len(questions) == 0 {
		return true // 无题 = 服务端无需作答
	}
	// 查答案：题库 → 手动 → AI。
	qtype := func(code string) int {
		switch code {
		case "0":
			return 1
		case "1":
			return 2
		case "2":
			return 3
		case "3":
			return 14
		default:
			return 1
		}
	}
	raw := make([]string, len(questions))
	for i, q := range questions {
		raw[i] = BankQuery(q.Title, qtype(q.Code), "")
		if raw[i] == "" && s.manual != nil {
			raw[i] = s.manual.Get(q.Title)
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
				}
			}
		}
	}
	if s.preview != nil {
		pq := []map[string]interface{}{}
		for i, q := range questions {
			pq = append(pq, core.M("title", q.Title, "answer", raw[i]))
		}
		s.preview(core.M("title", job.Name, "total", len(questions), "questions", pq, "phase", "已填答案"))
	}
	ids := []string{}
	for i, q := range questions {
		ans := normalizeWorkAnswer(q.Code, raw[i])
		if ans == "" {
			// 题型兜底：判断题(3)用 true（选项 data=true），其它用选项字母 A。
			if q.Code == "3" {
				ans = "true"
			} else {
				ans = "A"
			}
		}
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
	resp, err := s.http.PostForm(postURL, form.Encode(),
		map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "https://mooc1.chaoxing.com", "Referer": "https://mooc1.chaoxing.com/"})
	if os.Getenv("CX_WORK_DEBUG") == "1" {
		log.Printf("[chaoxing] work submit debug status=%d body=%s url=%s", resp.Status, shortStr(resp.Body, 200), postURL)
		log.Printf("[chaoxing] work submit form=%s", shortStr(form.Encode(), 800))
	}
	if err != nil || !resp.OK() {
		return false
	}
	return core.JBool(core.JObj(core.Parse(resp.Body))["status"]) ||
		strings.Contains(resp.Body, `"status":true`) || strings.Contains(resp.Body, `"status":1`)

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
func (s *Chaoxing) studyEmptypage(course courseInfo, chapterID, title string) StudyResult {
	q := url.Values{}
	q.Set("courseId", course.CourseID)
	q.Set("clazzid", course.ClazzID)
	q.Set("chapterId", chapterID)
	q.Set("cpi", course.CPI)
	q.Set("verificationcode", "")
	q.Set("mooc2", "1")
	q.Set("microTopicId", "0")
	q.Set("editorPreview", "0")
	u := "https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax?" + q.Encode()
	r, err := s.http.Get(u, nil)
	if err != nil || r.Status != 200 {
		return resError
	}
	return resSuccess
}

// processChapter 对齐 chaoxing process_chapter：限速 + 5 线程并发处理 job，任一失败即 ERROR。
func (s *Chaoxing) processChapter(course courseInfo, p cxPoint, speed float64) StudyResult {
	if s.cancelled() {
		return resForbidden
	}
	cxJobLimiter.limit(0, 200) // random_time=True, random_min=0, random_max=0.2
	jobs, ji := s.getJobs(course.CourseID, course.ClazzID, course.CPI, p.ID)
	if s.cancelled() {
		return resForbidden
	}
	if ji.NotOpen {
		return resForbidden
	}
	// defaults.isFiled==1 || state==1：前端不发上报，后端直接判完成，避免无谓请求。
	if ji.Archived {
		return resSuccess
	}
	if len(jobs) == 0 {
		return resSuccess
	}
	const maxWorkers = 5
	sem := make(chan struct{}, maxWorkers)
	results := make([]StudyResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, job cxJob) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = s.processJob(job, course, ji, p.ID, speed)
		}(i, j)
	}
	wg.Wait()
	for _, r := range results {
		if r == resError || r == resForbidden {
			return resError
		}
	}
	return resSuccess
}

// Brush 刷课：遍历课程 → 未完成章节 → 任务点，对齐 chaoxing worker_thread 重试队列。
func (s *Chaoxing) Brush(rows []core.CourseRow, cb func(name string, pct float64, detail string)) error {
	s.reloadCookies()
	donePoints, totalPoints := 0, 0
	failures := []error{}
	const maxTries = 3
	speed := 1.0 // 学习通不建议倍速（记忆：学习通不建议倍速但是可以多线程）
	for _, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			cb(row.Name, 100, "跳过：找不到课程信息")
			continue
		}
		points, err := s.cxPoints(info.CourseID, info.ClazzID, info.CPI)
		if err != nil {
			cb(row.Name, 100, "章节读取失败："+err.Error())
			failures = append(failures, fmt.Errorf("%s 章节读取：%w", row.Name, err))
			continue
		}
		pending := []cxPoint{}
		for _, p := range points {
			if !p.Finished {
				pending = append(pending, p)
			}
		}
		cb(row.Name, 0, fmt.Sprintf("待刷 %d 章节", len(pending)))
		for i, p := range pending {
			totalPoints++
			tries := 0
			result := resError
			for tries < maxTries {
				result = s.processChapter(*info, p, speed)
				if result == resSuccess {
					break
				}
				tries++
				if result == resForbidden {
					cb(row.Name, 0, "章节未开启："+p.Title+"，跳过")
					break
				}
				cb(row.Name, 0, fmt.Sprintf("重试 %s (%d/%d)", p.Title, tries, maxTries))
			}
			ok := result == resSuccess
			if ok {
				donePoints++
			} else {
				failures = append(failures, fmt.Errorf("%s 章节 %s 未完成", row.Name, p.ID))
			}
			detail := p.Title + " ✓"
			if !ok {
				detail = p.Title + " 未完成"
			}
			cb(row.Name, float64(i+1)*100/float64(cxPctDenom(1, len(pending))), detail)
		}
	}
	cb("完成", 100, fmt.Sprintf("学习通刷课结束 %d/%d 章节", donePoints, totalPoints))
	return errors.Join(failures...)
}

// ---------- 作业扫描 ----------

// ScanHomework 扫描章节里未完成的 workid 任务点。
func (s *Chaoxing) ScanHomework() []core.HomeworkItem {
	out := []core.HomeworkItem{}
	s.reloadCookies()
	rows, err := s.Courses(false)
	if err != nil {
		return out
	}
	for ci, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			continue
		}
		r, err := s.http.Get(studentCourseURL(info.CourseID, info.ClazzID, info.CPI), nil)
		if err != nil {
			continue
		}
		for _, li := range reLiBlock.FindAllString(r.Body, -1) {
			if !reCurID.MatchString(li) || !strings.Contains(li, "knowledgeJobCount") {
				continue
			}
			knowID := checkboxValue(li)
			if knowID == "" {
				continue
			}
			title := pointTitle(li, knowID)
			cr, err := s.http.Get(cardsPageURL(info.ClazzID, info.CourseID, knowID, info.CPI, "0"), nil)
			if err != nil {
				continue
			}
			for _, hw := range pendingWorkItems(cr.Body) {
				out = append(out, core.HomeworkItem{
					Platform: "chaoxing", Course: row.Name, Name: title + " · " + hw.Title,
					State: "待完成", Key: "cx:" + info.CourseID + ":" + knowID + ":" + hw.Title,
					CourseIndex: ci + 1,
					Extra: map[string]string{
						"courseId": info.CourseID, "clazzId": info.ClazzID, "cpi": info.CPI,
						"knowledgeid": knowID, "workId": hw.WorkID, "jobid": hw.JobID, "enc": hw.Enc,
						"ktoken": hw.KToken,
					},
				})
			}
		}
	}
	// 课程「作业」标签页（workEnc → mooc2/work/list）
	out = append(out, s.scanCourseHomework(rows)...)
	return out
}

// scanCourseHomework 扫描课程作业标签页（XueXiTong-Plus api/homework.py）。
func (s *Chaoxing) scanCourseHomework(rows []core.CourseRow) []core.HomeworkItem {
	out := []core.HomeworkItem{}
	for ci, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			continue
		}
		// 协议 35 号 E1：stucoursemiddle 会 302 到 mooc2-ans/mycourse/stu，workEnc 在最终落点页。
		// core.Http.Get 的自动跟随在跨域名时拿到的是 38985B 中间页（不含 workEnc），必须手动跟随。
		cp, err := s.http.GetFollowCookies("https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid="+url.QueryEscape(info.CourseID)+
			"&clazzid="+url.QueryEscape(info.ClazzID)+"&ismooc2=1&v=2", 6)
		if err != nil || cp.Status != 200 || !strings.Contains(cp.Body, "workEnc") {
			continue
		}
		workEnc, realCpi := "", info.CPI
		// 隐藏域格式：id="workEnc" name="workEnc" value="<32hex>"
		if m := regexp.MustCompile(`(?s)(?:id|name)="workEnc"[^>]{0,120}?value="([0-9a-f]{32})"`).FindStringSubmatch(cp.Body); len(m) >= 2 {
			workEnc = m[1]
		}
		if workEnc == "" {
			if i := strings.Index(cp.Body, "workEnc"); i >= 0 {
				seg := cp.Body[i:]
				if j := strings.Index(seg, "value=\""); j >= 0 && j < 200 {
					seg = seg[j+7:]
					if k := strings.Index(seg, "\""); k > 0 {
						workEnc = seg[:k]
					}
				}
			}
		}
		if cpiIdx := strings.Index(cp.Body, "name=\"cpi\""); cpiIdx >= 0 {
			seg := cp.Body[cpiIdx:]
			if j := strings.Index(seg, "value=\""); j >= 0 && j < 200 {
				seg = seg[j+7:]
				if k := strings.Index(seg, "\""); k > 0 {
					realCpi = seg[:k]
				}
			}
		}
		if workEnc == "" {
			continue
		}
		lr, err := s.http.Get("https://mooc1.chaoxing.com/mooc-ans/mooc2/work/list?courseId="+url.QueryEscape(info.CourseID)+
			"&classId="+url.QueryEscape(info.ClazzID)+"&cpi="+url.QueryEscape(realCpi)+"&ut=s&enc="+url.QueryEscape(workEnc), nil)
		if err != nil || !lr.OK() {
			continue
		}
		// 正则解析 <li data="...work/task...">…overHidden2…status…</li>
		liRe := regexp.MustCompile(`(?s)<li[^>]*data="([^"]*/work/task[^"]*)"[^>]*>(.*?)</li>`)
		for _, m := range liRe.FindAllStringSubmatch(lr.Body, -1) {
			data, inner := m[1], m[2]
			title := ""
			if tm := regexp.MustCompile(`(?s)class="[^"]*overHidden2[^"]*"[^>]*>(.*?)</`).FindStringSubmatch(inner); len(tm) > 1 {
				title = stripTagsGo(tm[1])
			}
			state := ""
			if sm := regexp.MustCompile(`(?s)class="[^"]*status[^"]*"[^>]*>(.*?)</`).FindStringSubmatch(inner); len(sm) > 1 {
				state = stripTagsGo(sm[1])
			}
			// 对齐 XueXiTong-Plus api/homework.py 的 DONE_MARKS / CLOSED_MARKS：
			// 这些状态都不是待做作业，避免把待批阅/互评/已关闭项目误列入作业队列。
			if title == "" || containsAnyStr(state, "已完成", "待批阅", "已批阅", "已交", "已提交", "互评",
				"已截止", "已过期", "已结束", "已关闭", "截止") {
				continue
			}
			q, _ := url.Parse(data)
			pv := q.Query()
			workID, answerID, enc := pv.Get("workId"), pv.Get("answerId"), pv.Get("enc")
			if workID == "" {
				continue
			}
			extra := map[string]string{"workId": workID, "answerId": answerID, "enc": enc,
				"url": data, "courseId": info.CourseID, "clazzId": info.ClazzID, "cpi": realCpi}
			out = append(out, core.HomeworkItem{Platform: "chaoxing", Course: row.Name, Name: title,
				State: state, Key: "cxhw:" + info.CourseID + ":" + workID, CourseIndex: ci + 1, Extra: extra})
		}
	}
	return out
}

func stripTagsGo(s string) string {
	s = regexp.MustCompile(`(?s)<[^>]+>`).ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// containsAnyStr 判断字符串是否包含任一子串。
func containsAnyStr(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// 作业标签页扫描结束

// ---------- 账密登录 ----------

// pkcs7 填充（AES 块 16 字节，等价 Java PKCS5Padding）。
func pkcs7Pad(raw []byte) []byte {
	pad := aes.BlockSize - len(raw)%aes.BlockSize
	return append(append([]byte{}, raw...), bytes.Repeat([]byte{byte(pad)}, pad)...)
}

// aesEncrypt 学习通 AES-128-CBC key=iv，输出 Base64。
func aesEncrypt(plain string) (string, error) {
	block, err := aes.NewCipher([]byte(aesKey))
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plain))
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(aesKey)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

// LoginPassword 账密登录并保存 cookie。
func LoginPassword(slug, user, pass, stateDir string) (bool, string) {
	if strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" {
		return false, "账号或密码为空"
	}
	uname, err := aesEncrypt(strings.TrimSpace(user))
	if err != nil {
		return false, "AES 加密失败：" + err.Error()
	}
	pwd, err := aesEncrypt(strings.TrimSpace(pass))
	if err != nil {
		return false, "AES 加密失败：" + err.Error()
	}
	body := "fid=-1&uname=" + url.QueryEscape(uname) + "&password=" + url.QueryEscape(pwd) +
		"&refer=https%3A%2F%2Fi.chaoxing.com&t=true&forbidotherlogin=0" +
		"&validate=&doubleFactorLogin=0&independentId=0"
	h := core.NewHttp()
	// 登录也需带官方浏览器指纹头（sec-ch-*），与刷课 client 一致，避免风控。
	for k, v := range cxBrowserHeaders {
		h.SetDefaultHeader(k, v)
	}
	r, err := h.PostForm(passHost+"/fanyalogin", body, map[string]string{
		"Referer": passHost + "/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com",
	})
	if err != nil {
		return false, err.Error()
	}
	o := core.JObj(core.Parse(r.Body))
	// 双因子：status=true 但会话未完成，不能当成功保存（协议总档 §1.6）。
	tf2 := core.JStr(o, "twoFactorLoginPCUrl")
	if core.JBool(o["containTwoFactorLogin"]) || tf2 != "" {
		return false, "需要双因子二次校验，请在浏览器完成：" + tf2
	}
	if !core.JBool(o["status"]) {
		return false, core.JStr(o, "msg2")
	}
	if err := saveCookiesFor(slug, stateDir, h); err != nil {
		return true, "登录成功（cookie 保存失败：" + err.Error() + "）"
	}
	return true, "登录成功"
}

// ---------- 二维码登录 ----------

// CxQRSession 学习通二维码登录会话（避免与智慧树 QRSession 冲突）。
type CxQRSession struct {
	mu           sync.RWMutex
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	StateDir     string `json:"-"`
	Platform     string `json:"platform"`
	QR           string `json:"qr"` // base64 PNG
	State        string `json:"state"`
	Message      string `json:"message"`
	TwoFactorURL string `json:"twoFactorUrl"` // 双因子二次校验跳转地址（need2fa 时透给前端）
	Created      time.Time
	done         chan struct{}
	doneOnce     sync.Once
}

func (q *CxQRSession) Done() <-chan struct{} { return q.done }

func (q *CxQRSession) finish() {
	if q.done != nil {
		q.doneOnce.Do(func() { close(q.done) })
	}
}

// maxCxQRSessions 限制学习通二维码轮询会话数量，避免反复启动登录堆积 goroutine。
const maxCxQRSessions = 32

func (q *CxQRSession) set(state, message, qr string) {
	q.mu.Lock()
	terminal := false
	if state != "" {
		q.State = state
		terminal = state == "success" || state == "failed" || state == "expired"
	}
	if message != "" {
		q.Message = message
	}
	if qr != "" {
		q.QR = qr
	}
	q.mu.Unlock()
	if terminal {
		q.finish()
	}
}

func (q *CxQRSession) snapshot() CxQRSession {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return CxQRSession{ID: q.ID, Slug: q.Slug, StateDir: q.StateDir, Platform: q.Platform,
		QR: q.QR, State: q.State, Message: q.Message, TwoFactorURL: q.TwoFactorURL}
}

// set2FA 记录双因子跳转地址，不改终态（登录尚未完成，仍需手机二次校验）。
func (q *CxQRSession) set2FA(url string) {
	q.mu.Lock()
	q.TwoFactorURL = url
	q.mu.Unlock()
}

var cxQRSessions sync.Map // map[string]*CxQRSession
var cxQRSessionsMu sync.Mutex

// StartCxQR 发起学习通二维码登录，等待二维码就绪后返回会话。
func StartCxQR(slug, stateDir string) (*CxQRSession, error) {
	id := "CXQ" + randomUUID()
	s := &CxQRSession{ID: id, Slug: slug, StateDir: stateDir, Platform: "chaoxing", State: "waiting", Created: time.Now(), done: make(chan struct{})}
	// 清理超过 10 分钟或已到终态的旧会话，并通知后台轮询退出。
	cutoff := time.Now().Add(-10 * time.Minute)
	var stale []interface{}
	cxQRSessions.Range(func(key, val interface{}) bool {
		old, ok := val.(*CxQRSession)
		if !ok {
			return true
		}
		old.mu.RLock()
		terminal := old.State == "success" || old.State == "failed" || old.State == "expired"
		old.mu.RUnlock()
		if terminal || old.Created.Before(cutoff) {
			old.finish()
			stale = append(stale, key)
		}
		return true
	})
	for _, key := range stale {
		cxQRSessions.Delete(key)
	}
	// 达上限时淘汰最早创建的会话，避免长期运行堆积 goroutine。
	cxQRSessionsMu.Lock()
	defer cxQRSessionsMu.Unlock()
	for {
		var count int
		var oldestKey interface{}
		var oldest *CxQRSession
		cxQRSessions.Range(func(key, val interface{}) bool {
			count++
			old, ok := val.(*CxQRSession)
			if ok && (oldest == nil || old.Created.Before(oldest.Created)) {
				oldestKey, oldest = key, old
			}
			return true
		})
		if count < maxCxQRSessions || oldest == nil {
			break
		}
		oldest.finish()
		cxQRSessions.Delete(oldestKey)
	}
	cxQRSessions.Store(id, s)
	go runCXQR(s)
	for i := 0; i < 80; i++ {
		snap := s.snapshot()
		if snap.QR != "" || snap.State != "waiting" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	snap := s.snapshot()
	return &snap, nil
}

// PollCxQR 按 id 查询学习通二维码登录状态。
func PollCxQR(id string) *CxQRSession {
	v, ok := cxQRSessions.Load(id)
	if !ok {
		return nil
	}
	s, ok := v.(*CxQRSession)
	if !ok {
		return nil
	}
	snap := s.snapshot()
	return &snap
}

// StartQR 发起学习通二维码登录（web 适配层调用），等待二维码就绪。
func StartQR(slug, stateDir string) (*CxQRSession, error) { return StartCxQR(slug, stateDir) }

// PollQR 统一分发：CXQ 前缀为学习通，其余为智慧树，统一返回 *QRSession。
func PollQR(id string) *QRSession {
	if len(id) >= 3 && id[:3] == "CXQ" {
		if c := PollCxQR(id); c != nil {
			return &QRSession{ID: c.ID, Slug: c.Slug, Platform: c.Platform,
				QR: c.QR, State: c.State, Message: c.Message}
		}
		return nil
	}
	return pollZhsQR(id)
}

// extractInput 兼容 value/id 两种顺序、双/单引号、属性换行等写法。
// 线上页面样例：<input type="hidden" value="fd3265c4..." id="uuid"/>
var (
	reInputValueBeforeID = map[string]*regexp.Regexp{}
	reInputIDBeforeValue = map[string]*regexp.Regexp{}
)

func inputFieldRe(field string, valueFirst bool) *regexp.Regexp {
	if re := inputFieldReCache(field, valueFirst); re != nil {
		return re
	}
	q := regexp.QuoteMeta(field)
	var re *regexp.Regexp
	if valueFirst {
		re = regexp.MustCompile(`(?is)<input\b[^>]*\bvalue\s*=\s*["']([^"']+)["'][^>]*\bid\s*=\s*["']` + q + `["']`)
	} else {
		re = regexp.MustCompile(`(?is)<input\b[^>]*\bid\s*=\s*["']` + q + `["'][^>]*\bvalue\s*=\s*["']([^"']+)["']`)
	}
	if valueFirst {
		reInputValueBeforeID[field] = re
	} else {
		reInputIDBeforeValue[field] = re
	}
	return re
}

func inputFieldReCache(field string, valueFirst bool) *regexp.Regexp {
	if valueFirst {
		return reInputValueBeforeID[field]
	}
	return reInputIDBeforeValue[field]
}

func extractInput(page, field string) string {
	if m := inputFieldRe(field, true).FindStringSubmatch(page); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	if m := inputFieldRe(field, false).FindStringSubmatch(page); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// extractTokenFromScript 兜底：从 var enc = "xxx"; var uuid = "xxx"; 提取令牌。
func extractTokenFromScript(page, field string) string {
	re := regexp.MustCompile(`(?m)\b(?:var\s+)?` + regexp.QuoteMeta(field) + `\s*=\s*["']([0-9a-zA-Z_-]{16,})["']`)
	if m := re.FindStringSubmatch(page); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func parseLoginTokens(page string) (uuid, enc string) {
	uuid = extractInput(page, "uuid")
	enc = extractInput(page, "enc")
	if uuid == "" {
		uuid = extractTokenFromScript(page, "uuid")
	}
	if enc == "" {
		enc = extractTokenFromScript(page, "enc")
	}
	return
}

// fetchBytes 带登录 cookie 下载二维码原图（二进制）。
func fetchBytes(u, cookie string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxQRBytes = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxQRBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxQRBytes {
		return nil, fmt.Errorf("二维码响应超过 %d 字节上限", maxQRBytes)
	}
	return b, nil
}

func fetchQR(h *core.Http, s *CxQRSession, uuid string) error {
	u := passHost + "/createqr?uuid=" + url.QueryEscape(uuid) + "&fid=-1"
	b, err := fetchBytes(u, h.CookieHeader())
	if err != nil {
		return err
	}
	path := qrPath(s.Slug, s.StateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		_ = os.WriteFile(path, b, 0644)
	}
	s.set("", "", base64.StdEncoding.EncodeToString(b))
	return nil
}

// runCXQR 登录页取 uuid+enc → 二维码 → 轮询 getauthstatus/v2。
func runCXQR(s *CxQRSession) {
	// 会话在进入后台前就已被清理时直接退出。
	select {
	case <-s.Done():
		return
	default:
	}
	h := core.NewHttp()
	slug := s.snapshot().Slug
	stateDir := s.snapshot().StateDir
	defer func() {
		if r := recover(); r != nil {
			s.set("failed", fmt.Sprint(r), "")
		}
	}()
	// newPage 对齐官方 location.reload()：重新拉登录页取一对新的 uuid/enc 并重画二维码。
	// type=6（客户端取消）/ type=7（出错）官方都是刷新登录页重取，而不是终止（协议总档 §1.5）。
	// 直接把取到的令牌写回外层 uuid/enc，保证「画的码」与「轮询的令牌」始终同一对。
	uuid, encVal := "", ""
	newPage := func() bool {
		page, err := h.Get(passHost+"/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com", nil)
		if err != nil {
			return false
		}
		u, e := parseLoginTokens(page.Body)
		if u == "" || e == "" {
			return false
		}
		if err := fetchQR(h, s, u); err != nil {
			return false
		}
		uuid, encVal = u, e
		return true
	}
	newPageWithState := func(state, msg string) bool {
		if !newPage() {
			return false
		}
		s.set(state, msg, "")
		return true
	}

	if !newPage() {
		s.set("failed", "无法获取登录令牌或二维码", "")
		return
	}

	// refreshQR 调官方 /refreshQRCode 取新 uuid/enc 并重画二维码（type=2/7 用）。
	refreshQR := func() bool {
		rr, err := h.PostForm(passHost+"/refreshQRCode", "", nil)
		if err == nil {
			ro := core.JObj(core.Parse(rr.Body))
			nu, ne := core.JStr(ro, "uuid"), core.JStr(ro, "enc")
			if nu != "" {
				uuid, encVal = nu, ne
			}
		}
		if uuid == "" || encVal == "" {
			return newPage()
		}
		return fetchQR(h, s, uuid) == nil
	}

	for i := 0; i < 50; {
		// 会话被清理/终态时及时退出，不再继续轮询。
		select {
		case <-s.Done():
			return
		case <-time.After(3 * time.Second):
		}
		i++ // 每次轮询计数（刷新二维码时归零）
		form := "enc=" + url.QueryEscape(encVal) + "&uuid=" + url.QueryEscape(uuid) +
			"&doubleFactorLogin=0&forbidotherlogin=0"
		r, err := h.PostForm(passHost+"/getauthstatus/v2", form,
			map[string]string{"Referer": passHost + "/login"})
		if err != nil {
			continue
		}
		// getauthstatus/v2 返回两种情况：{status:true,...} 或 {status:false,data:{type:...}}
		root := core.JObj(core.Parse(r.Body))
		d := core.JObj(root["data"])
		if core.JBool(root["status"]) || core.JBool(d["status"]) {
			// 双因子：官方跳 twoFactorLoginPCUrl，此时会话尚未完成，不能当成功保存。
			tf2 := core.JStr(root, "twoFactorLoginPCUrl")
			if tf2 == "" {
				tf2 = core.JStr(d, "twoFactorLoginPCUrl")
			}
			if core.JBool(root["containTwoFactorLogin"]) || core.JBool(d["containTwoFactorLogin"]) || tf2 != "" {
				s.set2FA(tf2)
				s.set("need2fa", "需要双因子二次校验", "")
				return // 等前端引导用户走双因子页，不落 cookie
			}
			// 官方成功后会跳 data.url 完成票据兑换/落地，先访问一次再存 cookie。
			dataURL := core.JStr(root, "url")
			if dataURL == "" {
				dataURL = core.JStr(d, "url")
			}
			if dataURL != "" {
				if strings.HasPrefix(dataURL, "/") {
					dataURL = passHost + dataURL
				}
				if strings.HasPrefix(dataURL, "http") {
					_, _ = h.Get(dataURL, nil) // 忽略跳转页内容，只为让服务端种完整会话 cookie
				}
			}
			if err := saveCookiesFor(slug, stateDir, h); err != nil {
				s.set("failed", "cookie 保存失败："+err.Error(), "")
				return
			}
			s.set("success", "登录成功", "")
			return
		}
		typ := core.JNum(d, "type", 0)
		if typ == 0 {
			typ = core.JNum(root, "type", 0)
		}
		switch typ {
		case 4:
			nick := core.JStr(d, "nickname")
			if nick == "" {
				nick = core.JStr(root, "nickname")
			}
			msg := "已扫码，请在手机确认"
			if nick != "" {
				msg = "已扫码：" + nick + "，请在手机确认"
			}
			s.set("scanned", msg, "")
		case 6:
			// 官方 location.reload() 重取 uuid/enc，不是「已取消/过期」终止。
			if !newPageWithState("waiting", "已取消，二维码已刷新，请重新扫码") {
				s.set("failed", "刷新二维码失败", "")
				return
			}
		case 7:
			// 官方：提示 mes 后调 refreshQRCode 取新码（不是重拉 login 页）。
			msg := core.JStr(d, "mes")
			if msg == "" {
				msg = core.JStr(root, "mes")
			}
			if msg == "" {
				msg = "扫码出错，正在刷新二维码"
			}
			if !refreshQR() {
				s.set("failed", "刷新二维码失败", "")
				return
			}
			i = 0 // 官方刷新后重置轮询计数
			s.set("waiting", msg, "")
		case 2:
			// 官方：停表+c=0+refreshQRCode。
			if !refreshQR() {
				s.set("expired", "二维码失效", "")
				return
			}
			i = 0
			s.set("waiting", "已刷新二维码", "")
		}
	}
	s.set("expired", "二维码超时", "")
}
