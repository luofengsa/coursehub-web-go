// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

// 学习通课堂签到（当前实现二维码签到）：
//   - 扫描账号课程下的进行中签到活动（activelist + getAttendInfo）。
//   - 解析教师投屏二维码：SIGNIN:activeId=...&uid=...&enc=<ENC>-<suffix>。
//   - 预签反爬链（newsign/preSign → pptSign/analysis → analysis2），再提交 stuSignajax。
//   - 支持直接传入二维码原文或 enc（等价于伪造扫码），不依赖手机 App 扫码。

import (
	"encoding/json"
	"fmt"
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

// 可在测试中整体替换为 httptest URL。
var cxMobileBase = "https://mobilelearn.chaoxing.com"

// 测试可缩短预签后的等待；线上保持协议推荐的 500ms。
var cxSignPreSignDelay = 500 * time.Millisecond

// CxSigninActivity 一条进行中的学习通签到活动。
type CxSigninActivity struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	OtherID      int    `json:"otherId"`
	TypeName     string `json:"typeName"`
	Status       int    `json:"status"`
	StartTime    int64  `json:"startTime"`
	CourseID     string `json:"courseId"`
	ClassID      string `json:"classId"`
	CourseName   string `json:"courseName"`
	Signed       bool   `json:"signed"`
	AttendStatus int    `json:"attendStatus"`
	AttendText   string `json:"attendText,omitempty"`
}

// CxSigninInfo 活动详情（getPPTActiveInfo）。
type CxSigninInfo struct {
	ActiveID      string  `json:"activeId"`
	OtherID       int     `json:"otherId"`
	Status        int     `json:"status"`
	Name          string  `json:"name"`
	SignCode      string  `json:"signCode,omitempty"`
	LocationText  string  `json:"locationText"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
	LocationRange float64 `json:"locationRange"`
	AttendNum     int     `json:"attendNum"`
}

// CxQRContent 解析后的签到二维码内容。
type CxQRContent struct {
	Raw       string `json:"raw"`
	Source    string `json:"source"` // native | url | kv | enc | activeId
	ActiveID  string `json:"activeId"`
	Enc       string `json:"enc"`
	Code      string `json:"code,omitempty"`
	CourseID  string `json:"courseId"`
	Canonical string `json:"canonical"`
}

// CxSignRequest 二维码签到请求。Raw 可为扫码原文，也可显式提供 activeId/enc/courseId。
type CxSignRequest struct {
	Raw      string `json:"content"`
	ActiveID string `json:"activeId"`
	Enc      string `json:"enc"`
	Code     string `json:"code"`
	CourseID string `json:"courseId"`
}

// CxSignResult 二维码签到结果。
type CxSignResult struct {
	OK            bool     `json:"ok"`
	Signed        bool     `json:"signed"`
	AlreadySigned bool     `json:"alreadySigned,omitempty"`
	Expired       bool     `json:"expired,omitempty"`
	ActivityID    string   `json:"activityId"`
	CourseID      string   `json:"courseId,omitempty"`
	ClassID       string   `json:"classId,omitempty"`
	CourseName    string   `json:"courseName,omitempty"`
	ActivityName  string   `json:"activityName,omitempty"`
	TypeName      string   `json:"typeName,omitempty"`
	Name          string   `json:"name,omitempty"`
	Message       string   `json:"message"`
	Warnings      []string `json:"warnings,omitempty"`
	SubmittedAt   int64    `json:"submittedAt"`
}

// CxSigninTypeName 签到类型名称（按 otherId）。
func CxSigninTypeName(otherID int) string {
	switch otherID {
	case 0:
		return "普通签到"
	case 2:
		return "二维码签到"
	case 3:
		return "手势签到"
	case 4:
		return "位置签到"
	case 5:
		return "签到码签到"
	default:
		return fmt.Sprintf("其他活动(%d)", otherID)
	}
}

var (
	reCxDigits     = regexp.MustCompile(`^\d{1,24}$`)
	reCxEncToken   = regexp.MustCompile(`^[A-Za-z0-9_\-=.+/%]{6,512}$`)
	reCxAnalysis1  = regexp.MustCompile(`(?i)code\s*=\s*['"]\+?['"]([^'"]+)['"]`)
	reCxAnalysis2  = regexp.MustCompile(`(?i)code\s*=\s*['"]([^'"]+)['"]`)
	reCxAnalysisJs = regexp.MustCompile(`(?i)code\s*=\s*['"]\+\s*['"]([^'"]+)['"]`)
)

