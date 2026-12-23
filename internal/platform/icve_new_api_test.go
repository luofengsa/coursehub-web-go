// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"crypto/aes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type icveNewCellState struct {
	total float64
	speed float64
	saves int
	last  map[string]interface{}
}

type icveNewMock struct {
	mu          sync.Mutex
	cells       map[string]*icveNewCellState
	spocPages   map[int]int
	urcCalls    int
	oldSaves    int
	infoAI      int
	infoZYK     int
	listP2      int
	aiAuthSeen  string
	zykAuthSeen string
}

func newIcveNewMock() *icveNewMock {
	return &icveNewMock{cells: map[string]*icveNewCellState{}, spocPages: map[int]int{}}
}

func (m *icveNewMock) speed(id string) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st := m.cells[id]; st != nil {
		return st.speed
	}
	return 0
}

func (m *icveNewMock) snapshot(id string) icveNewCellState {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st := m.cells[id]; st != nil {
		cp := *st
		return cp
	}
	return icveNewCellState{}
}

func (m *icveNewMock) saved(src string, rec map[string]interface{}, total float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.cells[src]
	if st == nil {
		st = &icveNewCellState{total: total}
		m.cells[src] = st
	}
	st.total = total
	st.speed = 100
	st.saves++
	st.last = rec
}

func icveQueryInt(q url.Values, key string) int {
	n := 0
	fmt.Sscanf(q.Get(key), "%d", &n)
	return n
}

func (m *icveNewMock) handle(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) != 2 {
		icveReply(w, 404, map[string]interface{}{"code": 404})
		return
	}
	domain, path := parts[0], "/"+parts[1]
	if domain == "urc" {
		m.mu.Lock()
		m.urcCalls++
		m.mu.Unlock()
		if path == "/u-z2/status" && r.Method == "POST" {
			icveReply(w, 200, map[string]interface{}{"args": map[string]interface{}{"duration": "00:00:18", "type": "mp4"}})
			return
		}
		icveReply(w, 404, map[string]interface{}{"code": 404})
		return
	}

	// ---- 三个域分别换票（不能带 Authorization）----
	if path == "/auth/passLogin" {
		if r.Header.Get("Authorization") != "" || r.URL.Query().Get("token") != icveTestSSO {
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"allowLogin": false, "notAllowLoginMsg": "参数异常！"}})
			return
		}
		tok := map[string]string{"zjy2": icveTestMain, "ai": icveTestAI, "zyk": icveTestZYK}[domain]
		if tok == "" {
			icveReply(w, 404, map[string]interface{}{"code": 404})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"access_token": tok}})
		return
	}

	switch domain {
	case "zjy2":
		m.handleZjyNew(w, r, path)
	case "ai":
		m.handleAINew(w, r, path)
	case "zyk":
		m.handleZYKNew(w, r, path)
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404})
	}
}

