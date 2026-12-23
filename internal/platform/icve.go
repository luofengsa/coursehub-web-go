// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

// icve.go —— 智慧职教（icve）完整刷课协议。
//
// 参考本地 icve-multi 以及 GitHub 上更新的 11273/zjy-work-answer、11273/mooc-work-answer、
// juba-zhang/icve-assistant 等项目的实测协议，同时兼容旧版与新版接口：
//   - SPOC / 职教云：myCourseListNew 分页、study/record 树、POST spoc/studyRecord（AES）；
//     新版支持标准/快速课程（isCriteria）与真实元数据页数/时长解析
//   - MOOC/AI 优课：新版 ai/course/courseInfo/myCourse + /course/studyRecord；旧版回退 zjy2 列表
//   - 资源库：新版 teacher/courseList/myCourseList + studyDesignList + 固定密钥 AES PUT /teacher/studyRecord；
//     旧版回退 teacher/courseInfoStudent/myCourseList + 明文 PUT /teacher/studyRecord/
//
// 登录支持两种凭据：sso 票（UUID，用 auth/passLogin 换票）或已经换好的 JWT（直接作 Bearer）。
// 三个域分别换票：zjy2 主 token、AI 域 Authorization/X-AI-Token、资源库域 Authorization。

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
	// URC 课件转码与元数据接口。
	URC = "https://urc.icve.com.cn/stage-api"
	// icveStageProductID 转码状态接口使用的 productId（来自最新版 zjy-work-answer）。
	icveStageProductID = "86f10208b7aa4d04b36c9600827a8272"
	// icveZykAESKey 新版资源库 /teacher/studyRecord 的固定 AES-128-ECB 密钥。
	icveZykAESKey = "djekiytolkijduey"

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
	zjyBase  string
	aiBase   string
	zykBase  string
	urcBase  string
	zykStuID string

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
		urcBase:      URC,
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
	apiNew   bool
	fast     bool
	raw      map[string]interface{}
}