func cleanCxSignRaw(raw string) string {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	s = strings.Trim(s, "\"'")
	return strings.TrimSpace(s)
}

func parseCxSignKV(s string) url.Values {
	vals, err := url.ParseQuery(strings.TrimPrefix(s, "?"))
	if err == nil {
		out := url.Values{}
		for k, vs := range vals {
			lk := strings.ToLower(strings.TrimSpace(k))
			for _, v := range vs {
				out.Add(lk, v)
			}
		}
		return out
	}
	// 非严格 query：手动拆 key=value，并对值做 URL 解码。
	out := url.Values{}
	for _, part := range strings.Split(s, "&") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, _ := url.QueryUnescape(strings.TrimSpace(kv[0]))
		v, e := url.QueryUnescape(strings.TrimSpace(kv[1]))
		if e != nil {
			v = strings.TrimSpace(kv[1])
		}
		if k != "" {
			out.Set(strings.ToLower(k), v)
		}
	}
	return out
}

func signKVFirst(vals url.Values, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(vals.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

func validCxEnc(enc string) bool {
	if enc == "" || len(enc) < 3 || len(enc) > 512 {
		return false
	}
	for _, r := range enc {
		if r <= 0x20 || r == 0x7f || r == '"' || r == '\'' || r == '<' || r == '>' {
			return false
		}
	}
	return true
}

// ResolveCxQRContent 合并二维码原文与显式字段，并校验/规范化。
func ResolveCxQRContent(req CxSignRequest) (CxQRContent, error) {
	var out CxQRContent
	if strings.TrimSpace(req.Raw) != "" {
		parsed, err := ParseCxSignQR(req.Raw)
		if err != nil {
			return CxQRContent{}, err
		}
		out = parsed
	}
	if v := strings.TrimSpace(req.ActiveID); v != "" {
		out.ActiveID = v
	}
	if v := strings.TrimSpace(req.Enc); v != "" {
		out.Enc = v
	}
	if v := strings.TrimSpace(req.Code); v != "" {
		out.Code = v
	}
	if v := strings.TrimSpace(req.CourseID); v != "" {
		out.CourseID = v
	}
	if out.ActiveID != "" && !reCxDigits.MatchString(out.ActiveID) {
		return CxQRContent{}, fmt.Errorf("activeId 格式错误")
	}
	if out.Enc != "" && !validCxEnc(out.Enc) {
		return CxQRContent{}, fmt.Errorf("enc 格式错误")
	}
	if out.ActiveID == "" && out.Enc == "" && out.Code == "" {
		return CxQRContent{}, fmt.Errorf("请提供二维码内容或 enc/code")
	}
	if out.ActiveID != "" {
		out.Canonical = "SIGNIN:activeId=" + out.ActiveID
		if out.Enc != "" {
			out.Canonical += "&enc=" + url.QueryEscape(out.Enc)
		}
		if out.Code != "" {
			out.Canonical += "&code=" + url.QueryEscape(out.Code)
		}
	} else if out.Enc != "" {
		out.Canonical = "enc=" + url.QueryEscape(out.Enc)
	} else if out.Code != "" {
		out.Canonical = "code=" + url.QueryEscape(out.Code)
	}
	if out.Raw == "" {
		out.Raw = out.Canonical
	}
	return out, nil
}

// ParseCxSignQR 解析学习通签到二维码/分享链接/enc。
// 原生二维码：SIGNIN:activeId=<aid>&uid=...&enc=<ENC>-<suffix>；
// 兼容带 activeId/enc 的 URL、query 串、裸 enc，以及仅 activeId 的输入（需在请求中另给 enc）。
func ParseCxSignQR(raw string) (CxQRContent, error) {
	t := cleanCxSignRaw(raw)
	out := CxQRContent{Raw: t}
	if t == "" {
		return out, fmt.Errorf("请扫描或粘贴签到二维码内容")
	}
	upper := strings.ToUpper(t)
	var vals url.Values
	var body string
	switch {
	case strings.HasPrefix(upper, "SIGNIN:"):
		body = t[len("SIGNIN:"):]
		// 原生格式 enc 值带 "-<suffix>"；只截断 enc 值本身，避免误伤 suffix 后面的 code/c 参数。
		vals = parseCxSignKV(body)
		if enc := vals.Get("enc"); strings.Contains(enc, "-") {
			vals.Set("enc", strings.SplitN(enc, "-", 2)[0])
		}
		out.Source = "native"
	case strings.Contains(t, "://"):
		u, err := url.Parse(t)
		if err != nil {
			return out, fmt.Errorf("二维码链接解析失败")
		}
		vals = parseCxSignKV(u.RawQuery)
		body = u.RawQuery
		out.Source = "url"
	default:
		if strings.Contains(t, "=") {
			vals = parseCxSignKV(t)
			body = t
			out.Source = "kv"
		} else if reCxDigits.MatchString(t) {
			out.Source = "activeId"
			out.ActiveID = t
			out.Canonical = "SIGNIN:activeId=" + t
			return out, nil
		} else if reCxEncToken.MatchString(t) {
			out.Source = "enc"
			out.Enc = t
			out.Canonical = "enc=" + url.QueryEscape(t)
			return out, nil
		} else {
			return out, fmt.Errorf("无法识别的二维码内容")
		}
	}
	out.ActiveID = signKVFirst(vals, "activeid", "aid", "id")
	out.Enc = signKVFirst(vals, "enc")
	out.Code = signKVFirst(vals, "code", "signcode")
	out.CourseID = signKVFirst(vals, "courseid")
	if c := strings.TrimSpace(vals.Get("c")); c != "" {
		if out.Code == "" && !reCxDigits.MatchString(c) {
			out.Code = c
		} else if out.CourseID == "" && reCxDigits.MatchString(c) {
			out.CourseID = c
		}
	}
	// 原生二维码有时把 courseId 放在最后一个 key；仅在显式字段缺失时尝试推断。
	if out.CourseID == "" && body != "" {
		parts := strings.Split(body, "&")
		if len(parts) > 0 {
			if kv := strings.SplitN(parts[len(parts)-1], "=", 2); len(kv) == 2 {
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				if k == "courseid" {
					out.CourseID = strings.TrimSpace(kv[1])
				}
			}
		}
	}
	if out.ActiveID != "" && !reCxDigits.MatchString(out.ActiveID) {
		return out, fmt.Errorf("二维码 activeId 格式错误")
	}
	if out.Enc != "" && !validCxEnc(out.Enc) {
		return out, fmt.Errorf("二维码 enc 格式错误")
	}
	if out.ActiveID == "" && out.Enc == "" && out.Code == "" {
		return out, fmt.Errorf("二维码中未找到 activeId、enc 或 code")
	}
	if out.ActiveID != "" {
		out.Canonical = "SIGNIN:activeId=" + out.ActiveID
		if out.Enc != "" {
			out.Canonical += "&enc=" + url.QueryEscape(out.Enc)
		}
		if out.Code != "" {
			out.Canonical += "&code=" + url.QueryEscape(out.Code)
		}
	} else if out.Enc != "" {
		out.Canonical = "enc=" + url.QueryEscape(out.Enc)
	} else if out.Code != "" {
		out.Canonical = "code=" + url.QueryEscape(out.Code)
	}
	return out, nil
}

func cxSignUID(h *core.Http) string {
	if v := strings.TrimSpace(h.Cookie("_uid")); v != "" {
		return v
	}
	return strings.TrimSpace(h.Cookie("UID"))
}

func cxSignFID(h *core.Http) string {
	if v := strings.TrimSpace(h.Cookie("fid")); v != "" {
		return v
	}
	return "0"
}

func (s *Chaoxing) signinCourseRows() ([]core.CourseRow, error) {
	if s.signCoursesFn != nil {
		return s.signCoursesFn(false)
	}
	return s.Courses(false)
}

// SigninActivities 扫描账号课程下进行中的签到活动。
// courseFilter 为空扫描全部课程；错误课程写入 warnings 不中断其他课程。
func (s *Chaoxing) SigninActivities(courseFilter string) ([]CxSigninActivity, []string, error) {
	s.reloadCookies()
	if cxSignUID(s.http) == "" {
		return nil, nil, fmt.Errorf("学习通还没登录（缺少 _uid）")
	}
	rows, err := s.signinCourseRows()
	if err != nil {
		return nil, nil, err
	}
	filtered := make([]core.CourseRow, 0, len(rows))
	for _, r := range rows {
		if r.Platform != "" && r.Platform != "chaoxing" {
			continue
		}
		if courseFilter != "" && r.Key != courseFilter && r.Extra["courseId"] != courseFilter {
			continue
		}
		if strings.TrimSpace(r.Extra["clazzId"]) == "" {
			continue
		}
		filtered = append(filtered, r)
	}
	if len(filtered) == 0 {
		return []CxSigninActivity{}, nil, nil
	}
	jobs := make(chan core.CourseRow)
	var wg sync.WaitGroup
	var mu sync.Mutex
	out := []CxSigninActivity{}
	warnings := []string{}
	workers := 4
	if len(filtered) < workers {
		workers = len(filtered)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for row := range jobs {
				acts, err := s.signinActivitiesForCourse(row)
				mu.Lock()
				if err != nil {
					warnings = append(warnings, row.Name+": "+err.Error())
				} else {
					out = append(out, acts...)
				}
				mu.Unlock()
			}
		}()
	}
	for _, row := range filtered {
		jobs <- row
	}
	close(jobs)
	wg.Wait()
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartTime != out[j].StartTime {
			return out[i].StartTime > out[j].StartTime
		}
		return out[i].ID < out[j].ID
	})
	sort.Strings(warnings)
	return out, warnings, nil
}