func (m *icveNewMock) handleZjyNew(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestMain) {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "令牌不能为空"})
		return
	}
	switch path {
	case "/system/user/getInfo":
		icveReply(w, 200, map[string]interface{}{"code": 200, "user": map[string]interface{}{"userId": "999", "realName": "新接口同学"}})
	case "/spoc/courseInfoStudent/myCourseListNew":
		page := icveQueryInt(r.URL.Query(), "pageNum")
		if page == 2 {
			m.mu.Lock()
			m.listP2++
			m.mu.Unlock()
			icveReply(w, 200, map[string]interface{}{"code": 200, "total": 2, "rows": []interface{}{
				map[string]interface{}{"courseId": "C_FAST", "courseInfoId": "I_FAST", "classId": "K_FAST",
					"courseName": "快速课程", "isCriteria": 0, "startTime": "2026-11-05 09:00:00", "studySpeed": 0},
			}})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "total": 2, "rows": []interface{}{
			map[string]interface{}{"courseId": "C_SPOC", "courseInfoId": "I_SPOC", "classId": "K_SPOC",
				"courseName": "标准SPOC", "isCriteria": 1, "studySpeed": 0},
		}})
	case "/spoc/courseDesign/study/record":
		q := r.URL.Query()
		level, parent := q.Get("level"), q.Get("parentId")
		if q.Get("courseInfoId") != "I_SPOC" || q.Get("classId") != "K_SPOC" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "missing course params"})
			return
		}
		switch {
		case level == "1" && parent == "0":
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
				map[string]interface{}{"id": "CH1", "name": "第一章", "fileType": "文件夹"},
			}})
		case level == "2" && parent == "CH1":
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
				map[string]interface{}{"id": "SEC1", "name": "第一节", "fileType": "子节点"},
			}})
		case level == "3" && parent == "SEC1":
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
				map[string]interface{}{"id": "SV1", "name": "新版SPOC视频", "fileType": "视频", "videoTime": "00:00:30", "speed": m.speed("SV1")},
				map[string]interface{}{"id": "SV2", "name": "新版SPOC图文", "fileType": "图文", "speed": m.speed("SV2")},
				map[string]interface{}{"id": "SV3", "name": "新版SPOC文档", "fileType": "pdf",
					"fileUrl": `{"url":"https://cdn.example.test/doc.pdf"}`, "speed": m.speed("SV3")},
				map[string]interface{}{"id": "SX", "name": "SPOC作业", "fileType": "作业"},
			}})
		default:
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{}})
		}
	case "/spoc/oss/getUrlPngs":
		if r.URL.Query().Get("fileUrl") != "https://cdn.example.test/doc.pdf" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad fileUrl"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{1, 2, 3, 4}})
	case "/spoc/courseFaceTeachActivity/getStudentTeachDate":
		q := r.URL.Query()
		if q.Get("courseId") != "C_FAST" || q.Get("classId") != "K_FAST" || q.Get("teachType") != "1" ||
			q.Get("startDate") != "2026-11-05" || q.Get("endDate") == "" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad fast activity params"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "total": 1, "rows": []interface{}{
			map[string]interface{}{"id": "ACT1", "dateStr": "2026-12-01", "name": "活动一", "num": 1},
		}})
	case "/spoc/courseFaceTeachInfo/fast/student/info":
		q := r.URL.Query()
		if q.Get("courseId") != "C_FAST" || q.Get("startDate") != "2026-12-01" || q.Get("EndDate") != "2026-12-01" || q.Get("requireType") != "2" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad fast info params"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{
			map[string]interface{}{"id": "FAST1", "title": "快速课程音频", "fileType": "audio", "duration": 12, "speed": m.speed("FAST1")},
		}})
	case "/spoc/courseDesign/getStudyCellInfo":
		id := r.URL.Query().Get("id")
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{
			"studentStudyRecord": map[string]interface{}{"studyTime": 30, "speed": m.speed(id)},
		}})
	case "/spoc/studyRecord", "/spoc/fast/course/study":
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["param"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "缺 param"})
			return
		}
		encoded := fmt.Sprint(body["param"])
		// 新版使用 urllib.parse.quote：可能带 %3D；服务端先 URL 解码。
		decoded, err := url.QueryUnescape(encoded)
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "URL 解码失败"})
			return
		}
		raw, err := base64.StdEncoding.DecodeString(decoded)
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "Base64 失败 " + err.Error()})
			return
		}
		key := icveAESKey(icveTestMain)
		rec, err := icveNewDecryptRecord(raw, key)
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": err.Error()})
			return
		}
		src := fmt.Sprint(rec["sourceId"])
		if src == "" || rec["actualNum"] == nil || rec["lastNum"] == nil || rec["totalNum"] == nil || rec["studyTime"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版字段缺失"})
			return
		}
		if r.URL.Path == "/zjy2/spoc/fast/course/study" && rec["type"] != float64(1) {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "快速课程缺 type=1"})
			return
		}
		total := rec["totalNum"].(float64)
		if rec["actualNum"].(float64) != total || rec["lastNum"].(float64) != total || rec["courseInfoId"] == nil || rec["classId"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版实际/总量字段错误"})
			return
		}
		study := rec["studyTime"].(float64)
		if study < total {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "studyTime 小于总量"})
			return
		}
		m.saved(src, rec, total)
		icveReply(w, 200, map[string]interface{}{"code": 200, "msg": "保存成功"})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown new zjy path " + path})
	}
}

