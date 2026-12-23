// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

// icve.go —— 智慧职教（icve）完整刷课协议。
//
// 参考本地 icve-multi 项目的实测协议，覆盖三套后台：
//   - SPOC / 职教云：zjy2.icve.com.cn/prod-api，POST spoc/studyRecord（AES-128-ECB）
//   - MOOC 学院：ai.icve.com.cn/prod-api，POST course/studyRecord（明文 JSON）
//   - 资源库：zyk.icve.com.cn/prod-api，PUT teacher/studyRecord/（明文 JSON，末尾斜杠必需）
//
// 登录支持两种凭据：sso 票（UUID，用 auth/passLogin 换票）或已经换好的 JWT（直接作 Bearer）。
// 三个域分别换票：zjy2 为主 token，AI 域用 X-AI-Token，资源库域用 ZYK token 覆盖 Authorization。

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"coursehub/internal/core"
)

const (
	// PORTAL 旧门户域名（保留给兼容逻辑）。
	PORTAL = "https://www.icve.com.cn/prod-api"
	// AI AI 学院 / MOOC 域。
	AI = "https://ai.icve.com.cn/prod-api"
	// ZJY2 SPOC / 职教云域。
	ZJY2 = "https://zjy2.icve.com.cn/prod-api"
	// ZYK 资源库域。
	ZYK = "https://zyk.icve.com.cn/prod-api"

	icveSpoc     = "spoc"
	icveMooc     = "mooc"
	icveResource = "resource"
)

// Icve 智慧职教服务，持有三个域的换票结果和独立 HTTP 客户端。
type Icve struct {
	http *core.Http
	slug string

	// 凭据：ssoToken 是原始 sso 票；token 是 zjy2 主域 access_token。
	ssoToken string
	token    string
	aiToken  string
	zykToken string
	stuID    string
	userName string

	// 域名基址（单测可替换为本地假平台）。
	zjyBase string
	aiBase  string
	zykBase string

	aiTried  bool
	zykTried bool

	// MOOC 心跳端点缓存（命中后只发成功过的那个，避免每次重试 5 个端点）。
	moocAPICache string
	lastError    string

	// 上报参数（默认与参考项目一致：5 秒一跳、0.12 秒间隔、时长兜底 600 秒）。
	beatDelay    time.Duration
	retryDelay   time.Duration
	timeFactor   float64
	step         float64
	videoSeconds float64
	docSeconds   float64
	durCache     map[string]float64
}

// NewIcve 创建智慧职教服务实例。
func NewIcve() *Icve {
	return &Icve{
		http:         core.NewHttp(),
		zjyBase:      ZJY2,
		aiBase:       AI,
		zykBase:      ZYK,
		beatDelay:    120 * time.Millisecond,
		retryDelay:   1500 * time.Millisecond,
		timeFactor:   1.0,
		step:         5.0,
		videoSeconds: 600.0,
		docSeconds:   600.0,
		durCache:     map[string]float64{},
	}
}

// cell 课件叶子（树遍历结果）。
type cell struct {
	sourceId string
	courseId string
	infoId   string
	classId  string
	kind     string
	parentId string
	fileType string
	name     string
	total    float64 // 需要申报的总秒数
	speed    float64 // 平台已记录完成度 0-100
	done     bool
	image    bool
	skip     bool // 作业/测验/讨论等无心跳意义的节点
	durKnown bool // total 来自树字段或视频头探测，而不是兜底值
	fileURL  string
}

type icveCourse struct {
	kind     string
	name     string
	courseId string
	infoId   string
	classId  string
}

func (c icveCourse) key() string {
	base := c.courseId
	if base == "" {
		base = c.infoId
	}
	parts := []string{c.kind, base}
	if c.classId != "" {
		parts = append(parts, c.classId)
	}
	return strings.Join(parts, ":")
}

func (s *Icve) factor() float64 {
	if s.timeFactor > 0 {
		return s.timeFactor
	}
	return 1.0
}

func (s *Icve) beatStep() float64 {
	if s.step > 0 {
		return s.step
	}
	return 5.0
}

func (s *Icve) fallbackVideoSeconds() float64 {
	if s.videoSeconds > 0 {
		return s.videoSeconds
	}
	return 600.0
}

func (s *Icve) fallbackDocSeconds() float64 {
	if s.docSeconds > 0 {
		return s.docSeconds
	}
	return 600.0
}

func icveRound2(v float64) float64 { return math.Round(v*100) / 100 }

// ---------------------------------------------------------------------------
// 凭据清洗与 JWT 解析

// icveCleanToken 清洗浏览器复制常见的引号、换行、零宽字符、Bearer 前缀、尾逗号。
func icveCleanToken(value string) string {
	s := strings.TrimSpace(value)
	for _, ch := range []string{"\u200b", "\ufeff", "\u00a0", "\n", "\r", "\t"} {
		s = strings.ReplaceAll(s, ch, "")
	}
	quotes := "'\"`“”‘’"
	for {
		prev := s
		s = strings.TrimSpace(s)
		s = strings.TrimSpace(strings.TrimRight(s, ",;"))
		if len(s) >= 2 && strings.ContainsRune(quotes, rune(s[0])) && strings.ContainsRune(quotes, rune(s[len(s)-1])) {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		s = strings.Trim(s, "'\"`")
		if len(s) >= 7 && strings.EqualFold(s[:7], "bearer ") {
			s = strings.TrimSpace(s[7:])
		}
		if s == prev {
			break
		}
	}
	return s
}

// icveLooksJWT 三段式且足够长（参考项目以 >40 且两个点判断）。
func icveLooksJWT(v string) bool {
	v = strings.TrimSpace(v)
	return strings.Count(v, ".") == 2 && len(v) > 40
}

// icveJWTUserID 解出 JWT payload 里的 user_id / userId（仅读，不校验签名）。
func icveJWTUserID(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payload := parts[1]
	if m := len(payload) % 4; m != 0 {
		payload += strings.Repeat("=", 4-m)
	}
	raw, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(parts[1])
	}
	if err != nil {
		return ""
	}
	obj := core.JObj(core.Parse(string(raw)))
	if v := core.JStr(obj, "user_id"); v != "" {
		return v
	}
	if v := core.JStr(obj, "userId"); v != "" {
		return v
	}
	return ""
}