func (s *Chaoxing) signinActivitiesForCourse(row core.CourseRow) ([]CxSigninActivity, error) {
	courseID := row.Key
	if courseID == "" {
		courseID = row.Extra["courseId"]
	}
	classID := row.Extra["clazzId"]
	if courseID == "" || classID == "" {
		return nil, fmt.Errorf("缺少 courseId/clazzId")
	}
	q := url.Values{}
	q.Set("fid", "0")
	q.Set("courseId", courseID)
	q.Set("classId", classID)
	q.Set("showNotStartedActive", "0")
	q.Set("_", fmt.Sprint(time.Now().UnixMilli()))
	r, err := s.http.Get(cxMobileBase+"/v2/apis/active/student/activelist?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if r.Status != 200 {
		return nil, fmt.Errorf("活动列表 HTTP %d", r.Status)
	}
	parsed := core.Parse(r.Body)
	if parsed == nil {
		return nil, fmt.Errorf("活动列表不是合法 JSON")
	}
	root := core.JObj(parsed)
	rawData, ok := root["data"].(map[string]interface{})
	if !ok || rawData == nil {
		return nil, fmt.Errorf("平台返回空数据（可能请求频繁）")
	}
	arr := core.JArr(rawData["activeList"])
	out := []CxSigninActivity{}
	for _, raw := range arr {
		m := core.JObj(raw)
		if core.JNum(m, "status", -1) != 1 {
			continue
		}
		other := core.JNum(m, "otherId", -1)
		if other < 0 || other > 5 {
			continue
		}
		id := strings.TrimSpace(core.JStr(m, "id"))
		if id == "" {
			continue
		}
		name := core.JStr(m, "nameOne")
		if name == "" {
			name = core.JStr(m, "name")
		}
		if name == "" {
			name = core.JStr(m, "name1")
		}
		if name == "" {
			name = core.JStr(m, "title")
		}
		act := CxSigninActivity{
			ID: id, Name: name, OtherID: other, TypeName: CxSigninTypeName(other),
			Status: 1, StartTime: int64(core.JFloat(m, "startTime", core.JFloat(m, "starttime", 0))),
			CourseID: courseID, ClassID: classID, CourseName: row.Name,
		}
		if signed, status, text, e := s.SigninAttendStatus(id); e == nil && status >= 0 {
			act.Signed, act.AttendStatus, act.AttendText = signed, status, text
		}
		out = append(out, act)
	}
	return out, nil
}