func (m *icveNewMock) handleAINew(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestAI) || r.Header.Get("X-AI-Token") != "Bearer "+icveTestAI {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "AI 令牌错误"})
		return
	}
	m.mu.Lock()
	m.aiAuthSeen = r.Header.Get("Authorization")
	m.mu.Unlock()
	switch path {
	case "/system/baseUser/info":
		m.mu.Lock()
		m.infoAI++
		m.mu.Unlock()
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"id": "123456", "userName": "AI用户"}})
	case "/course/courseInfo/myCourse":
		q := r.URL.Query()
		if q.Get("queryStatus") != "1" || q.Get("queryType") != "1" || q.Get("pageNum") == "" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad ai course params"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "total": 1, "rows": []interface{}{
			map[string]interface{}{"id": "I_AI", "courseId": "C_AI", "courseName": "新版AI优课", "classId": "K_AI"},
		}})
	case "/course/courseDesign/getStudentDesignList":
		if r.URL.Query().Get("courseInfoId") != "I_AI" || r.URL.Query().Get("courseId") != "C_AI" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad ai design params"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{
			map[string]interface{}{"id": "ROOT1", "name": "AI第一章", "fileType": "文件夹"},
		}})
	case "/course/courseDesign/getCellList":
		if r.URL.Query().Get("parentId") != "ROOT1" {
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{}})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{
			map[string]interface{}{"id": "A_SEC", "name": "AI第一节", "fileType": "子节点", "children": []interface{}{
				map[string]interface{}{"id": "A1", "name": "AI视频", "fileType": "视频", "videoTime": "00:00:20", "parentId": "A_SEC", "speed": m.speed("A1")},
				map[string]interface{}{"id": "A2", "name": "AI文档", "fileType": "pdf", "fileUrl": `{"page_count":3}`, "parentId": "A_SEC", "speed": m.speed("A2")},
				map[string]interface{}{"id": "A3", "name": "AI作业", "fileType": "作业"},
			}},
		}})
	case "/course/studyRecord":
		if r.Method != "POST" {
			icveReply(w, 200, map[string]interface{}{"code": 405})
			return
		}
		var rec map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 400})
			return
		}
		// 新版 payload：仅这些字段；parentId 必须是顶层章节 ROOT1。
		allowed := map[string]bool{"courseId": true, "courseInfoId": true, "parentId": true, "sourceId": true,
			"actualNum": true, "lastNum": true, "totalNum": true, "studyDuration": true}
		for k := range rec {
			if !allowed[k] {
				icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "出现旧版多余字段 " + k})
				return
			}
		}
		if rec["parentId"] != "ROOT1" || rec["courseInfoId"] != "I_AI" || rec["courseId"] != "C_AI" {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版 AI 章节/课程参数错误"})
			return
		}
		total := rec["totalNum"].(float64)
		if rec["actualNum"].(float64) != total || rec["lastNum"].(float64) != total || rec["studyDuration"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "AI 进度字段错误"})
			return
		}
		src := fmt.Sprint(rec["sourceId"])
		if src == "A1" && rec["studyDuration"].(float64) != 1 {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "AI 媒体 studyDuration 应为实际运行 1 秒"})
			return
		}
		if src == "A2" && rec["studyDuration"].(float64) != 3 {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "AI 文档 studyDuration 应为页数 3"})
			return
		}
		m.saved(src, rec, total)
		icveReply(w, 200, map[string]interface{}{"code": 200})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown new ai path " + path})
	}
}