type icveCourse struct {
	kind      string
	name      string
	courseId  string
	infoId    string
	classId   string
	apiNew    bool
	fast      bool
	startTime string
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
		// 新版 AI 域自己换票后直接作为 Authorization；同时带上旧版 X-AI-Token 兼容。
		if s.aiToken != "" {
			h["Authorization"] = "Bearer " + s.aiToken
			h["X-AI-Token"] = "Bearer " + s.aiToken
		} else if s.token != "" {
			h["Authorization"] = "Bearer " + s.token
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

// requestRawPut 发送原样 PUT 文本（资源库新版心跳要求原始 Base64，且不是 JSON 包装）。
func (s *Icve) requestRawPut(domain, path, raw, contentType string) (interface{}, int, error) {
	u := s.baseFor(domain) + "/" + strings.TrimLeft(path, "/")
	resp, err := s.http.PutRaw(u, raw, contentType, s.headersFor(domain, true))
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
	out, parseErr := core.ParseErr(text)
	if parseErr != nil {
		return nil, resp.Status, fmt.Errorf("非 JSON 响应：HTTP %d", resp.Status)
	}
	return out, resp.Status, nil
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

func icveTotalCount(raw interface{}) int {
	m, ok := raw.(map[string]interface{})
	if !ok {
		return -1
	}
	if _, ok := m["total"]; ok {
		return core.JNum(m, "total", -1)
	}
	if data, ok := m["data"].(map[string]interface{}); ok {
		if _, ok := data["total"]; ok {
			return core.JNum(data, "total", -1)
		}
	}
	return -1
}

// fetchPaged 拉取分页列表；新版课程接口都按 pageNum/pageSize + total 分页。
func (s *Icve) fetchPaged(domain, path string, base url.Values) ([]interface{}, error) {
	out := []interface{}{}
	seen := map[string]bool{}
	for page := 1; page <= 1000; page++ {
		q := url.Values{}
		for k, vs := range base {
			q[k] = append([]string(nil), vs...)
		}
		q.Set("pageNum", strconv.Itoa(page))
		q.Set("pageSize", "100")
		raw, _, err := s.requestRaw(domain, "GET", path, q, nil, true)
		if err != nil {
			if page == 1 {
				return nil, err
			}
			return nil, fmt.Errorf("第 %d 页请求失败：%w", page, err)
		}
		if code := icveCode(raw); code >= 0 && code != 200 && code != 0 {
			msg := icveMsg(raw)
			if msg == "" {
				msg = "code=" + strconv.Itoa(code)
			}
			return nil, fmt.Errorf("%s", msg)
		}
		rows := rowsOf(raw)
		total := icveTotalCount(raw)
		added := 0
		for _, r := range rows {
			key := ""
			if m, ok := r.(map[string]interface{}); ok {
				key = core.JStr(m, "id")
				if key == "" {
					cid := core.JStr(m, "courseId")
					info := core.JStr(m, "courseInfoId")
					classID := core.JStr(m, "classId")
					if cid != "" || info != "" || classID != "" {
						key = cid + "|" + info + "|" + classID
					}
				}
			}
			if key == "" {
				rawRow, _ := json.Marshal(r)
				key = string(rawRow)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, r)
			added++
		}
		if total >= 0 && len(out) >= total {
			return out, nil
		}
		if len(rows) == 0 {
			if total >= 0 && len(out) < total {
				return nil, fmt.Errorf("分页提前结束：已取 %d / %d", len(out), total)
			}
			return out, nil
		}
		if added == 0 {
			if total >= 0 && len(out) < total {
				return nil, fmt.Errorf("分页未前进：已取 %d / %d", len(out), total)
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("分页数量超过上限")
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
		s.zykStuID = ""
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
	// 新版 AI 域 getInfo 是 /system/baseUser/info；旧平台没有此路由时保持兼容不当作换票失败。
	if raw, status, err := s.requestRaw("ai", "GET", "system/baseUser/info", nil, nil, true); err == nil {
		if code := icveCode(raw); code >= 0 && code != 200 {
			s.aiToken = ""
			s.setLastError("AI 域令牌无效：" + icveMsg(raw))
			return false
		}
		// 新版直接返回 data 对象；仅用于确认接口可用，不强制更新主域 stuID。
		_ = icveObjectData(raw)
	} else if status == 401 || status == 403 {
		s.aiToken = ""
		s.setLastError("AI 域令牌无效：" + err.Error())
		return false
	}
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
	// 新版资源库 getInfo 用 /system/user/getInfo，且使用 zyk 自己的 token。
	if raw, status, err := s.requestRaw("zyk", "GET", "system/user/getInfo", nil, nil, true); err == nil {
		if code := icveCode(raw); code >= 0 && code != 200 {
			s.zykToken = ""
			s.setLastError("资源库域令牌无效：" + icveMsg(raw))
			return false
		}
		root := core.JObj(raw)
		user := core.JObj(root["user"])
		if len(user) == 0 {
			user = icveObjectData(raw)
		}
		if uid := core.JStr(user, "userId"); uid != "" {
			s.zykStuID = uid
		}
	} else if status == 401 || status == 403 {
		s.zykToken = ""
		s.setLastError("资源库域令牌无效：" + err.Error())
		return false
	}
	if s.zykStuID == "" {
		s.zykStuID = s.stuID
	}
	return true
}

// icveObjectData 去掉 {code,data} 外壳：有 data 对象时返回 data，否则返回原对象。
func icveObjectData(raw interface{}) map[string]interface{} {
	root := core.JObj(raw)
	if data, ok := root["data"].(map[string]interface{}); ok {
		return data
	}
	return root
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
				"api":       map[bool]string{true: "new", false: "old"}[c.apiNew],
				"startTime": c.startTime,
			},
		}
		if c.fast {
			row.Extra["fast"] = "1"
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
	fast := false
	if kind == icveSpoc {
		if _, exists := m["isCriteria"]; exists {
			fast = core.JNum(m, "isCriteria", 1) == 0
		}
	}
	startTime := core.JStr(m, "startTime")
	if info == "" && kind == icveMooc {
		// 新版 AI 课程列表把 courseInfoId 放在 id 字段。
		info = core.JStr(m, "id")
	}
	if cid == "" && info == "" {
		return icveCourse{}, false
	}
	return icveCourse{kind: kind, name: name, courseId: cid, infoId: info, classId: classID,
		fast: fast, startTime: startTime}, true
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

	// SPOC / 职教云：新版 myCourseListNew 分页（含标准/快速课程标记），失败回退旧接口。
	spocNew := true
	rows, err := s.fetchPaged("zjy2", "spoc/courseInfoStudent/myCourseListNew", url.Values{})
	if err != nil || len(rows) == 0 {
		firstErr := err
		spocNew = false
		rows, err = s.fetchPaged("zjy2", "spoc/courseInfoStudent/myCourseList", url.Values{"flag": {"3"}})
		if err != nil || len(rows) == 0 {
			rows2, err2 := s.fetchPaged("zjy2", "spoc/courseInfoStudent/app/myCourseList", nil)
			if err2 == nil && len(rows2) > 0 {
				rows, err = rows2, nil
			} else if err == nil {
				err = firstErr
				if err == nil {
					err = err2
				}
			}
		}
	}
	for _, r := range rows {
		if c, ok := icveCourseFromMap(icveSpoc, r); ok {
			c.apiNew = spocNew
			add(c)
		}
	}
	if err != nil && len(rows) == 0 {
		errs = append(errs, fmt.Errorf("SPOC 列课失败：%w", err))
	}

	// MOOC 学院：新版走 AI 域 course/courseInfo/myCourse；旧版回退 zjy2 列表。
	moocRows := []interface{}{}
	var moocErr error
	moocNew := false
	if s.ensureAI() {
		moocRows, moocErr = s.fetchPaged("ai", "course/courseInfo/myCourse",
			url.Values{"queryStatus": {"1"}, "queryType": {"1"}})
		if moocErr == nil && len(moocRows) > 0 {
			moocNew = true
		}
	} else {
		moocErr = fmt.Errorf("%s", s.lastError)
	}
	if !moocNew {
		oldRows, oldErr := s.fetchPaged("zjy2", "spoc/course/mooc/getMyCourseList", url.Values{"type": {"1"}})
		if oldErr == nil && len(oldRows) > 0 {
			moocRows, moocErr, moocNew = oldRows, nil, false
		} else if len(moocRows) == 0 {
			if oldErr != nil {
				moocErr = oldErr
			}
		}
	}
	for _, r := range moocRows {
		if c, ok := icveCourseFromMap(icveMooc, r); ok {
			c.apiNew = moocNew
			add(c)
		}
	}
	if moocErr != nil && len(moocRows) == 0 {
		errs = append(errs, fmt.Errorf("MOOC 列课失败：%w", moocErr))
	}

	// 资源库：新版 teacher/courseList/myCourseList 分页；旧版回退 teacher/courseInfoStudent/myCourseList。
	if !s.ensureZyk() {
		msg := s.lastError
		if msg == "" {
			msg = "资源库域换票失败"
		}
		errs = append(errs, fmt.Errorf("%s", msg))
	} else {
		zykNew := true
		zrows, zerr := s.fetchPaged("zyk", "teacher/courseList/myCourseList", url.Values{"flag": {"1"}})
		if zerr != nil || len(zrows) == 0 {
			old, oldErr := s.fetchPaged("zyk", "teacher/courseInfoStudent/myCourseList", nil)
			if oldErr == nil && len(old) > 0 {
				zrows, zerr, zykNew = old, nil, false
			} else if zerr == nil {
				zerr = oldErr
			}
		}
		for _, r := range zrows {
			if c, ok := icveCourseFromMap(icveResource, r); ok {
				c.apiNew = zykNew
				add(c)
			}
		}
		if zerr != nil && len(zrows) == 0 {
			errs = append(errs, fmt.Errorf("资源库列课失败：%w", zerr))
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
	"图片": true, "图文": true, "img": true, "image": true, "jpg": true, "jpeg": true,
	"png": true, "gif": true, "bmp": true, "webp": true,
}

var icveVideoTypes = map[string]bool{
	"video": true, "mp4": true, "avi": true, "mov": true, "flv": true, "wmv": true,
	"mpg": true, "mpeg": true, "m4v": true, "mkv": true, "webm": true, "3gp": true,
	"音频": true, "audio": true, "mp3": true, "wav": true, "wma": true,
	"m4a": true, "aac": true, "flac": true, "ogg": true,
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
	if name == "" {
		name = core.JStr(node, "title")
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
		apiNew: course.apiNew, fast: course.fast, raw: node,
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
	if c.fast {
		return s.cellsSpocFast(c)
	}
	out := []cell{}
	visited := map[string]bool{}
	seenCell := map[string]bool{}
	var firstErr error
	var walk func(level int, parent string, depth int)
	var consume func(node map[string]interface{}, parent string, level, depth int)
	consume = func(node map[string]interface{}, parent string, level, depth int) {
		if depth > 10 {
			return
		}
		ft := core.JStr(node, "fileType")
		id := core.JStr(node, "id")
		if id == "" && ft == "" {
			return
		}
		if children := core.JArr(node["children"]); len(children) > 0 {
			for _, rawChild := range children {
				consume(core.JObj(rawChild), id, level, depth+1)
			}
			return
		}
		if icveIsContainer(ft) && id != "" {
			walk(level+1, id, depth+1)
			return
		}
		cc := s.makeCell(c, node, parent)
		if cc.sourceId != "" && seenCell[cc.sourceId] {
			return
		}
		seenCell[cc.sourceId] = true
		out = append(out, cc)
	}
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
			consume(node, parent, level, depth)
		}
	}
	walk(1, "0", 0)
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// cellsSpocFast 拉取快速课程的活动日期，再按日期读取活动下的课件。
func (s *Icve) cellsSpocFast(c icveCourse) ([]cell, error) {
	startDate := "1970-01-01"
	if len(c.startTime) >= 10 {
		startDate = c.startTime[:10]
	}
	q := url.Values{
		"courseId": {c.courseId}, "courseInfoId": {c.infoId}, "classId": {c.classId},
		"startDate": {startDate}, "endDate": {time.Now().Add(24 * time.Hour).Format("2006-01-02")},
		"teachType": {"1"},
	}
	activities, err := s.fetchPaged("zjy2", "spoc/courseFaceTeachActivity/getStudentTeachDate", q)
	if err != nil {
		return nil, err
	}
	out := []cell{}
	seen := map[string]bool{}
	for _, rawAct := range activities {
		act := core.JObj(rawAct)
		date := core.JStr(act, "dateStr")
		actID := core.JStr(act, "id")
		q2 := url.Values{
			"courseId": {c.courseId}, "courseInfoId": {c.infoId}, "classId": {c.classId},
			"teachType": {"1"}, "startDate": {date}, "EndDate": {date}, "requireType": {"2"},
		}
		raw, _, err := s.requestRaw("zjy2", "GET", "spoc/courseFaceTeachInfo/fast/student/info", q2, nil, true)
		if err != nil {
			continue
		}
		for _, r := range rowsOf(raw) {
			node := core.JObj(r)
			id := core.JStr(node, "id")
			if id == "" {
				id = core.JStr(node, "activityId")
			}
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			node["id"] = id
			if core.JStr(node, "name") == "" {
				node["name"] = core.JStr(node, "title")
			}
			cc := s.makeCell(c, node, actID)
			cc.fast = true
			out = append(out, cc)
		}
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
	expanded := map[string]bool{}
	addCell := func(node map[string]interface{}, topChapter string) {
		cc := s.makeCell(c, node, topChapter)
		if topChapter != "" {
			// 新版 AI 上报使用顶层章节 ID 作为 parentId（叶子自身 parentId 可能是节 ID）。
			cc.parentId = topChapter
		}
		if cc.sourceId != "" {
			if seen[cc.sourceId] {
				return
			}
			seen[cc.sourceId] = true
		}
		out = append(out, cc)
	}
	var loadChildren func(parent, topChapter string, depth int)
	var processMoocNode func(node map[string]interface{}, parent, topChapter string, depth int)
	loadChildren = func(parent, topChapter string, depth int) {
		if depth > 8 || parent == "" || expanded[parent] {
			return
		}
		expanded[parent] = true
		q := url.Values{"courseInfoId": {c.infoId}, "courseId": {c.courseId}, "parentId": {parent}}
		rows, err := s.fetchRows("ai", "course/courseDesign/getCellList", q)
		if err != nil {
			return
		}
		for _, raw := range rows {
			node := core.JObj(raw)
			children := core.JArr(node["children"])
			if len(children) > 0 {
				id := core.JStr(node, "id")
				if id == "" {
					id = parent
				}
				for _, ch := range children {
					processMoocNode(core.JObj(ch), id, topChapter, depth+1)
				}
				continue
			}
			ft := core.JStr(node, "fileType")
			id := core.JStr(node, "id")
			if icveIsContainer(ft) && id != "" {
				loadChildren(id, topChapter, depth+1)
				continue
			}
			addCell(node, topChapter)
		}
	}
	processMoocNode = func(node map[string]interface{}, parent, topChapter string, depth int) {
		if depth > 8 {
			return
		}
		children := core.JArr(node["children"])
		id := core.JStr(node, "id")
		if len(children) > 0 {
			if id == "" {
				id = parent
			}
			for _, ch := range children {
				processMoocNode(core.JObj(ch), id, topChapter, depth+1)
			}
			return
		}
		ft := core.JStr(node, "fileType")
		if icveIsContainer(ft) && id != "" {
			loadChildren(id, topChapter, depth+1)
			return
		}
		addCell(node, topChapter)
	}

	q := url.Values{"courseInfoId": {c.infoId}, "courseId": {c.courseId}}
	roots, rootErr := s.fetchRows("ai", "course/courseDesign/getStudentDesignList", q)
	if rootErr == nil && len(roots) > 0 {
		for _, raw := range roots {
			node := core.JObj(raw)
			rootID := core.JStr(node, "id")
			ft := core.JStr(node, "fileType")
			children := core.JArr(node["children"])
			if len(children) > 0 {
				for _, ch := range children {
					processMoocNode(core.JObj(ch), rootID, rootID, 1)
				}
				continue
			}
			if icveIsContainer(ft) || c.apiNew {
				before := len(out)
				loadChildren(rootID, rootID, 1)
				if len(out) > before || icveIsContainer(ft) {
					continue
				}
			}
			addCell(node, rootID)
		}
	}
	if len(out) == 0 {
		loadChildren("0", "0", 0)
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
	out := []cell{}
	seen := map[string]bool{}
	addCell := func(node map[string]interface{}, parent string) {
		cc := s.makeCell(c, node, parent)
		if cc.sourceId != "" && seen[cc.sourceId] {
			return
		}
		if cc.sourceId != "" {
			seen[cc.sourceId] = true
		}
		out = append(out, cc)
	}

	// 新版资源库直接返回完整嵌套树。
	if c.apiNew {
		qNew := url.Values{"courseInfoId": {c.infoId}}
		raw, _, err := s.requestRaw("zyk", "GET", "teacher/courseContent/studyDesignList", qNew, nil, true)
		if err == nil && (icveCode(raw) < 0 || icveCode(raw) == 200) {
			var consume func(node map[string]interface{}, parent string, depth int)
			consume = func(node map[string]interface{}, parent string, depth int) {
				if depth > 8 {
					return
				}
				id := core.JStr(node, "id")
				ft := core.JStr(node, "fileType")
				children := core.JArr(node["children"])
				if len(children) > 0 {
					for _, ch := range children {
						consume(core.JObj(ch), id, depth+1)
					}
					return
				}
				if icveIsContainer(ft) {
					return
				}
				addCell(node, parent)
			}
			for _, r := range rowsOf(raw) {
				consume(core.JObj(r), "", 0)
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}

	qm := url.Values{"courseInfoId": {c.infoId}}
	modulesRaw, _, err := s.requestRaw("zyk", "GET", "teacher/courseContent/studyMoudleList", qm, nil, true)
	if err != nil {
		return out, err
	}
	modules := rowsOf(modulesRaw)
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
			if children := core.JArr(node["children"]); len(children) > 0 {
				for _, ch := range children {
					addCell(core.JObj(ch), core.JStr(node, "id"))
				}
				continue
			}
			if icveIsContainer(ft) {
				walk(core.JStr(node, "id"), level+1, depth+1)
				continue
			}
			addCell(node, parent)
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
// 课程元数据（时长 / 页数）：新版平台不再允许用 600 秒兜底冒充完成

func icveDurationSeconds(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) && x > 0 {
			return x
		}
	case int:
		if x > 0 {
			return float64(x)
		}
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if strings.Contains(s, ":") {
			parts := strings.Split(s, ":")
			if len(parts) > 3 {
				return 0
			}
			total, mult := 0.0, 1.0
			for i := len(parts) - 1; i >= 0; i-- {
				n, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
					return 0
				}
				total += n * mult
				mult *= 60
			}
			return total
		}
		n, err := strconv.ParseFloat(s, 64)
		if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n > 0 {
			return n
		}
	}
	return 0
}

func icveFirstDuration(m map[string]interface{}, keys ...string) float64 {
	for _, k := range keys {
		if sec := icveDurationSeconds(m[k]); sec > 0 {
			return sec
		}
	}
	return 0
}

// icveFileMetadata 解析节点 fileUrl：可能是 JSON 字符串、dict、或直接 URL。
func icveFileMetadata(node map[string]interface{}) map[string]interface{} {
	raw, ok := node["fileUrl"]
	if !ok {
		return map[string]interface{}{}
	}
	if m, ok := raw.(map[string]interface{}); ok {
		return m
	}
	s := strings.TrimSpace(icveScalar(raw))
	if s == "" {
		return map[string]interface{}{}
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return map[string]interface{}{"url": s, "ossOriUrl": s}
	}
	if strings.HasPrefix(s, "{") {
		return core.JObj(core.Parse(s))
	}
	return map[string]interface{}{"url": s}
}

func icvePageCount(m map[string]interface{}) int {
	for _, k := range []string{"page_count", "pageCount", "pages", "pageNum"} {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		n := int(icveDurationSeconds(v))
		if n > 0 && float64(n) == icveDurationSeconds(v) {
			return n
		}
	}
	return 0
}

func icveMediaKey(node, meta map[string]interface{}) string {
	for _, k := range []string{"url", "urlShort", "fileUrl", "filePath"} {
		if m := meta[k]; m != nil {
			if s, ok := m.(string); ok && strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "http") {
				return strings.TrimSpace(s)
			}
		}
	}
	for _, k := range []string{"urlShort", "filePath"} {
		if s := core.JStr(node, k); s != "" {
			return s
		}
	}
	return ""
}

func (s *Icve) stageStatus(key, token string) map[string]interface{} {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	base := s.urcBase
	if base == "" {
		base = URC
	}
	u := strings.TrimRight(base, "/") + "/" + strings.TrimLeft(key, "/") + "/status?productId=" + icveStageProductID
	headers := map[string]string{"Accept": "application/json, text/plain, */*"}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	resp, err := s.http.PostRaw(u, "", "", headers)
	if err != nil || resp.Status >= 400 {
		return nil
	}
	root := core.JObj(core.Parse(resp.Body))
	if args := core.JObj(root["args"]); len(args) > 0 {
		return args
	}
	return root
}

func (s *Icve) spocDocPages(fileURL string) int {
	fileURL = strings.TrimSpace(fileURL)
	if fileURL == "" {
		return 0
	}
	q := url.Values{"fileUrl": {fileURL}}
	raw, _, err := s.requestRaw("zjy2", "GET", "spoc/oss/getUrlPngs", q, nil, true)
	if err != nil {
		return 0
	}
	if icveCode(raw) >= 0 && icveCode(raw) != 200 {
		return 0
	}
	return len(rowsOf(raw))
}

func (s *Icve) resourceContent(sourceID string) map[string]interface{} {
	if strings.TrimSpace(sourceID) == "" {
		return nil
	}
	raw, _, err := s.requestRaw("zyk", "GET", "teacher/courseContent/"+url.PathEscape(sourceID), nil, nil, true)
	if err != nil {
		return nil
	}
	data := icveObjectData(raw)
	if len(data) == 0 {
		return nil
	}
	return data
}

// resolveCellTotal 读取平台真实时长/页数；新版元数据缺失时返回错误而不是猜 600 秒。
func (s *Icve) resolveCellTotal(c cell) (float64, error) {
	if !c.apiNew {
		return c.total, nil
	}
	ft := strings.ToLower(strings.TrimSpace(c.fileType))
	if icveIsImage(ft) {
		return 1, nil
	}
	node := c.raw
	meta := icveFileMetadata(node)
	if c.kind == icveResource {
		if extra := s.resourceContent(c.sourceId); len(extra) > 0 {
			if node == nil {
				node = map[string]interface{}{}
			}
			for k, v := range extra {
				if _, exists := node[k]; !exists {
					node[k] = v
				}
			}
			if fm := icveFileMetadata(extra); len(fm) > 0 {
				for k, v := range fm {
					if _, exists := meta[k]; !exists {
						meta[k] = v
					}
				}
			}
		}
	}
	if icveIsVideo(ft) {
		sec := icveFirstDuration(node, "duration", "videoTime", "audioTime")
		if sec <= 0 {
			sec = icveFirstDuration(meta, "duration", "videoTime", "audioTime")
		}
		if sec <= 0 {
			if key := icveMediaKey(node, meta); key != "" {
				tok := s.token
				if c.kind == icveResource {
					tok = s.zykToken
				} else if c.kind == icveMooc {
					tok = s.aiToken
				}
				if args := s.stageStatus(key, tok); len(args) > 0 {
					sec = icveFirstDuration(args, "duration", "videoTime", "audioTime")
				}
			}
		}
		if sec <= 0 && c.fileURL != "" {
			sec = s.videoDuration(c.fileURL)
		}
		if sec > 0 {
			return icveRound2(sec * s.factor()), nil
		}
		return 0, fmt.Errorf("平台未提供有效的音视频时长，等待元数据就绪后重试")
	}
	// 文档 / 图片 / 图文
	pages := icvePageCount(node)
	if pages <= 0 {
		pages = icvePageCount(meta)
	}
	if pages <= 0 && c.kind == icveSpoc {
		fileURL := core.JStr(meta, "url")
		if fileURL == "" {
			fileURL = c.fileURL
		}
		pages = s.spocDocPages(fileURL)
	}
	if pages > 0 {
		return float64(pages), nil
	}
	if c.kind == icveSpoc {
		return 0, fmt.Errorf("文档页数未知或课件尚未转换完成")
	}
	// 新版 AI/资源库对未知文档页数按 1 计。
	return 1, nil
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
	b64, err := icveAESBase64(record, icveAESKey(token))
	if err != nil {
		return nil, err
	}
	b64 = strings.ReplaceAll(b64, "%", "%25")
	b64 = strings.ReplaceAll(b64, "+", "%2B")
	return map[string]interface{}{"param": b64}, nil
}

// icveEncryptParamNew 新版 zjy-work-answer 使用 urllib.parse.quote(base64)：额外编码 '='。
func icveEncryptParamNew(record map[string]interface{}, token string) (map[string]interface{}, error) {
	if token == "" {
		return nil, fmt.Errorf("没有 token，无法加密心跳")
	}
	b64, err := icveAESBase64(record, icveAESKey(token))
	if err != nil {
		return nil, err
	}
	b64 = strings.ReplaceAll(b64, "%", "%25")
	b64 = strings.ReplaceAll(b64, "+", "%2B")
	b64 = strings.ReplaceAll(b64, "=", "%3D")
	return map[string]interface{}{"param": b64}, nil
}

// icveAESBase64 AES-128-ECB + PKCS7 + Base64（不做外层百分号转义）。
func icveAESBase64(record map[string]interface{}, key []byte) (string, error) {
	plain := []byte(icvePyJSON(record))
	padLen := aes.BlockSize - len(plain)%aes.BlockSize
	padded := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	enc := make([]byte, len(padded))
	for i := 0; i < len(padded); i += aes.BlockSize {
		block.Encrypt(enc[i:i+aes.BlockSize], padded[i:i+aes.BlockSize])
	}
	return base64.StdEncoding.EncodeToString(enc), nil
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

// spocBeatNew 新版 SPOC 保存：一次提交真实总量，AES 字段为最新版 zjy 的 7 个字段。
func (s *Icve) spocBeatNew(c cell) bool {
	if s.token == "" {
		s.setLastError("没有 token，无法加密心跳")
		return false
	}
	total := icveRound2(c.total)
	if total <= 0 {
		total = 1
	}
	studyTime := int(math.Ceil(total)) + 12
	record := map[string]interface{}{
		"courseInfoId": c.infoId,
		"classId":      c.classId,
		"studyTime":    studyTime,
		"sourceId":     c.sourceId,
		"totalNum":     total,
		"actualNum":    total,
		"lastNum":      total,
	}
	if c.fast {
		record["type"] = 1
	}
	body, err := icveEncryptParamNew(record, s.token)
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	path := "spoc/studyRecord"
	if c.fast {
		path = "spoc/fast/course/study"
	}
	raw, _, err := s.requestRaw("zjy2", "POST", path, nil, body, true)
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

// moocBeatNew 新版 AI 学院保存：Authorization 使用 AI 域自己的 token，parentId 为顶层章节。
func (s *Icve) moocBeatNew(c cell) bool {
	if !s.ensureAI() {
		return false
	}
	total := icveRound2(c.total)
	if total <= 0 {
		total = 1
	}
	if icveIsImage(c.fileType) {
		total = 1
	}
	studySeconds := total
	if icveIsVideo(c.fileType) {
		// 快速模式只记录真实运行时间；完成度由 actual/last/total 表达，时长口径留给平台读回核对。
		studySeconds = 1
	}
	record := map[string]interface{}{
		"courseId":      c.courseId,
		"courseInfoId":  c.infoId,
		"parentId":      c.parentId,
		"sourceId":      c.sourceId,
		"actualNum":     total,
		"lastNum":       total,
		"totalNum":      total,
		"studyDuration": icveRound2(studySeconds),
	}
	raw, _, err := s.requestRaw("ai", "POST", "course/studyRecord", nil, record, true)
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	if icveCode(raw) == 200 {
		return true
	}
	msg := icveMsg(raw)
	if msg == "" {
		msg = fmt.Sprintf("MOOC 心跳返回 code=%d", icveCode(raw))
	}
	s.setLastError(msg)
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

// zykBeatNew 新版资源库：PUT /teacher/studyRecord（无尾斜杠），正文是固定密钥 AES 加密后的原始 Base64。
func (s *Icve) zykBeatNew(c cell) bool {
	if !s.ensureZyk() {
		return false
	}
	total := icveRound2(c.total)
	if total <= 0 || icveIsImage(c.fileType) {
		total = 1
	}
	studentID := s.zykStuID
	if studentID == "" {
		studentID = s.stuID
	}
	payload := map[string]interface{}{
		"courseInfoId": c.infoId,
		"id":           nil,
		"parentId":     c.parentId,
		"studyTime":    total,
		"sourceId":     c.sourceId,
		"studentId":    studentID,
		"actualNum":    total,
		"lastNum":      total,
		"totalNum":     total,
	}
	raw64, err := icveAESBase64(payload, []byte(icveZykAESKey))
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	raw, _, err := s.requestRawPut("zyk", "teacher/studyRecord", raw64, "")
	if err != nil {
		s.setLastError(err.Error())
		return false
	}
	code := icveCode(raw)
	if code == 200 || code == 0 {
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
	if c.apiNew {
		// 新版为一次性完整申报（c.total 已由 resolveCellTotal 更新）。
		switch c.kind {
		case icveSpoc:
			return s.spocBeatNew(c)
		case icveMooc:
			return s.moocBeatNew(c)
		case icveResource:
			return s.zykBeatNew(c)
		}
	}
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
	apiNew := ex["api"] == "new"
	fast := ex["fast"] == "1"
	startTime := ex["startTime"]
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
		apiNew: apiNew, fast: fast, startTime: startTime,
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
	if c.apiNew {
		// 新版平台一次提交完整进度；超时不盲目重复请求，避免服务端已入账后重复累计时长。
		if onBeat != nil {
			onBeat(0, 1)
		}
		if !s.beat(c, c.total) {
			msg := s.lastError
			if msg == "" {
				msg = "心跳被拒"
			}
			return false, fmt.Errorf("%s（%s）", msg, c.name)
		}
		if onBeat != nil {
			onBeat(1, 1)
		}
		if c.kind == icveSpoc {
			// 新版 zjy 保存接口成功即提交成功；旧路径仍用 getStudyCellInfo 回读。
			if _, speed, err := s.spocProgress(c); err == nil && speed > 0 && speed < 99.0 {
				return false, fmt.Errorf("回读进度只有 %.0f%%（%s）", speed, c.name)
			}
		}
		return true, nil
	}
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
			if c.apiNew {
				total, err := s.resolveCellTotal(c)
				if err != nil {
					failures = append(failures, fmt.Errorf("%s 课件 %s：%w", row.Name, c.name, err))
					continue
				}
				c.total = total
				c.durKnown = true
			} else if !c.image && !c.durKnown && c.fileURL != "" {
				// 旧版树里没时长时，尝试 Range 读视频头；失败保留 600 秒兜底。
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
		if course.kind == icveResource && !course.apiNew {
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
				Category:    "other",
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