// SigninAttendStatus 查询个人在活动中的签到状态（0 待签到 / 1 已签 / 2 教师代签 /
// 4 请假 / 5 缺勤 / 7 病假 / 8 事假 / 9 迟到 / 10 早退 / 11 已过期 / 12 公假）。
func (s *Chaoxing) SigninAttendStatus(activeID string) (bool, int, string, error) {
	q := url.Values{}
	q.Set("activeId", activeID)
	q.Set("moreClassAttendEnc", "")
	r, err := s.http.Get(cxMobileBase+"/v2/apis/sign/getAttendInfo?"+q.Encode(), nil)
	if err != nil {
		return false, -1, "", err
	}
	if r.Status != 200 {
		return false, -1, "", fmt.Errorf("签到状态 HTTP %d", r.Status)
	}
	root := core.JObj(core.Parse(r.Body))
	data := core.JObj(root["data"])
	status := core.JNum(data, "status", -1)
	if status < 0 {
		status = core.JNum(root, "status", -1)
	}
	attended, text := CxAttendStatusMeta(status)
	return attended, status, text, nil
}

// CxAttendStatusMeta 把 getAttendInfo.status 映射为「是否已出勤」与中文状态。
func CxAttendStatusMeta(status int) (bool, string) {
	labels := map[int]string{
		0: "待签到", 1: "已签到", 2: "教师代签", 3: "已出勤", 4: "请假",
		5: "缺勤", 7: "病假", 8: "事假", 9: "迟到", 10: "早退", 11: "已过期", 12: "公假",
	}
	attended := status == 1 || status == 2 || status == 3 || status == 9
	if text, ok := labels[status]; ok {
		return attended, text
	}
	if status >= 0 {
		return false, fmt.Sprintf("状态%d", status)
	}
	return false, ""
}