func (m *icveNewMock) handleZYKNew(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestZYK) {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "资源库令牌错误"})
		return
	}
	m.mu.Lock()
	m.zykAuthSeen = r.Header.Get("Authorization")
	m.mu.Unlock()
	switch path {
	case "/system/user/getInfo":
		m.mu.Lock()
		m.infoZYK++
		m.mu.Unlock()
		icveReply(w, 200, map[string]interface{}{"code": 200, "user": map[string]interface{}{"userId": "123456", "realName": "资源库用户"}})
	case "/teacher/courseList/myCourseList":
		if r.URL.Query().Get("flag") != "1" || r.URL.Query().Get("pageNum") == "" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad zyk list params"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "total": 1, "rows": []interface{}{
			map[string]interface{}{"courseId": "C_ZYKNEW", "courseInfoId": "I_ZYKNEW", "courseName": "新版资源库课程", "classId": ""},
		}})
	case "/teacher/courseContent/studyDesignList":
		if r.URL.Query().Get("courseInfoId") != "I_ZYKNEW" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad zyk design params"})
			return
		}
		icveReply(w, 200, []interface{}{
			map[string]interface{}{"id": "MOD1", "name": "资源模块", "fileType": "文件夹", "children": []interface{}{
				map[string]interface{}{"id": "Z_SEC", "name": "资源节", "fileType": "子节点", "children": []interface{}{
					map[string]interface{}{"id": "Z1", "name": "资源库文档", "fileType": "pdf", "parentId": "Z_SEC", "speed": m.speed("Z1")},
					map[string]interface{}{"id": "Z2", "name": "资源库视频", "fileType": "视频", "parentId": "Z_SEC", "speed": m.speed("Z2")},
					map[string]interface{}{"id": "Z3", "name": "资源库图片", "fileType": "图片", "parentId": "Z_SEC", "speed": m.speed("Z3")},
					map[string]interface{}{"id": "Z4", "name": "资源库作业", "fileType": "作业", "parentId": "Z_SEC"},
				}},
			}},
		})
	case "/teacher/courseContent/Z1":
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{
			"fileUrl": `{"page_count":4,"url":"doc-zyk"}`,
		}})
	case "/teacher/courseContent/Z2":
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"urlShort": "u-z2"}})
	case "/teacher/courseContent/Z3":
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{}})
	case "/teacher/studyRecord":
		if r.Method != "PUT" {
			icveReply(w, 200, map[string]interface{}{"code": 405})
			return
		}
		rawBody, _ := io.ReadAll(r.Body)
		body := strings.TrimSpace(string(rawBody))
		if strings.HasPrefix(body, "{") || strings.HasPrefix(body, "[") {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版资源库应为原始 Base64 密文，不是 JSON 明文"})
			return
		}
		cipherBytes, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "资源库 Base64 错误"})
			return
		}
		rec, err := icveNewDecryptRecord(cipherBytes, []byte(icveZykAESKey))
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "资源库固定密钥解密失败 " + err.Error()})
			return
		}
		allowed := map[string]bool{"courseInfoId": true, "id": true, "parentId": true, "studyTime": true,
			"sourceId": true, "studentId": true, "actualNum": true, "lastNum": true, "totalNum": true}
		for k := range rec {
			if !allowed[k] {
				icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版资源库多余字段 " + k})
				return
			}
		}
		if rec["courseInfoId"] != "I_ZYKNEW" || rec["studentId"] != "123456" || rec["parentId"] != "Z_SEC" || rec["id"] != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "资源库学生/章节字段错误"})
			return
		}
		total := rec["totalNum"].(float64)
		if rec["actualNum"].(float64) != total || rec["lastNum"].(float64) != total || rec["studyTime"].(float64) != total {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "资源库进度字段错误"})
			return
		}
		m.saved(fmt.Sprint(rec["sourceId"]), rec, total)
		icveReply(w, 200, map[string]interface{}{"code": 200, "msg": "保存成功"})
	case "/teacher/studyRecord/":
		m.mu.Lock()
		m.oldSaves++
		m.mu.Unlock()
		icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "不应调用旧资源库接口"})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown new zyk path " + path})
	}
}