// icveExtractToken 从 {code,data:{access_token...}} 或顶层 token 字段里取 JWT。
func icveExtractToken(raw interface{}) string {
	m := core.JObj(raw)
	for _, k := range []string{"access_token", "accessToken", "token"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if data, ok := m["data"].(map[string]interface{}); ok {
		for _, k := range []string{"access_token", "accessToken", "token"} {
			if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		if v, ok := data["allowLogin"].(bool); ok && !v {
			return ""
		}
	} else if data, ok := m["data"].(string); ok && strings.TrimSpace(data) != "" {
		return strings.TrimSpace(data)
	}
	return ""
}

func icveCode(raw interface{}) int {
	m, ok := raw.(map[string]interface{})
	if !ok {
		return -1
	}
	if _, exists := m["code"]; !exists {
		return -1
	}
	return core.JNum(m, "code", -1)
}

func icveMsg(raw interface{}) string {
	m, ok := raw.(map[string]interface{})
	if !ok {
		return ""
	}
	if msg := core.JStr(m, "msg"); msg != "" {
		return msg
	}
	if msg := core.JStr(m, "message"); msg != "" {
		return msg
	}
	if data := core.JObj(m["data"]); len(data) > 0 {
		if msg := core.JStr(data, "notAllowLoginMsg"); msg != "" {
			return msg
		}
	}
	return ""
}

func (s *Icve) setLastError(msg string) { s.lastError = msg }

// ---------------------------------------------------------------------------
// HTTP 请求

func (s *Icve) baseFor(domain string) string {
	switch domain {
	case "zjy2":
		if s.zjyBase != "" {
			return strings.TrimRight(s.zjyBase, "/")
		}
		return ZJY2
	case "ai":
		if s.aiBase != "" {
			return strings.TrimRight(s.aiBase, "/")
		}
		return AI
	case "zyk":
		if s.zykBase != "" {
			return strings.TrimRight(s.zykBase, "/")
		}
		return ZYK
	default:
		return strings.TrimRight(PORTAL, "/")
	}
}

func (s *Icve) headersFor(domain string, withAuth bool) map[string]string {
	h := map[string]string{
		"Accept": "application/json, text/plain, */*",
	}
	switch domain {
	case "zjy2":
		h["Referer"] = "https://zjy2.icve.com.cn/"
	case "ai":
		h["Referer"] = "https://ai.icve.com.cn/"
	case "zyk":
		h["Referer"] = "https://zyk.icve.com.cn/icve-study/courseDetailed"
	default:
		h["Referer"] = "https://www.icve.com.cn/"
	}
	if !withAuth {
		return h
	}
	switch domain {
	case "zjy2":
		if s.token != "" {
			h["Authorization"] = "Bearer " + s.token
		}
	case "ai":
		// 参考实现：Authorization 仍是主域 token，AI 域票放在 X-AI-Token。
		if s.token != "" {
			h["Authorization"] = "Bearer " + s.token
		}
		if s.aiToken != "" {
			h["X-AI-Token"] = "Bearer " + s.aiToken
		}
	case "zyk":
		// 资源库域用 zyk 票覆盖 Authorization；没换到票时才退回主 token。
		tok := s.zykToken
		if tok == "" {
			tok = s.token
		}
		if tok != "" {
			h["Authorization"] = "Bearer " + tok
		}
	}
	return h
}

// requestRaw 发请求并解析 JSON（可能为对象或数组）。withAuth=false 用于换票，绝不带 Authorization。
func (s *Icve) requestRaw(domain, method, path string, query url.Values, body interface{}, withAuth bool) (interface{}, int, error) {
	u := s.baseFor(domain) + "/" + strings.TrimLeft(path, "/")
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	headers := s.headersFor(domain, withAuth)
	var resp core.Resp
	var err error
	switch strings.ToUpper(method) {
	case "GET":
		resp, err = s.http.Get(u, headers)
	case "PUT":
		var raw []byte
		if body != nil {
			raw, err = json.Marshal(body)
			if err != nil {
				return nil, 0, err
			}
		}
		resp, err = s.http.PutJSON(u, string(raw), headers)
	default:
		var raw []byte
		if body != nil {
			raw, err = json.Marshal(body)
			if err != nil {
				return nil, 0, err
			}
		}
		resp, err = s.http.PostJSON(u, string(raw), headers)
	}
	if err != nil {
		return nil, 0, err
	}
	if resp.Status >= 400 {
		return nil, resp.Status, fmt.Errorf("HTTP %d", resp.Status)
	}
	text := strings.TrimSpace(resp.Body)
	if text == "" {
		return map[string]interface{}{}, resp.Status, nil
	}
	raw, parseErr := core.ParseErr(text)
	if parseErr != nil {
		return nil, resp.Status, fmt.Errorf("非 JSON 响应：HTTP %d", resp.Status)
	}
	return raw, resp.Status, nil
}

func (s *Icve) fetchRows(domain, path string, query url.Values) ([]interface{}, error) {
	raw, _, err := s.requestRaw(domain, "GET", path, query, nil, true)
	if err != nil {
		return nil, err
	}
	if code := icveCode(raw); code >= 0 && code != 200 && code != 0 {
		msg := icveMsg(raw)
		if msg == "" {
			msg = "code=" + strconv.Itoa(code)
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return rowsOf(raw), nil
}

// rowsOf 通用行提取：数组直接返回；对象依次找 rows/data/list/records，
// 内层对象再找 rows/list/records。
func rowsOf(root interface{}) []interface{} {
	if a, ok := root.([]interface{}); ok {
		return a
	}
	o := core.JObj(root)
	for _, k := range []string{"rows", "data", "list", "records"} {
		v, ok := o[k]
		if !ok {
			continue
		}
		if a, ok := v.([]interface{}); ok {
			return a
		}
		if m, ok := v.(map[string]interface{}); ok {
			for _, k2 := range []string{"rows", "list", "records"} {
				if a, ok := m[k2].([]interface{}); ok {
					return a
				}
			}
		}
	}
	return nil
}

func icveScalar(v interface{}) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if math.Trunc(x) == x {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// ---------------------------------------------------------------------------
// 登录 / 三域换票

func (s *Icve) exchangeDomain(domain, auth string) (string, error) {
	if strings.TrimSpace(auth) == "" {
		return "", fmt.Errorf("缺少 sso 票")
	}
	q := url.Values{}
	q.Set("token", auth)
	raw, _, err := s.requestRaw(domain, "GET", "auth/passLogin", q, nil, false)
	if err != nil {
		return "", err
	}
	if tok := icveExtractToken(raw); tok != "" {
		return tok, nil
	}
	msg := icveMsg(raw)
	if msg == "" {
		msg = "换票被拒"
	}
	return "", fmt.Errorf("%s", msg)
}

// login 用 sso 票换主域 token，并拉 getInfo 校验用户与 stu_id。
func (s *Icve) login() error {
	s.ssoToken = icveCleanToken(s.ssoToken)
	s.token = icveCleanToken(s.token)
	if s.token == "" && icveLooksJWT(s.ssoToken) {
		s.token = s.ssoToken
	}
	oldToken := s.token
	if s.token == "" {
		auth := s.ssoToken
		if auth == "" {
			return fmt.Errorf("智慧职教还没登录")
		}
		tok, err := s.exchangeDomain("zjy2", auth)
		if err != nil {
			return fmt.Errorf("sso 票换 token 失败：%s", err.Error())
		}
		s.token = tok
	}
	raw, _, err := s.requestRaw("zjy2", "GET", "system/user/getInfo", nil, nil, true)
	if err != nil {
		return fmt.Errorf("token 无效或已过期：%s", err.Error())
	}
	if code := icveCode(raw); code >= 0 && code != 200 {
		msg := icveMsg(raw)
		if msg == "" {
			msg = "code=" + strconv.Itoa(code)
		}
		return fmt.Errorf("token 无效或已过期：%s", msg)
	}
	root := core.JObj(raw)
	user := core.JObj(root["user"])
	if len(user) == 0 {
		user = core.JObj(root["data"])
	}
	if user != nil {
		name := core.JStr(user, "realName")
		if name == "" {
			name = core.JStr(user, "nickName")
		}
		if name == "" {
			name = core.JStr(user, "userName")
		}
		s.userName = name
	}
	s.stuID = icveJWTUserID(s.token)
	if s.stuID == "" && user != nil {
		s.stuID = strings.TrimSpace(core.JStr(user, "userId"))
	}
	if oldToken != s.token {
		s.aiToken, s.zykToken = "", ""
		s.aiTried, s.zykTried = false, false
		s.moocAPICache = ""
	}
	return nil
}

func (s *Icve) ensureAI() bool {
	if s.aiToken != "" {
		return true
	}
	if s.aiTried {
		return false
	}
	s.aiTried = true
	auth := s.ssoToken
	if auth == "" {
		auth = s.token
	}
	tok, err := s.exchangeDomain("ai", auth)
	if err != nil {
		s.setLastError("AI 域换票失败：" + err.Error())
		return false
	}
	s.aiToken = tok
	return true
}

func (s *Icve) ensureZyk() bool {
	if s.zykToken != "" {
		return true
	}
	if s.zykTried {
		return false
	}
	s.zykTried = true
	auth := s.ssoToken
	if auth == "" {
		auth = s.token
	}
	tok, err := s.exchangeDomain("zyk", auth)
	if err != nil {
		s.setLastError("资源库域换票失败：" + err.Error())
		return false
	}
	s.zykToken = tok
	return true
}

// ---------------------------------------------------------------------------
// 列课

// Courses 列三套后台的课程；deep=true 时逐课展开课件统计完成数。
func (s *Icve) Courses(deep bool) ([]core.CourseRow, error) {
	if err := s.login(); err != nil {
		return nil, err
	}
	return s.courses(deep)
}

func (s *Icve) courses(deep bool) ([]core.CourseRow, error) {
	courses, errs := s.listCourses()
	rows := make([]core.CourseRow, 0, len(courses))
	for _, c := range courses {
		row := core.CourseRow{
			Platform: "icve",
			Key:      c.key(),
			Name:     c.name,
			Extra: map[string]string{
				"kind": c.kind, "courseId": c.courseId,
				"infoId": c.infoId, "classId": c.classId,
			},
		}
		if deep {
			cells, err := s.cellsForCourse(c)
			if err != nil {
				row.Status = "统计失败：" + err.Error()
			} else {
				total, done := icveCellStats(cells)
				row.Total, row.Done = total, done
				switch {
				case total == 0:
					row.Status = "无可刷课件"
				case done >= total:
					row.Status = "已完成"
				default:
					row.Status = fmt.Sprintf("待刷 %d", total-done)
				}
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 && len(errs) > 0 {
		return rows, errors.Join(errs...)
	}
	return rows, nil
}

func icveCellStats(cells []cell) (total, done int) {
	for _, c := range cells {
		if c.skip {
			continue
		}
		total++
		if c.done {
			done++
		}
	}
	return total, done
}

func icveCourseFromMap(kind string, raw interface{}) (icveCourse, bool) {
	m := core.JObj(raw)
	name := core.JStr(m, "courseName")
	if name == "" {
		name = core.JStr(m, "name")
	}
	cid := core.JStr(m, "courseId")
	if cid == "" {
		cid = core.JStr(m, "id")
	}
	info := core.JStr(m, "courseInfoId")
	if info == "" && kind == icveResource {
		info = core.JStr(m, "resourceCourseInfoId")
	}
	classID := core.JStr(m, "classId")
	if cid == "" && info == "" {
		return icveCourse{}, false
	}
	return icveCourse{kind: kind, name: name, courseId: cid, infoId: info, classId: classID}, true
}

func (s *Icve) listCourses() ([]icveCourse, []error) {
	out := []icveCourse{}
	seen := map[string]bool{}
	errs := []error{}
	add := func(c icveCourse) {
		key := c.kind + ":" + c.infoId + ":" + c.courseId + ":" + c.classId
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, c)
	}

	// SPOC / 职教云
	q := url.Values{"pageNum": {"1"}, "pageSize": {"100"}, "flag": {"3"}}
	rows, err := s.fetchRows("zjy2", "spoc/courseInfoStudent/myCourseList", q)
	if err != nil || len(rows) == 0 {
		firstErr := err
		q2 := url.Values{"pageNum": {"1"}, "pageSize": {"100"}}
		rows2, err2 := s.fetchRows("zjy2", "spoc/courseInfoStudent/app/myCourseList", q2)
		if err2 == nil && len(rows2) > 0 {
			rows, err = rows2, nil
		} else if len(rows) == 0 {
			if err2 != nil {
				err = err2
			} else {
				err = firstErr
			}
		}
	}
	for _, r := range rows {
		if c, ok := icveCourseFromMap(icveSpoc, r); ok {
			add(c)
		}
	}
	if err != nil && len(rows) == 0 {
		errs = append(errs, fmt.Errorf("SPOC 列课失败：%w", err))
	}

	// MOOC 学院
	qm := url.Values{"pageNum": {"1"}, "pageSize": {"100"}, "type": {"1"}}
	mrows, merr := s.fetchRows("zjy2", "spoc/course/mooc/getMyCourseList", qm)
	if merr != nil {
		errs = append(errs, fmt.Errorf("MOOC 列课失败：%w", merr))
	}
	for _, r := range mrows {
		if c, ok := icveCourseFromMap(icveMooc, r); ok {
			add(c)
		}
	}

	// 资源库
	if !s.ensureZyk() {
		msg := s.lastError
		if msg == "" {
			msg = "资源库域换票失败"
		}
		errs = append(errs, fmt.Errorf("%s", msg))
	} else {
		qz := url.Values{"pageNum": {"1"}, "pageSize": {"100"}}
		zrows, zerr := s.fetchRows("zyk", "teacher/courseInfoStudent/myCourseList", qz)
		if zerr != nil {
			errs = append(errs, fmt.Errorf("资源库列课失败：%w", zerr))
		}
		for _, r := range zrows {
			if c, ok := icveCourseFromMap(icveResource, r); ok {
				add(c)
			}
		}
	}
	return out, errs
}

// ---------------------------------------------------------------------------
// 课程树与课件解析

var icveContainerTypes = map[string]bool{
	"父节点": true, "子节点": true, "文件夹": true, "目录": true, "folder": true, "catalog": true,
}

var icveSkipTypes = []string{
	"作业", "测验", "考试", "讨论", "课堂活动", "签到",
	"homework", "exam", "quiz", "topic", "discussion",
}

var icveImageTypes = map[string]bool{
	"图片": true, "img": true, "image": true, "jpg": true, "jpeg": true,
	"png": true, "gif": true, "bmp": true, "webp": true,
}

var icveVideoTypes = map[string]bool{
	"video": true, "mp4": true, "音频": true, "audio": true, "mp3": true,
}

func icveIsContainer(ft string) bool {
	f := strings.TrimSpace(ft)
	if f == "" {
		return true
	}
	return icveContainerTypes[f] || icveContainerTypes[strings.ToLower(f)]
}

func icveIsSkippable(ft string) bool {
	low := strings.ToLower(ft)
	for _, k := range icveSkipTypes {
		if k != "" && (strings.Contains(ft, k) || strings.Contains(low, strings.ToLower(k))) {
			return true
		}
	}
	return false
}

func icveIsImage(ft string) bool { return icveImageTypes[strings.ToLower(strings.TrimSpace(ft))] }

func icveIsVideo(ft string) bool {
	low := strings.ToLower(strings.TrimSpace(ft))
	return icveVideoTypes[low] || strings.Contains(ft, "视频") || strings.Contains(ft, "音频")
}

func icveFirstFloat(m map[string]interface{}, keys ...string) float64 {
	for _, k := range keys {
		if v := core.JFloat(m, k, 0); v > 0 {
			return v
		}
	}
	return 0
}

func icveExtractFileURL(node map[string]interface{}) string {
	raw := node["fileUrl"]
	if m, ok := raw.(map[string]interface{}); ok {
		for _, k := range []string{"ossOriUrl", "ossGenUrl"} {
			if v := core.JStr(m, k); strings.HasPrefix(strings.TrimSpace(v), "http") {
				return strings.TrimSpace(v)
			}
		}
	}
	s := strings.TrimSpace(icveScalar(raw))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "{") {
		obj := core.JObj(core.Parse(s))
		for _, k := range []string{"ossOriUrl", "ossGenUrl"} {
			if v := core.JStr(obj, k); strings.HasPrefix(strings.TrimSpace(v), "http") {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return ""
}

func (s *Icve) makeCell(course icveCourse, node map[string]interface{}, parent string) cell {
	ft := core.JStr(node, "fileType")
	if ft == "" {
		ft = core.JStr(node, "file_type")
	}
	name := core.JStr(node, "name")
	if name == "" {
		name = core.JStr(node, "fileName")
	}
	if name == "" {
		name = core.JStr(node, "cellName")
	}
	id := core.JStr(node, "id")
	if id == "" {
		id = core.JStr(node, "sourceId")
	}
	parentID := core.JStr(node, "parentId")
	if parentID == "" {
		parentID = parent
	}
	rawSec := icveFirstFloat(node, "videoTime", "duration", "totalTime", "time", "studyTime")
	speed := icveFirstFloat(node, "speed", "studySpeed", "completeRate", "progress")
	if speed == 0 {
		if rec := core.JObj(node["studentStudyRecord"]); len(rec) > 0 {
			speed = icveFirstFloat(rec, "speed", "studySpeed", "completeRate", "progress")
		}
	}
	image := icveIsImage(ft)
	video := icveIsVideo(ft)
	total := 0.0
	switch {
	case image:
		total = 1
	case rawSec > 0:
		total = rawSec * s.factor()
	case video:
		total = s.fallbackVideoSeconds()
	default:
		total = s.fallbackDocSeconds()
	}
	if total < 1 {
		total = 1
	}
	return cell{
		sourceId: id, courseId: course.courseId, infoId: course.infoId,
		classId: course.classId, kind: course.kind, parentId: parentID,
		fileType: ft, name: name, total: icveRound2(total), speed: speed,
		done: speed >= 100, image: image, skip: icveIsSkippable(ft),
		durKnown: rawSec > 0, fileURL: icveExtractFileURL(node),
	}
}

func (s *Icve) cellsForCourse(c icveCourse) ([]cell, error) {
	switch c.kind {
	case icveSpoc:
		return s.cellsSpoc(c)
	case icveMooc:
		return s.cellsMooc(c)
	case icveResource:
		return s.cellsResource(c)
	default:
		return nil, fmt.Errorf("未知课程类型：%s", c.kind)
	}
}

func (s *Icve) spocLevel(c icveCourse, level int, parent string) ([]interface{}, error) {
	type attempt struct {
		path string
		q    url.Values
	}
	var lastErr error
	for _, a := range []attempt{
		{"spoc/courseDesign/study/record", url.Values{
			"courseId": {c.courseId}, "courseInfoId": {c.infoId}, "classId": {c.classId},
			"level": {strconv.Itoa(level)}, "parentId": {parent},
		}},
		{"spoc/courseDesign/studyList", url.Values{
			"courseId": {c.courseId}, "courseInfoId": {c.infoId}, "parentId": {parent},
		}},
		{"spoc/nzyk/courseDesign/studyList", url.Values{
			"courseId": {c.courseId}, "courseInfoId": {c.infoId}, "parentId": {parent},
		}},
	} {
		rows, err := s.fetchRows("zjy2", a.path, a.q)
		if err != nil {
			lastErr = err
			continue
		}
		if len(rows) > 0 {
			return rows, nil
		}
		lastErr = nil
	}
	return nil, lastErr
}

func (s *Icve) cellsSpoc(c icveCourse) ([]cell, error) {
	out := []cell{}
	visited := map[string]bool{}
	seenCell := map[string]bool{}
	var firstErr error
	var walk func(level int, parent string, depth int)
	walk = func(level int, parent string, depth int) {
		if depth > 8 {
			return
		}
		key := strconv.Itoa(level) + "|" + parent
		if visited[key] {
			return
		}
		visited[key] = true
		rows, err := s.spocLevel(c, level, parent)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		for _, raw := range rows {
			node := core.JObj(raw)
			ft := core.JStr(node, "fileType")
			id := core.JStr(node, "id")
			if id == "" && ft == "" {
				continue
			}
			if icveIsContainer(ft) {
				walk(level+1, id, depth+1)
				continue
			}
			cell := s.makeCell(c, node, parent)
			if cell.sourceId != "" && seenCell[cell.sourceId] {
				continue
			}
			seenCell[cell.sourceId] = true
			out = append(out, cell)
		}
	}
	walk(1, "0", 0)
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func (s *Icve) cellsMooc(c icveCourse) ([]cell, error) {
	if !s.ensureAI() {
		msg := s.lastError
		if msg == "" {
			msg = "AI 域换票失败"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	out := []cell{}
	seen := map[string]bool{}
	add := func(node map[string]interface{}, parent string) {
		cc := s.makeCell(c, node, parent)
		if cc.sourceId != "" && seen[cc.sourceId] {
			return
		}
		seen[cc.sourceId] = true
		out = append(out, cc)
	}
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		if depth > 8 {
			return
		}
		q := url.Values{"courseInfoId": {c.infoId}, "courseId": {c.courseId}, "parentId": {parent}}
		rows, err := s.fetchRows("ai", "course/courseDesign/getCellList", q)
		if err != nil {
			return
		}
		for _, raw := range rows {
			node := core.JObj(raw)
			ft := core.JStr(node, "fileType")
			if icveIsContainer(ft) {
				walk(core.JStr(node, "id"), depth+1)
			} else {
				add(node, parent)
			}
		}
	}

	q := url.Values{"courseInfoId": {c.infoId}, "courseId": {c.courseId}}
	roots, rootErr := s.fetchRows("ai", "course/courseDesign/getStudentDesignList", q)
	if rootErr == nil && len(roots) > 0 {
		for _, raw := range roots {
			node := core.JObj(raw)
			ft := core.JStr(node, "fileType")
			if icveIsContainer(ft) {
				walk(core.JStr(node, "id"), 1)
			} else {
				add(node, "0")
			}
		}
	}
	if len(out) == 0 {
		walk("0", 0)
	}
	if len(out) > 0 {
		return out, nil
	}
	// 树接口拿不到叶子时退回学习明细（学习明细一次给全名称/sourceId/videoTime）。
	fallback, err := s.cellsMoocFromStudyList(c)
	if err == nil && len(fallback) > 0 {
		return fallback, nil
	}
	if rootErr != nil {
		return nil, rootErr
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Icve) cellsMoocFromStudyList(c icveCourse) ([]cell, error) {
	qd := url.Values{"courseInfoId": {c.infoId}, "courseId": {c.courseId}}
	doneRows, err := s.fetchRows("ai", "course/studyRecord/completed/courseware", qd)
	if err != nil {
		return nil, err
	}
	doneSet := map[string]bool{}
	for _, id := range doneRows {
		doneSet[icveScalar(id)] = true
	}
	qs := url.Values{
		"courseInfoId": {c.infoId}, "courseId": {c.courseId},
		"pageNum": {"1"}, "pageSize": {"500"},
	}
	rows, err := s.fetchRows("ai", "course/studyRecord/getCellStudyList", qs)
	if err != nil {
		return nil, err
	}
	out := []cell{}
	seen := map[string]bool{}
	for _, raw := range rows {
		node := core.JObj(raw)
		sid := core.JStr(node, "sourceId")
		if sid == "" {
			sid = core.JStr(node, "nodeId")
		}
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		name := core.JStr(node, "cellName")
		if name == "" {
			name = core.JStr(node, "name")
		}
		low := strings.ToLower(name)
		ft := "doc"
		switch {
		case strings.HasSuffix(low, ".mp4"), strings.HasSuffix(low, ".m3u8"), strings.HasSuffix(low, ".flv"), strings.HasSuffix(low, ".mov"):
			ft = "video"
		case strings.HasSuffix(low, ".ppt"), strings.HasSuffix(low, ".pptx"):
			ft = "ppt"
		case strings.HasSuffix(low, ".pdf"):
			ft = "pdf"
		case strings.HasSuffix(low, ".jpg"), strings.HasSuffix(low, ".png"), strings.HasSuffix(low, ".jpeg"), strings.HasSuffix(low, ".gif"):
			ft = "image"
		}
		node["fileType"] = ft
		node["id"] = sid
		if core.JStr(node, "name") == "" {
			node["name"] = name
		}
		cc := s.makeCell(c, node, core.JStr(node, "parentId"))
		if doneSet[sid] {
			cc.done = true
			cc.speed = 100
		}
		out = append(out, cc)
	}
	return out, nil
}

func (s *Icve) cellsResource(c icveCourse) ([]cell, error) {
	if !s.ensureZyk() {
		msg := s.lastError
		if msg == "" {
			msg = "资源库域换票失败"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	qm := url.Values{"courseInfoId": {c.infoId}}
	modulesRaw, _, err := s.requestRaw("zyk", "GET", "teacher/courseContent/studyMoudleList", qm, nil, true)
	if err != nil {
		return nil, err
	}
	modules := rowsOf(modulesRaw)
	out := []cell{}
	seen := map[string]bool{}
	var walk func(parent string, level, depth int)
	walk = func(parent string, level, depth int) {
		if depth > 8 {
			return
		}
		q := url.Values{
			"level": {strconv.Itoa(level)}, "parentId": {parent}, "courseInfoId": {c.infoId},
		}
		rows, err := s.fetchRows("zyk", "teacher/courseContent/studyList", q)
		if err != nil {
			return
		}
		for _, raw := range rows {
			node := core.JObj(raw)
			ft := core.JStr(node, "fileType")
			if icveIsContainer(ft) {
				walk(core.JStr(node, "id"), level+1, depth+1)
				continue
			}
			cc := s.makeCell(c, node, parent)
			if cc.sourceId != "" && seen[cc.sourceId] {
				continue
			}
			seen[cc.sourceId] = true
			out = append(out, cc)
		}
	}
	for _, raw := range modules {
		m := core.JObj(raw)
		mid := core.JStr(m, "id")
		walk(mid, 2, 0)
	}
	if len(out) == 0 {
		walk("0", 1, 0)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// 心跳数据：SPOC AES / MOOC 明文 / 资源库 PUT

// icveAESKey = md5(token) 的十六进制前 16 个 ASCII 字符。
func icveAESKey(token string) []byte {
	sum := md5.Sum([]byte(token))
	h := hex.EncodeToString(sum[:])
	return []byte(h[:16])
}

func icvePyFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// icvePyJSON 构造与 Python json.dumps(sort_keys=True, separators=(",",":")) 一致的紧凑 JSON：
// 键按字典序、浮点保留 .0（加密明文要求服务端解密后解析，严格对齐也便于逐字节核对）。
func icvePyJSON(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		b, _ := json.Marshal(x)
		return string(b)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "null"
		}
		return icvePyFloat(x)
	case float32:
		return icvePyFloat(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			kb, _ := json.Marshal(k)
			b.Write(kb)
			b.WriteByte(':')
			b.WriteString(icvePyJSON(x[k]))
		}
		b.WriteByte('}')
		return b.String()
	case []interface{}:
		parts := make([]string, len(x))
		for i, v := range x {
			parts[i] = icvePyJSON(v)
		}
		return "[" + strings.Join(parts, ",") + "]"
	default:
		raw, err := json.Marshal(x)
		if err != nil {
			return "null"
		}
		return string(raw)
	}
}

// icveEncryptParam 把 SPOC 记录加密成 {"param": base64}（AES-128-ECB + PKCS7），
// 并把 base64 中会破坏服务端传输的 % / + 转成 %25 / %2B。
func icveEncryptParam(record map[string]interface{}, token string) (map[string]interface{}, error) {
	if token == "" {
		return nil, fmt.Errorf("没有 token，无法加密心跳")
	}
	plain := []byte(icvePyJSON(record))
	padLen := aes.BlockSize - len(plain)%aes.BlockSize
	padded := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	block, err := aes.NewCipher(icveAESKey(token))
	if err != nil {
		return nil, err
	}
	enc := make([]byte, len(padded))
	for i := 0; i < len(padded); i += aes.BlockSize {
		block.Encrypt(enc[i:i+aes.BlockSize], padded[i:i+aes.BlockSize])
	}
	b64 := base64.StdEncoding.EncodeToString(enc)
	b64 = strings.ReplaceAll(b64, "%", "%25")
	b64 = strings.ReplaceAll(b64, "+", "%2B")
	return map[string]interface{}{"param": b64}, nil
}

func (s *Icve) spocBeat(c cell, pos float64) bool {
	if s.token == "" {
		s.setLastError("没有 token，无法加密心跳")
		return false
	}
	p, total := icveRound2(pos), icveRound2(c.total)
	record := map[string]interface{}{
		"actualNum":        p,
		"classId":          c.classId,
		"courseInfoId":     c.infoId,
		"id":               randomUUID(),
		"lastNum":          p,
		"params":           map[string]interface{}{},
		"resourceTotalNum": total,
		"sourceId":         c.sourceId,
		"speed":            100.0,
		"studentId":        s.stuID,
		"studyTime":        total,
		"totalNum":         total,
	}
	body, err := icveEncryptParam(record, s.token)
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	raw, _, err := s.requestRaw("zjy2", "POST", "spoc/studyRecord", nil, body, true)
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	if icveCode(raw) == 200 {
		return true
	}
	msg := icveMsg(raw)
	if msg == "" {
		msg = fmt.Sprintf("SPOC 心跳返回 code=%d", icveCode(raw))
	}
	s.setLastError(msg)
	return false
}

type icveEndpoint struct {
	domain, method, path string
}

var icveMoocEndpoints = []icveEndpoint{
	{"ai", "POST", "course/studyRecord"},
	{"ai", "PUT", "course/studyRecord"},
	{"ai", "POST", "course/createCourse/studyRecord"},
	{"zjy2", "POST", "spoc/course/mooc/studyRecord"},
	{"zjy2", "PUT", "spoc/course/mooc/studyRecord"},
}

func (s *Icve) moocBeat(c cell, pos float64) bool {
	s.ensureAI()
	p, total := icveRound2(pos), icveRound2(c.total)
	record := map[string]interface{}{
		"actualNum":        p,
		"courseId":         c.courseId,
		"courseInfoId":     c.infoId,
		"id":               randomUUID(),
		"lastNum":          p,
		"params":           map[string]interface{}{},
		"resourceTotalNum": total,
		"sourceId":         c.sourceId,
		"speed":            100.0,
		"studentId":        s.stuID,
		"studyDuration":    total,
		"totalNum":         total,
	}
	if c.classId != "" {
		record["classId"] = c.classId
	}
	tryOne := func(ep icveEndpoint) bool {
		raw, _, err := s.requestRaw(ep.domain, ep.method, ep.path, nil, record, true)
		if err != nil {
			s.setLastError(err.Error())
			return false
		}
		if icveCode(raw) == 200 {
			s.moocAPICache = ep.domain + "|" + ep.method + "|" + ep.path
			return true
		}
		msg := icveMsg(raw)
		if msg == "" {
			msg = fmt.Sprintf("MOOC 心跳返回 code=%d", icveCode(raw))
		}
		s.setLastError(msg)
		return false
	}
	if s.moocAPICache != "" {
		for _, ep := range icveMoocEndpoints {
			if ep.domain+"|"+ep.method+"|"+ep.path == s.moocAPICache {
				if tryOne(ep) {
					return true
				}
				s.moocAPICache = ""
				break
			}
		}
	}
	for _, ep := range icveMoocEndpoints {
		if tryOne(ep) {
			return true
		}
	}
	return false
}

func (s *Icve) zykBeat(c cell, pos float64) bool {
	if !s.ensureZyk() {
		return false
	}
	actual := icveRound2(pos)
	totalNum := icveRound2(c.total)
	if c.image {
		actual, totalNum = 1, 1
	}
	payload := map[string]interface{}{
		"courseInfoId": c.infoId,
		"id":           nil,
		"parentId":     c.parentId,
		"sourceId":     c.sourceId,
		"studentId":    s.stuID,
		"studyTime":    icveRound2(pos),
		"actualNum":    actual,
		"lastNum":      actual,
		"totalNum":     totalNum,
		"params":       map[string]interface{}{},
	}
	raw, _, err := s.requestRaw("zyk", "PUT", "teacher/studyRecord/", nil, payload, true)
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	code := icveCode(raw)
	if code == 0 || code == 200 {
		return true
	}
	msg := icveMsg(raw)
	if msg == "" {
		msg = fmt.Sprintf("资源库心跳返回 code=%d", code)
	}
	s.setLastError(msg)
	return false
}

func (s *Icve) zykFlush(infoID string) {
	if infoID == "" || !s.ensureZyk() {
		return
	}
	q := url.Values{"courseInfoId": {infoID}}
	_, _, _ = s.requestRaw("zyk", "GET", "teacher/studyRecord/flushSpeed", q, nil, true)
}

func (s *Icve) spocProgress(c cell) (float64, float64, error) {
	q := url.Values{"id": {c.sourceId}, "classId": {c.classId}}
	raw, _, err := s.requestRaw("zjy2", "GET", "spoc/courseDesign/getStudyCellInfo", q, nil, true)
	if err != nil {
		return 0, 0, err
	}
	rec := core.JObj(core.JObj(core.JObj(raw)["data"])["studentStudyRecord"])
	return core.JFloat(rec, "studyTime", 0), core.JFloat(rec, "speed", 0), nil
}

func (s *Icve) beat(c cell, pos float64) bool {
	switch c.kind {
	case icveSpoc:
		return s.spocBeat(c, pos)
	case icveMooc:
		return s.moocBeat(c, pos)
	case icveResource:
		return s.zykBeat(c, pos)
	default:
		return s.moocBeat(c, pos)
	}
}

// ---------------------------------------------------------------------------
// 视频时长探测（Range 读取 mp4 头/尾的 mvhd）

func icveParseMvhd(buf []byte) float64 {
	offset := 0
	for {
		i := bytes.Index(buf[offset:], []byte("mvhd"))
		if i < 0 {
			return 0
		}
		i += offset
		if i+4 < len(buf) {
			version := buf[i+4]
			if version == 1 && i+36 <= len(buf) {
				ts := binary.BigEndian.Uint32(buf[i+24 : i+28])
				dur := binary.BigEndian.Uint64(buf[i+28 : i+36])
				if ts > 0 && dur > 0 {
					return float64(dur) / float64(ts)
				}
			} else if version == 0 && i+24 <= len(buf) {
				ts := binary.BigEndian.Uint32(buf[i+16 : i+20])
				dur := binary.BigEndian.Uint32(buf[i+20 : i+24])
				if ts > 0 && dur > 0 {
					return float64(dur) / float64(ts)
				}
			}
		}
		offset = i + 4
	}
}

func icveResponseTotal(resp core.Resp) int64 {
	if cr := resp.Headers.Get("Content-Range"); cr != "" {
		if idx := strings.LastIndex(cr, "/"); idx >= 0 {
			if n, err := strconv.ParseInt(strings.TrimSpace(cr[idx+1:]), 10, 64); err == nil {
				return n
			}
		}
	}
	if resp.Status == 200 {
		if cl := resp.Headers.Get("Content-Length"); cl != "" {
			if n, err := strconv.ParseInt(strings.TrimSpace(cl), 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}

func (s *Icve) videoDuration(u string) float64 {
	if u == "" {
		return 0
	}
	if s.durCache == nil {
		s.durCache = map[string]float64{}
	}
	if d, ok := s.durCache[u]; ok {
		return d
	}
	secs := 0.0
	head, err := s.http.Get(u, map[string]string{"Range": "bytes=0-262143"})
	if err == nil && (head.Status == 200 || head.Status == 206) {
		secs = icveParseMvhd([]byte(head.Body))
		if secs <= 0 {
			if size := icveResponseTotal(head); size > 262144 {
				tail, err2 := s.http.Get(u, map[string]string{"Range": fmt.Sprintf("bytes=%d-", size-262144)})
				if err2 == nil && (tail.Status == 200 || tail.Status == 206) {
					secs = icveParseMvhd([]byte(tail.Body))
				}
			}
		}
	}
	if secs < 0 {
		secs = 0
	}
	s.durCache[u] = secs
	return secs
}

// ---------------------------------------------------------------------------
// 刷课

func (s *Icve) courseFromRow(row core.CourseRow, lookup *[]icveCourse, loaded *bool) icveCourse {
	ex := row.Extra
	kind := strings.TrimSpace(ex["kind"])
	cid := strings.TrimSpace(ex["courseId"])
	info := strings.TrimSpace(ex["infoId"])
	classID := strings.TrimSpace(ex["classId"])
	if kind == "" {
		for _, k := range []string{icveSpoc, icveMooc, icveResource} {
			if strings.HasPrefix(row.Key, k+":") {
				kind = k
				rest := strings.TrimPrefix(row.Key, k+":")
				parts := strings.Split(rest, ":")
				if len(parts) > 0 {
					cid = parts[0]
				}
				if len(parts) > 1 {
					classID = parts[1]
				}
				break
			}
		}
	}
	if kind == "" || cid == "" && info == "" {
		if !*loaded {
			*lookup, _ = s.listCourses()
			*loaded = true
		}
		for _, c := range *lookup {
			if row.Key == c.key() || row.Key == c.courseId ||
				(info != "" && info == c.infoId && (cid == "" || cid == c.courseId)) {
				return c
			}
		}
		if kind == "" {
			kind = icveMooc
		}
		if cid == "" {
			cid = row.Key
		}
		if info == "" {
			info = cid
		}
	}
	if cid == "" {
		cid = row.Key
		if i := strings.Index(cid, ":"); i >= 0 {
			parts := strings.SplitN(cid, ":", 2)
			if parts[0] == kind {
				cid = parts[1]
			}
		}
	}
	return icveCourse{
		kind: kind, name: row.Name, courseId: cid, infoId: info, classId: classID,
	}
}

func (s *Icve) planForCell(c cell) []float64 {
	if c.image {
		return []float64{1}
	}
	total := c.total
	if total <= 0 {
		total = 1
	}
	step := s.beatStep()
	n := int(math.Ceil(total / step))
	if n < 1 {
		n = 1
	}
	plan := make([]float64, n)
	for i := 0; i < n; i++ {
		pos := float64(i+1) * step
		if i == n-1 || pos > total {
			pos = total
		}
		plan[i] = icveRound2(pos)
	}
	return plan
}

func (s *Icve) brushCell(c cell, onBeat func(done, total int)) (bool, error) {
	plan := s.planForCell(c)
	n := len(plan)
	for i, pos := range plan {
		if onBeat != nil {
			onBeat(i, n)
		}
		ok := s.beat(c, pos)
		if !ok {
			if s.retryDelay > 0 {
				time.Sleep(s.retryDelay)
			}
			ok = s.beat(c, pos)
		}
		if !ok {
			msg := s.lastError
			if msg == "" {
				msg = "心跳被拒"
			}
			return false, fmt.Errorf("%s（%s）", msg, c.name)
		}
		if onBeat != nil {
			onBeat(i+1, n)
		}
		if s.beatDelay > 0 {
			time.Sleep(s.beatDelay)
		}
	}
	if c.kind == icveSpoc {
		// 回读确认：接口不可用时不误报失败，但拿到有效 speed 且未到 100 要如实报错。
		if _, speed, err := s.spocProgress(c); err == nil && speed > 0 && speed < 99.0 {
			return false, fmt.Errorf("回读进度只有 %.0f%%（%s）", speed, c.name)
		}
	}
	return true, nil
}

// Brush 真实刷课：逐课展开课件，确保类/视频类按剩余课件逐跳上报；已完成和作业类跳过。
func (s *Icve) Brush(rows []core.CourseRow, cb func(string, float64, string)) error {
	if err := s.login(); err != nil {
		return err
	}
	totalCells, doneCells := 0, 0
	failures := []error{}
	var lookup []icveCourse
	lookupLoaded := false
	hardStop := false

	for _, row := range rows {
		if hardStop {
			break
		}
		course := s.courseFromRow(row, &lookup, &lookupLoaded)
		cells, err := s.cellsForCourse(course)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s 课件读取：%w", row.Name, err))
			continue
		}
		pending := make([]cell, 0)
		for _, c := range cells {
			if !c.done && !c.skip {
				pending = append(pending, c)
			}
		}
		if len(pending) == 0 {
			if cb != nil {
				cb(row.Name, 100, "已完成或无待刷课件")
			}
			continue
		}
		totalCells += len(pending)
		if cb != nil {
			cb(row.Name, 0, fmt.Sprintf("待刷 %d 个课件", len(pending)))
		}
		doneInCourse := 0
		for _, c := range pending {
			// 树里没时长时，尝试 Range 读视频头量真实时长；失败保留 600 秒兜底。
			if !c.image && !c.durKnown && c.fileURL != "" {
				if sec := s.videoDuration(c.fileURL); sec > 1 {
					c.total = icveRound2(sec * s.factor())
					c.durKnown = true
				}
			}
			cellName := c.name
			if cellName == "" {
				cellName = c.sourceId
			}
			onBeat := func(innerDone, innerTotal int) {
				if cb == nil {
					return
				}
				frac := 0.0
				if innerTotal > 0 {
					frac = float64(innerDone) / float64(innerTotal)
				}
				pct := (float64(doneInCourse) + frac) * 100 / float64(len(pending))
				cb(row.Name, pct, fmt.Sprintf("%s %d/%d", cellName, innerDone, innerTotal))
			}
			ok, err := s.brushCell(c, onBeat)
			if !ok {
				failures = append(failures, fmt.Errorf("%s 课件 %s 上报失败：%w", row.Name, c.sourceId, err))
				if err != nil && strings.Contains(err.Error(), "非开课时间") {
					hardStop = true
					break
				}
				continue
			}
			doneInCourse++
			doneCells++
			if cb != nil {
				cb(row.Name, float64(doneInCourse)*100/float64(len(pending)),
					fmt.Sprintf("已完成 %s（%d/%d）", cellName, doneInCourse, len(pending)))
			}
		}
		if course.kind == icveResource {
			s.zykFlush(course.infoId)
		}
	}
	if cb != nil {
		cb("完成", 100, fmt.Sprintf("职教刷课结束 %d/%d", doneCells, totalCells))
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return nil
}

// ---------------------------------------------------------------------------
// 作业只读扫描

// ScanHomework 扫描三套后台中混在课件树的作业/测验/考试/讨论，只读不改。
func (s *Icve) ScanHomework() []core.HomeworkItem {
	if err := s.login(); err != nil {
		return nil
	}
	rows, err := s.courses(false)
	if err != nil {
		return nil
	}
	out := make([]core.HomeworkItem, 0)
	var lookup []icveCourse
	lookupLoaded := false
	for ci, row := range rows {
		course := s.courseFromRow(row, &lookup, &lookupLoaded)
		cells, err := s.cellsForCourse(course)
		if err != nil {
			continue
		}
		for _, c := range cells {
			if !c.skip {
				continue
			}
			state := "1"
			if c.done || c.speed >= 100 {
				state = "4"
			}
			out = append(out, core.HomeworkItem{
				Platform:    "icve",
				Course:      row.Name,
				Name:        c.name,
				State:       state,
				Key:         c.sourceId,
				CourseIndex: ci + 1,
				Extra: map[string]string{
					"infoId":   course.infoId,
					"courseId": course.courseId,
					"classId":  course.classId,
					"kind":     course.kind,
					"fileType": c.fileType,
					"score":    fmt.Sprintf("%.0f%%", c.speed),
				},
			})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 登录态读写与状态校验

// LoadAuth 从 stateDir/session.json 读取 token/sso_token，并验证登录。
func (s *Icve) LoadAuth(slug, stateDir string) error {
	if !core.ValidSlug(slug) {
		return fmt.Errorf("无效的档案名：%q", slug)
	}
	s.slug = slug
	if stateDir == "" {
		stateDir = filepath.Join("profiles", slug, "state")
	}
	path := filepath.Join(stateDir, "session.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取登录态失败：%w", err)
	}
	sess := core.JObj(core.Parse(string(data)))
	rawSSO := core.JStr(sess, "sso_token")
	rawToken := core.JStr(sess, "token")
	if rawToken == "" {
		rawToken = core.JStr(sess, "access_token")
	}
	s.ssoToken = icveCleanToken(rawSSO)
	s.token = icveCleanToken(rawToken)
	if s.token == "" && icveLooksJWT(s.ssoToken) {
		s.token = s.ssoToken
	}
	if s.ssoToken == "" && s.token != "" && !icveLooksJWT(s.token) {
		s.ssoToken = s.token
	}
	if s.ssoToken == "" && s.token == "" {
		return fmt.Errorf("session.json 里没有 token 或 sso_token")
	}
	return s.login()
}

// SaveToken 保存清洗后的凭据；支持 UUID sso 票与已换好的 JWT。
func SaveToken(slug, token, stateDir string) error {
	if !core.ValidSlug(slug) {
		return fmt.Errorf("无效的档案名：%q", slug)
	}
	token = icveCleanToken(token)
	if token == "" {
		return fmt.Errorf("token 不能为空")
	}
	if stateDir == "" {
		stateDir = filepath.Join("profiles", slug, "state")
	}
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return err
	}
	sess := map[string]string{
		"sso_token": token,
		"saved_at":  time.Now().Format(time.RFC3339),
	}
	if icveLooksJWT(token) {
		sess["token"] = token
	}
	b, _ := json.MarshalIndent(sess, "", "  ")
	return os.WriteFile(filepath.Join(stateDir, "session.json"), b, 0644)
}

// VerifyLogin 登录态探测：换票 + getInfo，返回 VALID / EXPIRED / NONE。
func (s *Icve) VerifyLogin() string {
	if icveCleanToken(s.token) == "" && icveCleanToken(s.ssoToken) == "" {
		return "NONE"
	}
	if err := s.login(); err != nil {
		return "EXPIRED"
	}
	return "VALID"
}

// randomUUID 标准库实现的 UUID v4（大写，对应 Java UUID.randomUUID().toString().toUpperCase()）。
func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%08X-%04X-%04X-%04X-%012X", time.Now().UnixNano(), 0, 0, 0, 0)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
}