// SigninActiveInfo 获取签到活动详情（姓名、位置、类型等）。
func (s *Chaoxing) SigninActiveInfo(activeID string) (CxSigninInfo, error) {
	s.reloadCookies()
	q := url.Values{}
	q.Set("activeId", activeID)
	q.Set("_", fmt.Sprint(time.Now().UnixMilli()))
	r, err := s.http.Get(cxMobileBase+"/v2/apis/active/getPPTActiveInfo?"+q.Encode(), nil)
	if err != nil {
		return CxSigninInfo{}, err
	}
	if r.Status != 200 {
		return CxSigninInfo{}, fmt.Errorf("签到详情 HTTP %d", r.Status)
	}
	parsed := core.Parse(r.Body)
	if parsed == nil {
		return CxSigninInfo{}, fmt.Errorf("签到详情不是合法 JSON")
	}
	root := core.JObj(parsed)
	rawData, ok := root["data"].(map[string]interface{})
	if !ok || len(rawData) == 0 {
		return CxSigninInfo{}, fmt.Errorf("签到详情为空（可能活动已结束或请求频繁）")
	}
	info := CxSigninInfo{
		ActiveID:      activeID,
		OtherID:       core.JNum(rawData, "otherId", -1),
		Status:        core.JNum(rawData, "status", -1),
		Name:          core.JStr(rawData, "name"),
		SignCode:      core.JStr(rawData, "signCode"),
		LocationText:  core.JStrDef(rawData, "locationText", core.JStr(rawData, "address")),
		Latitude:      core.JFloat(rawData, "locationLatitude", core.JFloat(rawData, "latitude", 0)),
		Longitude:     core.JFloat(rawData, "locationLongitude", core.JFloat(rawData, "longitude", 0)),
		LocationRange: core.JFloat(rawData, "locationRange", 0),
		AttendNum:     core.JNum(rawData, "attendNum", 0),
	}
	if info.Name == "" {
		info.Name = core.JStr(rawData, "stuName")
	}
	return info, nil
}