func icveNewDecryptRecord(raw, key []byte) (map[string]interface{}, error) {
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("密文长度错误")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(raw))
	for i := 0; i < len(raw); i += aes.BlockSize {
		block.Decrypt(plain[i:i+aes.BlockSize], raw[i:i+aes.BlockSize])
	}
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(plain) {
		return nil, fmt.Errorf("PKCS7 填充错误")
	}
	for _, b := range plain[len(plain)-pad:] {
		if int(b) != pad {
			return nil, fmt.Errorf("PKCS7 填充字节错误")
		}
	}
	var rec map[string]interface{}
	if err := json.Unmarshal(plain[:len(plain)-pad], &rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func newIcveNewAPIClient(t *testing.T, mock *icveNewMock) *Icve {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(mock.handle))
	t.Cleanup(srv.Close)
	ic := NewIcve()
	ic.zjyBase = srv.URL + "/zjy2"
	ic.aiBase = srv.URL + "/ai"
	ic.zykBase = srv.URL + "/zyk"
	ic.urcBase = srv.URL + "/urc"
	ic.beatDelay = 0
	ic.retryDelay = time.Millisecond
	ic.durCache = map[string]float64{}
	return ic
}

func TestICVENewAPIFullProtocol(t *testing.T) {
	mock := newIcveNewMock()
	ic := newIcveNewAPIClient(t, mock)
	stateDir := t.TempDir()
	if err := SaveToken("acc", icveTestSSO, stateDir); err != nil {
		t.Fatal(err)
	}
	if err := ic.LoadAuth("acc", stateDir); err != nil {
		t.Fatal(err)
	}

	rows, err := ic.Courses(true)
	if err != nil {
		t.Fatalf("Courses: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("新版三后台应共列 4 门（SPOC标准+快速、AI、资源库），实际 %d：%#v", len(rows), rows)
	}
	if mock.listP2 == 0 {
		t.Fatal("SPOC myCourseListNew 未读取第 2 页")
	}
	byName := map[string][]string{}
	for _, r := range rows {
		byName[r.Name] = []string{r.Extra["kind"], r.Extra["api"], r.Extra["fast"], fmt.Sprint(r.Total), fmt.Sprint(r.Done)}
	}
	wantStats := map[string][]string{
		"标准SPOC":  {"spoc", "new", "", "3", "0"},
		"快速课程":    {"spoc", "new", "1", "1", "0"},
		"新版AI优课":  {"mooc", "new", "", "2", "0"},
		"新版资源库课程": {"resource", "new", "", "3", "0"},
	}
	for name, want := range wantStats {
		got := byName[name]
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("课程 %s 属性=%v want=%v", name, got, want)
		}
	}
	mock.mu.Lock()
	infoAI, infoZYK := mock.infoAI, mock.infoZYK
	aiAuth, zykAuth := mock.aiAuthSeen, mock.zykAuthSeen
	mock.mu.Unlock()
	if infoAI == 0 || infoZYK == 0 || aiAuth != "Bearer "+icveTestAI || zykAuth != "Bearer "+icveTestZYK {
		t.Fatalf("新版域认证/用户校验未走：infoAI=%d infoZYK=%d aiAuth=%q zykAuth=%q", infoAI, infoZYK, aiAuth, zykAuth)
	}

	if err := ic.Brush(rows, nil); err != nil {
		t.Fatalf("Brush new: %v", err)
	}
	// 每个新版课件只保存一次；元数据解析正确（SPOC文档走 getUrlPngs=4，资源库文档走 courseContent=4，视频走 urc=18）。
	expect := map[string]float64{
		"SV1": 30, "SV2": 1, "SV3": 4, "FAST1": 12,
		"A1": 20, "A2": 3,
		"Z1": 4, "Z2": 18, "Z3": 1,
	}
	for id, total := range expect {
		st := mock.snapshot(id)
		if st.saves != 1 || st.total != total || st.speed != 100 {
			t.Errorf("cell %s saves=%d total=%v speed=%v last=%#v, want 1 save / total %v / speed 100", id, st.saves, st.total, st.speed, st.last, total)
		}
	}
	// 跳过类不能被上报。
	for _, id := range []string{"SX", "A3", "Z4"} {
		if st := mock.snapshot(id); st.saves != 0 {
			t.Errorf("跳过课件 %s 不应被上报：%#v", id, st)
		}
	}
	// SPOC 新版 studyTime = ceil(total)+12；快速课程带 type=1；AES 密钥仍是 md5(mainToken)[:16]。
	sv1 := mock.snapshot("SV1").last
	if sv1["studyTime"] != float64(42) || sv1["actualNum"] != float64(30) || sv1["classId"] != "K_SPOC" || sv1["courseInfoId"] != "I_SPOC" {
		t.Errorf("新版 SPOC 请求字段异常：%#v", sv1)
	}
	fast := mock.snapshot("FAST1").last
	if fast["type"] != float64(1) || fast["studyTime"] != float64(24) || fast["actualNum"] != float64(12) {
		t.Errorf("新版 SPOC 快速课程请求字段异常：%#v", fast)
	}
	// AI 新版的 parentId 必须是最顶层章节 ROOT1，且只含新版 8 字段。
	a1 := mock.snapshot("A1").last
	if a1["parentId"] != "ROOT1" || a1["studyDuration"] != float64(1) || a1["courseInfoId"] != "I_AI" {
		t.Errorf("新版 AI 请求字段异常：%#v", a1)
	}
	a2 := mock.snapshot("A2").last
	if a2["studyDuration"] != float64(3) || a2["totalNum"] != float64(3) {
		t.Errorf("新版 AI 文档页数/时长异常：%#v", a2)
	}
	// 资源库新版：固定密钥 AES 原始 Base64；Z2 的时长来自 urc stage-api；Z1 页数来自 courseContent。
	z1 := mock.snapshot("Z1").last
	z2 := mock.snapshot("Z2").last
	z3 := mock.snapshot("Z3").last
	if z1["studentId"] != "123456" || z1["parentId"] != "Z_SEC" || z1["actualNum"] != float64(4) {
		t.Errorf("新版资源库文档请求异常：%#v", z1)
	}
	if z2["actualNum"] != float64(18) || z2["studyTime"] != float64(18) {
		t.Errorf("新版资源库视频时长应来自 urc=18：%#v", z2)
	}
	if z3["actualNum"] != float64(1) || z3["totalNum"] != float64(1) {
		t.Errorf("新版资源库图片应 1/1：%#v", z3)
	}
	mock.mu.Lock()
	urcCalls, oldSaves := mock.urcCalls, mock.oldSaves
	mock.mu.Unlock()
	if urcCalls == 0 {
		t.Error("新版资源库视频未调用 urc stage-api 状态接口取时长")
	}
	if oldSaves != 0 {
		t.Errorf("新版资源库不应调用旧 /teacher/studyRecord/：%d 次", oldSaves)
	}

	// 幂等：第二次扫描全部完成，再次 Brush 不再新增任何保存请求。
	rows2, err := ic.Courses(true)
	if err != nil {
		t.Fatalf("Courses second: %v", err)
	}
	for _, r := range rows2 {
		if r.Total == 0 || r.Done != r.Total {
			t.Errorf("二次扫描应全部完成：%+v", r)
		}
	}
	if err := ic.Brush(rows2, nil); err != nil {
		t.Fatalf("Brush second: %v", err)
	}
	for id := range expect {
		if st := mock.snapshot(id); st.saves != 1 {
			t.Errorf("二次刷课不应重复保存 %s：saves=%d", id, st.saves)
		}
	}
}

// 新版资源库固定密钥和原始 Base64 PUT 的加密/解密一致性。
func TestICVENewZykAESRoundTrip(t *testing.T) {
	rec := map[string]interface{}{
		"courseInfoId": "I1", "id": nil, "parentId": "P1", "studyTime": 4.0,
		"sourceId": "Z1", "studentId": "S1", "actualNum": 4.0, "lastNum": 4.0, "totalNum": 4.0,
	}
	b64, err := icveAESBase64(rec, []byte(icveZykAESKey))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	got, err := icveNewDecryptRecord(raw, []byte(icveZykAESKey))
	if err != nil {
		t.Fatal(err)
	}
	if got["courseInfoId"] != "I1" || got["sourceId"] != "Z1" || got["actualNum"] != float64(4) {
		t.Fatalf("round trip mismatch: %#v", got)
	}
	// 防止误用 SPOC 动态密钥：固定密钥 round-trip 必须与 md5(token)[:16] 不同。
	sum := md5.Sum([]byte("token"))
	dyn := []byte(hex.EncodeToString(sum[:])[:16])
	if string(dyn) == icveZykAESKey {
		t.Fatal("测试密钥不应相同")
	}
}