func (s *Chaoxing) signinSavedName() string {
	dir := s.stateDir
	if dir == "" {
		slug := s.slug
		if !core.ValidSlug(slug) {
			slug = "default"
		}
		dir = filepath.Join("profiles", slug, "state")
	}
	b, err := os.ReadFile(filepath.Join(dir, "chaoxing_nickname.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func extractCxAnalysisCode(body string) string {
	if i := strings.Index(body, "code='+'"); i >= 0 {
		rest := body[i+len("code='+'"):]
		if j := strings.Index(rest, "'"); j >= 0 {
			if v := strings.TrimSpace(rest[:j]); v != "" {
				return v
			}
		}
	}
	for _, re := range []*regexp.Regexp{reCxAnalysisJs, reCxAnalysis1, reCxAnalysis2} {
		if m := re.FindStringSubmatch(body); len(m) > 1 {
			if v := strings.TrimSpace(m[1]); v != "" && !strings.ContainsAny(v, " \t\r\n") {
				return v
			}
		}
	}
	return ""
}

func (s *Chaoxing) signinPreSign(act CxSigninActivity) []string {
	warnings := []string{}
	uid := cxSignUID(s.http)
	q := url.Values{}
	q.Set("courseId", act.CourseID)
	q.Set("classId", act.ClassID)
	q.Set("activePrimaryId", act.ID)
	q.Set("general", "1")
	q.Set("sys", "1")
	q.Set("ls", "1")
	q.Set("appType", "15")
	q.Set("tid", "")
	q.Set("uid", uid)
	q.Set("ut", "s")
	if r, err := s.http.Get(cxMobileBase+"/newsign/preSign?"+q.Encode(), nil); err != nil {
		warnings = append(warnings, "预签请求异常："+err.Error())
	} else if r.Status != 200 {
		warnings = append(warnings, fmt.Sprintf("预签 HTTP %d", r.Status))
	}
	aq := url.Values{}
	aq.Set("vs", "1")
	aq.Set("DB_STRATEGY", "RANDOM")
	aq.Set("aid", act.ID)
	r, err := s.http.Get(cxMobileBase+"/pptSign/analysis?"+aq.Encode(), nil)
	if err != nil {
		warnings = append(warnings, "预签分析请求异常："+err.Error())
	} else if r.Status != 200 {
		warnings = append(warnings, fmt.Sprintf("预签分析 HTTP %d", r.Status))
	} else if code := extractCxAnalysisCode(r.Body); code != "" {
		q2 := url.Values{}
		q2.Set("DB_STRATEGY", "RANDOM")
		q2.Set("code", code)
		if r2, e := s.http.Get(cxMobileBase+"/pptSign/analysis2?"+q2.Encode(), nil); e != nil {
			warnings = append(warnings, "预签二次分析请求异常："+e.Error())
		} else if r2.Status != 200 {
			warnings = append(warnings, fmt.Sprintf("预签二次分析 HTTP %d", r2.Status))
		}
	} else {
		warnings = append(warnings, "预签分析页未解析到动态 code（仍尝试提交）")
	}
	if cxSignPreSignDelay > 0 {
		time.Sleep(cxSignPreSignDelay)
	}
	return warnings
}

func signResponseOK(body string) bool {
	s := strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	if s == "" {
		return false
	}
	if strings.EqualFold(s, "success") {
		return true
	}
	if strings.HasPrefix(s, "{") {
		if o := core.JObj(core.Parse(s)); len(o) > 0 {
			for _, k := range []string{"result", "status", "success"} {
				if v, ok := o[k]; ok {
					switch x := v.(type) {
					case bool:
						return x
					case float64:
						return x != 0
					case string:
						l := strings.ToLower(strings.TrimSpace(x))
						return l == "1" || l == "true" || l == "success"
					}
				}
			}
			for _, k := range []string{"msg", "message", "errorMsg", "error"} {
				if v := strings.ToLower(core.JStr(o, k)); strings.Contains(v, "成功") || strings.Contains(v, "已签到") || strings.Contains(v, "签到过") {
					return true
				}
			}
			return false
		}
	}
	l := strings.ToLower(s)
	if strings.Contains(l, "失败") || strings.Contains(l, "错误") || strings.Contains(l, "过期") || strings.Contains(l, "invalid") || strings.Contains(l, "error") {
		return false
	}
	return strings.Contains(s, "成功") || strings.Contains(s, "已签到") || strings.Contains(s, "签到过") || strings.Contains(s, "已签") || strings.Contains(l, "success")
}

func (s *Chaoxing) submitQRSign(act CxSigninActivity, enc, code, name string, info CxSigninInfo) CxSignResult {
	uid := cxSignUID(s.http)
	fid := cxSignFID(s.http)
	loc, _ := json.Marshal(map[string]interface{}{
		"result": "1", "address": info.LocationText, "latitude": info.Latitude,
		"longitude": info.Longitude, "altitude": "0",
	})
	q := url.Values{}
	if enc != "" {
		q.Set("enc", enc)
	}
	if code != "" {
		q.Set("code", code)
	}
	q.Set("name", name)
	q.Set("activeId", act.ID)
	q.Set("uid", uid)
	q.Set("clientip", "")
	q.Set("location", string(loc))
	q.Set("latitude", "-1")
	q.Set("longitude", "-1")
	q.Set("fid", fid)
	q.Set("appType", "15")
	q.Set("deviceCode", "")
	q.Set("vpProbability", "-1")
	q.Set("vpStrategy", "")
	q.Set("courseId", act.CourseID)
	q.Set("validate", "")
	res := CxSignResult{
		ActivityID: act.ID, CourseID: act.CourseID, ClassID: act.ClassID,
		CourseName: act.CourseName, ActivityName: act.Name, TypeName: CxSigninTypeName(2),
		Name: name, SubmittedAt: time.Now().UnixMilli(),
	}
	r, err := s.http.Get(cxMobileBase+"/pptSign/stuSignajax?"+q.Encode(), nil)
	if err != nil {
		res.Message = "提交请求异常：" + err.Error()
		return res
	}
	body := strings.TrimSpace(strings.TrimPrefix(r.Body, "\ufeff"))
	if body == "" {
		body = fmt.Sprintf("平台返回空响应（HTTP %d）", r.Status)
	}
	if len(body) > 800 {
		body = body[:800] + "…"
	}
	res.Message = body
	res.OK = r.Status == 200 && signResponseOK(r.Body)
	res.Signed = res.OK
	if !res.OK && r.Status != 200 {
		res.Message = fmt.Sprintf("HTTP %d：%s", r.Status, body)
	}
	return res
}

// qrSignDetailExpired 对齐 ChaoxingSignFaker.isQRCodeExpired：
// 动态二维码带 code 时先查 /newsign/signDetail，isOver=1 或回传 signCode 不一致即过期。
func (s *Chaoxing) qrSignDetailExpired(activeID, code string) (bool, error) {
	if strings.TrimSpace(code) == "" {
		return false, nil
	}
	q := url.Values{}
	q.Set("activePrimaryId", activeID)
	q.Set("type", "1")
	q.Set("msg", code)
	r, err := s.http.Get(cxMobileBase+"/newsign/signDetail?"+q.Encode(), nil)
	if err != nil {
		return false, err
	}
	if r.Status != 200 {
		return false, fmt.Errorf("signDetail HTTP %d", r.Status)
	}
	root := core.JObj(core.Parse(r.Body))
	if len(root) == 0 {
		return false, fmt.Errorf("signDetail 返回为空")
	}
	if core.JNum(root, "isOver", 0) == 1 {
		return true, nil
	}
	if sc := strings.TrimSpace(core.JStr(root, "signCode")); sc != "" && sc != code {
		return true, nil
	}
	return false, nil
}

// SubmitQRSign 解析二维码内容/显式 enc，匹配进行中的二维码签到活动，并自动预签+提交。
func (s *Chaoxing) SubmitQRSign(req CxSignRequest) (CxSignResult, error) {
	s.reloadCookies()
	if cxSignUID(s.http) == "" {
		return CxSignResult{}, fmt.Errorf("学习通还没登录（缺少 _uid）")
	}
	qr, err := ResolveCxQRContent(req)
	if err != nil {
		return CxSignResult{}, err
	}
	if !validCxEnc(qr.Enc) && strings.TrimSpace(qr.Code) == "" {
		return CxSignResult{}, fmt.Errorf("缺少有效的签到 enc 或 code（请扫描/粘贴教师投屏二维码）")
	}
	filter := strings.TrimSpace(qr.CourseID)
	acts, warnings, err := s.SigninActivities(filter)
	if err != nil {
		return CxSignResult{}, err
	}
	findAct := func(list []CxSigninActivity) *CxSigninActivity {
		if qr.ActiveID != "" {
			for i := range list {
				if list[i].ID == qr.ActiveID {
					return &list[i]
				}
			}
			return nil
		}
		cands := []CxSigninActivity{}
		for _, a := range list {
			if a.OtherID == 2 {
				cands = append(cands, a)
			}
		}
		if len(cands) == 1 {
			return &cands[0]
		}
		return nil
	}
	act := findAct(acts)
	if act == nil && filter != "" {
		all, w2, e2 := s.SigninActivities("")
		if e2 == nil {
			acts = append(acts, all...)
			warnings = append(warnings, w2...)
			act = findAct(acts)
		}
	}
	if act == nil {
		if qr.ActiveID == "" {
			return CxSignResult{}, fmt.Errorf("未找到进行中的二维码签到活动，请先刷新签到列表或填写 activeId")
		}
		return CxSignResult{}, fmt.Errorf("未找到进行中的该签到活动（activeId=%s，可能已结束）", qr.ActiveID)
	}
	if act.OtherID != 2 {
		return CxSignResult{}, fmt.Errorf("活动 %s 是「%s」，当前版本仅支持二维码签到", act.ID, CxSigninTypeName(act.OtherID))
	}
	if act.Signed {
		return CxSignResult{
			OK: true, Signed: true, AlreadySigned: true, ActivityID: act.ID, CourseID: act.CourseID,
			ClassID: act.ClassID, CourseName: act.CourseName, ActivityName: act.Name,
			TypeName: CxSigninTypeName(2), Message: "已签到（无需重复提交）", SubmittedAt: time.Now().UnixMilli(),
		}, nil
	}
	if act.AttendStatus > 0 && act.AttendText != "" {
		return CxSignResult{
			OK: false, Signed: false, ActivityID: act.ID, CourseID: act.CourseID,
			ClassID: act.ClassID, CourseName: act.CourseName, ActivityName: act.Name,
			TypeName: CxSigninTypeName(2), Message: "当前签到状态为「" + act.AttendText + "」，不能提交二维码签到",
			SubmittedAt: time.Now().UnixMilli(),
		}, nil
	}
	if qr.Code != "" {
		if expired, e := s.qrSignDetailExpired(act.ID, qr.Code); e == nil && expired {
			return CxSignResult{
				OK: false, Signed: false, Expired: true, ActivityID: act.ID, CourseID: act.CourseID,
				ClassID: act.ClassID, CourseName: act.CourseName, ActivityName: act.Name,
				TypeName: CxSigninTypeName(2), Message: "二维码已过期，请重新上传或扫描教师当前二维码",
				SubmittedAt: time.Now().UnixMilli(),
			}, nil
		}
	}
	info, err := s.SigninActiveInfo(act.ID)
	if err != nil {
		return CxSignResult{}, err
	}
	if info.OtherID >= 0 && info.OtherID != 2 {
		return CxSignResult{}, fmt.Errorf("活动 %s 是「%s」，当前版本仅支持二维码签到", act.ID, CxSigninTypeName(info.OtherID))
	}
	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = s.signinSavedName()
	}
	warnings = append(warnings, s.signinPreSign(*act)...)
	res := s.submitQRSign(*act, qr.Enc, qr.Code, name, info)
	res.Warnings = warnings
	return res, nil
}
